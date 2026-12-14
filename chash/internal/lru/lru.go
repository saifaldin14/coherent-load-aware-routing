// Package lru is the cache servers' storage: a byte-bounded LRU with the
// memcached meta-protocol semantics used by the router (CAS tokens, vivify
// leases, TTLs). The cache server and the protocol checker share it.
package lru

import (
	"bytes"
	"container/list"
	"strconv"
	"sync"
	"time"
)

type entry struct {
	key string
	val []byte
	cas uint64
	exp int64 // unix nanoseconds; 0 = never
	win bool  // a vivify lease was handed out for this placeholder
	at  int64 // last access (unix nanoseconds)
}

// LRU is a byte-bounded LRU cache. Each item is charged len(key)+len(val)
// plus a fixed per-item overhead, similar to memcached's item header.
type LRU struct {
	mu       sync.Mutex
	capBytes int64
	used     int64
	ll       *list.List
	items    map[string]*list.Element
	nextCAS  uint64
}

const itemOverhead = 48

func New(capBytes int64) *LRU {
	// CAS tokens start at the clock in nanoseconds, so a restarted server never
	// reissues a token: a fill holding a token from before the restart cannot
	// match a newer placeholder (tokens grow by one per store, slower than the clock).
	return &LRU{capBytes: capBytes, ll: list.New(), items: map[string]*list.Element{}, nextCAS: uint64(time.Now().UnixNano())}
}

func (c *LRU) Get(key string, dst []byte) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.items[key]; ok {
		c.ll.MoveToFront(e)
		return append(dst[:0], e.Value.(*entry).val...), true
	}
	return dst, false
}

func (c *LRU) Set(key string, val []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cost := int64(len(key) + len(val) + itemOverhead)
	if e, ok := c.items[key]; ok {
		old := e.Value.(*entry)
		c.used += int64(len(val) - len(old.val))
		old.val = append(old.val[:0], val...)
		c.ll.MoveToFront(e)
	} else {
		if cost > c.capBytes {
			return
		}
		c.items[key] = c.ll.PushFront(&entry{key: key, val: append([]byte(nil), val...)})
		c.used += cost
	}
	for c.used > c.capBytes {
		e := c.ll.Back()
		ent := e.Value.(*entry)
		c.ll.Remove(e)
		delete(c.items, ent.key)
		c.used -= int64(len(ent.key) + len(ent.val) + itemOverhead)
	}
}

func (c *LRU) Del(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.items[key]; ok {
		ent := e.Value.(*entry)
		c.ll.Remove(e)
		delete(c.items, key)
		c.used -= int64(len(ent.key) + len(ent.val) + itemOverhead)
	}
}

func (c *LRU) removeLocked(e *list.Element) {
	ent := e.Value.(*entry)
	c.ll.Remove(e)
	delete(c.items, ent.key)
	c.used -= int64(len(ent.key) + len(ent.val) + itemOverhead)
}

func (c *LRU) liveLocked(key string, now int64) *list.Element {
	e, ok := c.items[key]
	if !ok {
		return nil
	}
	if x := e.Value.(*entry).exp; x != 0 && x <= now {
		c.removeLocked(e)
		return nil
	}
	return e
}

func (c *LRU) insertLocked(key string, val []byte, exp int64) *entry {
	if e, ok := c.items[key]; ok {
		c.removeLocked(e)
	}
	cost := int64(len(key) + len(val) + itemOverhead)
	c.nextCAS++
	ent := &entry{key: key, val: append([]byte(nil), val...), cas: c.nextCAS, exp: exp, at: time.Now().UnixNano()}
	if cost > c.capBytes {
		return ent
	}
	c.items[key] = c.ll.PushFront(ent)
	c.used += cost
	for c.used > c.capBytes {
		c.removeLocked(c.ll.Back())
	}
	return ent
}

