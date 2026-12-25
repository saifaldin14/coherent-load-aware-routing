// Package shadow picks what a write should do to a look-aside cache by simulating
// each choice on a sample of the keys (miniature simulation, Waldspurger et al.,
// USENIX ATC 2017). cmd/tracetool and cmd/controller share it.
package shadow

type entry struct {
	h          uint64
	bytes      int64
	read       bool // hit since stored (memcached's "h" flag)
	prev, next *entry
}

// LRU is a byte-bounded LRU of key hashes that stores sizes and no values.
type LRU struct {
	m         map[uint64]*entry
	root      entry // root.next is the most recently used
	used, cap int64
}

// NewLRU returns an empty LRU of the given capacity in bytes.
func NewLRU(capacity int64) *LRU {
	c := &LRU{m: map[uint64]*entry{}, cap: capacity}
	c.root.prev, c.root.next = &c.root, &c.root
	return c
}

func (c *LRU) unlink(e *entry) { e.prev.next, e.next.prev = e.next, e.prev }

func (c *LRU) front(e *entry) {
	e.prev, e.next = &c.root, c.root.next
	e.prev.next, e.next.prev = e, e
}

// Remove drops h if present.
func (c *LRU) Remove(h uint64) {
	if e := c.m[h]; e != nil {
		c.unlink(e)
		c.used -= e.bytes
		delete(c.m, h)
	}
}

// Put stores or overwrites h as the most recently used item and evicts.
func (c *LRU) Put(h uint64, bytes int64) {
	c.Remove(h)
	e := &entry{h: h, bytes: bytes}
	c.m[h] = e
	c.front(e)
	c.used += bytes
	for c.used > c.cap {
		c.Remove(c.root.prev.h)
	}
}

// Get reports a hit and marks the item used.
func (c *LRU) Get(h uint64) bool {
	e := c.m[h]
	if e == nil {
		return false
	}
	c.unlink(e)
	c.front(e)
	e.read = true
	return true
}

// Has reports whether h is stored, without marking it used.
func (c *LRU) Has(h uint64) bool { return c.m[h] != nil }

// Read reports whether h was hit since it was stored.
func (c *LRU) Read(h uint64) bool { return c.m[h] != nil && c.m[h].read }

// Action is what a write does to the cache.
type Action int

const (
	Delete  Action = iota // drop the copy
	Update                // overwrite the copy if there is one
	Install               // store the value whether or not there is one
	NumActions
)

// Write applies a write of h under action a.
func (c *LRU) Write(h uint64, bytes int64, a Action) {
	present := c.m[h] != nil
	switch {
	case a == Install || (a == Update && present):
		c.Put(h, bytes)
	case present:
		c.Remove(h)
	}
}

const (
	Rate  = 32     // the shadow caches see 1/Rate of the keys
	Epoch = 50_000 // requests between decisions
	Decay = 0.7    // weight of the past at each decision
)

// Chooser follows the action whose shadow cache missed least.
type Chooser struct {
	Rate   uint64
	Epoch  int
	caches [NumActions]*LRU
	miss   [NumActions]float64
	act    Action
	seen   int
}

// NewChooser simulates a cache of capacity bytes and starts by deleting.
func NewChooser(capacity int64, rate uint64) *Chooser {
	c := &Chooser{Rate: rate, Epoch: Epoch}
	for i := range c.caches {
		c.caches[i] = NewLRU(capacity / int64(rate))
	}
	return c
}

// Sampled reports whether the shadow caches at this rate see h.
func Sampled(h, rate uint64) bool { return (h*0x9e3779b97f4a7c15)>>40%rate == 0 }

// Cache returns the shadow cache of action a.
func (c *Chooser) Cache(a Action) *LRU { return c.caches[a] }

// Action is the current choice.
func (c *Chooser) Action() Action { return c.act }

// Access feeds one request of a sampled key.
func (c *Chooser) Access(h uint64, bytes int64, write bool) {
	for a, s := range c.caches {
		if write {
			s.Write(h, bytes, Action(a))
		} else if !s.Get(h) {
			c.miss[a]++
			s.Put(h, bytes)
		}
	}
}

// Advance counts n requests, sampled or not, and decides once per Epoch.
func (c *Chooser) Advance(n int) {
	c.seen += n
	if c.seen < c.Epoch {
		return
	}
	c.seen %= c.Epoch
	for a := range c.miss {
		if c.miss[a] < c.miss[c.act] {
			c.act = Action(a)
		}
	}
	for a := range c.miss {
		c.miss[a] *= Decay
	}
}
