package main

// The offline survey of paper/REGISTRATIONS.md, "Update or delete": one trace on
// stdin, one LRU, and the database reads made when a write deletes the cached
// copy, updates it, or updates it only for the most read keys.

import (
	"fmt"
	"io"
	"log"
	"sort"

	"chash/workload"
)

const (
	hotKeys  = 1024    // update-hot: keys updated in place
	hotBlock = 500_000 // update-hot: requests over which reads are counted
)

type entry struct {
	h          uint64
	bytes      int64
	read       bool // hit since stored (memcached's "h" flag)
	prev, next *entry
}

type lru struct {
	m         map[uint64]*entry
	root      entry // root.next is the most recently used
	used, cap int64
}

func newLRU(capacity int64) *lru {
	c := &lru{m: map[uint64]*entry{}, cap: capacity}
	c.root.prev, c.root.next = &c.root, &c.root
	return c
}

func (c *lru) unlink(e *entry) { e.prev.next, e.next.prev = e.next, e.prev }

func (c *lru) front(e *entry) {
	e.prev, e.next = &c.root, c.root.next
	e.prev.next, e.next.prev = e, e
}

func (c *lru) remove(h uint64) {
	if e := c.m[h]; e != nil {
		c.unlink(e)
		c.used -= e.bytes
		delete(c.m, h)
	}
}

// put stores or overwrites h as the most recently used item and evicts.
func (c *lru) put(h uint64, bytes int64) {
	c.remove(h)
	e := &entry{h: h, bytes: bytes}
	c.m[h] = e
	c.front(e)
	c.used += bytes
	for c.used > c.cap {
		c.remove(c.root.prev.h)
	}
}

// get reports a hit and marks the item used.
func (c *lru) get(h uint64) bool {
	e := c.m[h]
	if e == nil {
		return false
	}
	c.unlink(e)
	c.front(e)
	e.read = true
	return true
}

type policy int

const (
	polDelete policy = iota
	polUpdateAll
	polUpdateHot
	polUpdateRead // exploratory: update a copy hit since it was stored, else delete
	numPolicies
)

type surveyResult struct {
	Reads, Writes int64 // in the measured requests
	DB            [numPolicies]int64
}

func itemBytes(r workload.Request) int64 { return int64(len(r.Key) + r.Size + 48) } // as cmd/bench

// simulate replays reqs through one LRU per policy. warm holds the pre-loaded
// keys, most popular first; requests before index from are not counted, and at
// most measure (0: all) are counted after it.
func simulate(reqs, warm []workload.Request, capacity int64, from, measure int) surveyResult {
	var caches [numPolicies]*lru
	for p := range caches {
		c := newLRU(capacity)
		var acc int64
		cut := 0
		for cut < len(warm) && acc+itemBytes(warm[cut]) <= int64(0.95*float64(capacity)) {
			acc += itemBytes(warm[cut])
			cut++
		}
		for i := cut - 1; i >= 0; i-- {
			c.put(warm[i].H, itemBytes(warm[i]))
		}
		caches[p] = c
	}
	var res surveyResult
	hot, seen := map[uint64]bool{}, map[uint64]int{}
	for i, r := range reqs {
		if measure > 0 && i >= from+measure {
			break
		}
		if i > 0 && i%hotBlock == 0 {
			hot, seen = topKeys(seen, hotKeys), map[uint64]int{}
		}
		count := i >= from
		if r.Op == workload.Get {
			seen[r.H]++
			if count {
				res.Reads++
			}
			for p, c := range caches {
				if !c.get(r.H) {
					if count {
						res.DB[p]++
					}
					c.put(r.H, itemBytes(r))
				}
			}
			continue
		}
		if count {
			res.Writes++
		}
		for p, c := range caches {
			if c.m[r.H] == nil {
				continue
			}
			if policy(p) == polUpdateAll || (policy(p) == polUpdateHot && hot[r.H]) || (policy(p) == polUpdateRead && c.m[r.H].read) {
				c.put(r.H, itemBytes(r))
			} else {
				c.remove(r.H)
			}
		}
	}
	return res
}

func topKeys(seen map[uint64]int, n int) map[uint64]bool {
	keys := make([]uint64, 0, len(seen))
	for h := range seen {
		keys = append(keys, h)
	}
	sort.Slice(keys, func(i, j int) bool {
		if seen[keys[i]] != seen[keys[j]] {
			return seen[keys[i]] > seen[keys[j]]
		}
		return keys[i] < keys[j]
	})
	out := map[uint64]bool{}
	for _, h := range keys[:min(n, len(keys))] {
		out[h] = true
	}
	return out
}

// exploreFracs, when set, runs the exploratory policies at these cache sizes
// (fractions of the data) instead of the registered survey.
var exploreFracs []float64

const surveyHeader = "cluster,window,rows,requests,refills,keys,mean_value_bytes,reads,writes," +
	"db_delete,db_updall,db_updhot,db_updread"

// survey writes one CSV row per replay interpretation of the trace.
// minCap is the smallest total capacity (memcached grants at least 8 MB per
// server); 0 leaves the 25% rule alone.
func survey(w io.Writer, name string, recs []workload.TraceRecord, sizes *workload.SizeDist, windows []int64, from, measure int, minCap int64) {
	for _, window := range windows {
		view, refills := workload.Interpret(recs, window)
		rp := workload.NewReplay(view, sizes, "r0:")
		reqs := rp.Requests()
		freq := map[uint64]int{}
		byH := map[uint64]workload.Request{}
		var valueBytes int64
		for _, r := range reqs {
			freq[r.H]++
			byH[r.H] = r
			valueBytes += int64(r.Size)
		}
		keys := make([]workload.Request, 0, len(byH))
		var dataBytes int64
		for _, r := range byH {
			keys = append(keys, r)
			dataBytes += itemBytes(r)
		}
		sort.Slice(keys, func(i, j int) bool {
			if freq[keys[i].H] != freq[keys[j].H] {
				return freq[keys[i].H] > freq[keys[j].H]
			}
			return keys[i].Key < keys[j].Key
		})
		if exploreFracs != nil {
			explore(w, name, reqs, keys, dataBytes, from, measure, minCap, exploreFracs)
			continue
		}
		capacity := max(dataBytes/4, minCap)
		log.Printf("%s window %d: data %d bytes, cache %d bytes", name, window, dataBytes, capacity)
		res := simulate(reqs, keys, capacity, from, measure)
		fmt.Fprintf(w, "%s,%d,%d,%d,%d,%d,%.1f,%d,%d,%d,%d,%d,%d\n", name, window, len(recs), len(reqs), refills, len(keys),
			float64(valueBytes)/float64(max(1, len(reqs))), res.Reads, res.Writes,
			res.DB[polDelete], res.DB[polUpdateAll], res.DB[polUpdateHot], res.DB[polUpdateRead])
	}
}