// MetaGet implements "mg <key> v c [N<ttl>]". It returns the reply flags,
// the value, and whether the key was found (or vivified).
func (c *LRU) MetaGet(key string, vivify int, dst []byte) (found bool, val []byte, cas uint64, flag byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now().UnixNano()
	if e := c.liveLocked(key, now); e != nil {
		c.ll.MoveToFront(e)
		ent := e.Value.(*entry)
		ent.at = now
		if len(ent.val) == 0 && ent.win {
			flag = 'Z'
		}
		return true, append(dst[:0], ent.val...), ent.cas, flag
	}
	if vivify <= 0 {
		return false, dst[:0], 0, 0
	}
	ent := c.insertLocked(key, nil, now+int64(vivify)*int64(time.Second))
	ent.win = true
	return true, dst[:0], ent.cas, 'W'
}

// MetaSet implements "ms <key> <len> [C<cas>] [T<ttl>]": HD, NF or EX.
func (c *LRU) MetaSet(key string, val []byte, cas uint64, ttl int) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now().UnixNano()
	if cas > 0 {
		e := c.liveLocked(key, now)
		if e == nil {
			return "NF"
		}
		if e.Value.(*entry).cas != cas {
			return "EX"
		}
	}
	var exp int64
	if ttl > 0 {
		exp = now + int64(ttl)*int64(time.Second)
	}
	c.insertLocked(key, val, exp)
	return "HD"
}

// Has reports whether key holds a live item (no LRU update).
func (c *LRU) Has(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.liveLocked(key, time.Now().UnixNano()) != nil
}

func (c *LRU) MetaDelete(key string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.liveLocked(key, time.Now().UnixNano()); e != nil {
		c.removeLocked(e)
		return "HD"
	}
	return "NF"
}

func (c *LRU) Reset(capBytes int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if capBytes > 0 {
		c.capBytes = capBytes
	}
	c.ll.Init()
	c.items = map[string]*list.Element{}
	c.used = 0
}

// TailAge is the time since the least recently used item was last accessed
// (how long an unused item survives before eviction; memcached reports a
// similar per-slab "age"). It is 0 while the cache is not full.
func (c *LRU) TailAge() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.used < c.capBytes*9/10 || c.ll.Len() == 0 {
		return 0
	}
	at := c.ll.Back().Value.(*entry).at
	if at == 0 {
		return 0
	}
	return float64(time.Now().UnixNano()-at) / 1e9
}

func (c *LRU) Size() (int, int64, int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items), c.used, c.capBytes
}

// Meta executes one meta command: f holds the request line's fields and,
// for ms, payload is the data block (without its trailing CRLF). It appends
// the reply to out and reports whether a get returned a value.
func (c *LRU) Meta(f []string, payload []byte, out *bytes.Buffer, scratch []byte) (hit bool, _ []byte) {
	switch {
	case len(f) >= 2 && f[0] == "mg":
		viv := 0
		for _, fl := range f[2:] {
			if fl[0] == 'N' {
				viv, _ = strconv.Atoi(fl[1:])
			}
		}
		found, v, cas, flag := c.MetaGet(f[1], viv, scratch)
		if !found {
			out.WriteString("EN\r\n")
			return false, v
		}
		out.WriteString("VA " + strconv.Itoa(len(v)) + " c" + strconv.FormatUint(cas, 10))
		if flag != 0 {
			out.WriteString(" " + string(flag))
		}
		out.WriteString("\r\n")
		out.Write(v)
		out.WriteString("\r\n")
		return len(v) > 0, v
	case len(f) >= 3 && f[0] == "ms":
		var cas uint64
		ttl := 0
		for _, fl := range f[3:] {
			switch fl[0] {
			case 'C':
				cas, _ = strconv.ParseUint(fl[1:], 10, 64)
			case 'T':
				ttl, _ = strconv.Atoi(fl[1:])
			}
		}
		out.WriteString(c.MetaSet(f[1], payload, cas, ttl) + "\r\n")
	case len(f) >= 2 && f[0] == "md":
		out.WriteString(c.MetaDelete(f[1]) + "\r\n")
	case len(f) == 1 && f[0] == "mn":
		out.WriteString("MN\r\n")
	default:
		out.WriteString("CLIENT_ERROR bad command\r\n")
	}
	return false, scratch
}
