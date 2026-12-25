package main

// Exploratory policies (added after the registered survey): how close a cache can
// get to the better of delete and update-all without knowing the workload.

import (
	"fmt"
	"io"
	"log"

	"chash/workload"
)

const (
	shadowEpoch = 50_000 // requests between decisions
	shadowDecay = 0.7    // weight of the past at each decision
)

const exploreHeader = "cluster,cache_frac,start,reads,writes,db_delete,db_update,db_allocate,db_adaptive,w_delete,w_update,w_allocate"

func newWarm(warm []workload.Request, capacity int64, keep func(uint64) bool) *lru {
	c := newLRU(capacity)
	var acc int64
	var in []workload.Request
	for _, r := range warm {
		if !keep(r.H) {
			continue
		}
		if acc+itemBytes(r) > int64(0.95*float64(capacity)) {
			break
		}
		acc += itemBytes(r)
		in = append(in, r)
	}
	for i := len(in) - 1; i >= 0; i-- {
		c.put(in[i].H, itemBytes(in[i]))
	}
	return c
}

// What a write does to the cache: delete the copy, update it if there is one, or
// install the new value whether or not there is one (allocate).
const (
	actDelete = iota
	actUpdate
	actAllocate
	numActs
)

func write(c *lru, r workload.Request, act int) {
	present := c.m[r.H] != nil
	switch {
	case act == actAllocate || (act == actUpdate && present):
		c.put(r.H, itemBytes(r))
	case present:
		c.remove(r.H)
	}
}

// adaptive is one cache whose writes follow whichever action made the fewest
// misses recently in shadow caches that see 1/rate of the keys.
type adaptive struct {
	main   *lru
	shadow [numActs]*lru
	miss   [numActs]float64
	rate   uint64
	act    int
	db     int64
	used   [numActs]int64 // writes handled by each action
}

func (a *adaptive) sampled(h uint64) bool { return (h*0x9e3779b97f4a7c15)>>40%a.rate == 0 }

func newAdaptive(warm []workload.Request, capacity int64, rate uint64) *adaptive {
	a := &adaptive{rate: rate, main: newWarm(warm, capacity, func(uint64) bool { return true })}
	for i := range a.shadow {
		a.shadow[i] = newWarm(warm, capacity/int64(rate), a.sampled)
	}
	return a
}

func (a *adaptive) step(i int, r workload.Request, count bool) {
	if i > 0 && i%shadowEpoch == 0 {
		for k := range a.miss {
			if a.miss[k] < a.miss[a.act] {
				a.act = k
			}
		}
		for k := range a.miss {
			a.miss[k] *= shadowDecay
		}
	}
	s := a.sampled(r.H)
	if r.Op != workload.Get {
		write(a.main, r, a.act)
		if count {
			a.used[a.act]++
		}
		if s {
			for k, c := range a.shadow {
				write(c, r, k)
			}
		}
		return
	}
	if !a.main.get(r.H) {
		if count {
			a.db++
		}
		a.main.put(r.H, itemBytes(r))
	}
	if s {
		for k, c := range a.shadow {
			if !c.get(r.H) {
				a.miss[k]++
				c.put(r.H, itemBytes(r))
			}
		}
	}
}

// explore compares the actions from an empty cache (oracle: from one loaded with
// the most requested keys of the whole trace, as the registered survey did).
func explore(w io.Writer, name string, reqs, warm []workload.Request, dataBytes int64, from, measure int, minCap int64, fracs []float64) {
	for _, frac := range fracs {
		for _, start := range []string{"empty", "oracle"} {
			load := warm
			if start == "empty" {
				load = nil
			}
			capacity := max(int64(frac*float64(dataBytes)), minCap)
			var cs [numActs]*lru
			for k := range cs {
				cs[k] = newWarm(load, capacity, func(uint64) bool { return true })
			}
			ad := newAdaptive(load, capacity, 32)
			var db [numActs]int64
			var reads, writes int64
			for i, r := range reqs {
				if measure > 0 && i >= from+measure {
					break
				}
				count := i >= from
				ad.step(i, r, count)
				if r.Op != workload.Get {
					if count {
						writes++
					}
					for k, c := range cs {
						write(c, r, k)
					}
					continue
				}
				if count {
					reads++
				}
				for k, c := range cs {
					if !c.get(r.H) {
						if count {
							db[k]++
						}
						c.put(r.H, itemBytes(r))
					}
				}
			}
			log.Printf("%s frac %.2f %s done", name, frac, start)
			fmt.Fprintf(w, "%s,%.2f,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", name, frac, start, reads, writes, db[0], db[1], db[2],
				ad.db, ad.used[0], ad.used[1], ad.used[2])
		}
	}
}
