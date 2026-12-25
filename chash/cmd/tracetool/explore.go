package main

// Exploratory policies (added after the registered survey): how close a cache can
// get to the better of delete and update-all without knowing the workload.

import (
	"fmt"
	"io"
	"log"

	"chash/internal/shadow"
	"chash/workload"
)

const exploreHeader = "cluster,cache_frac,start,reads,writes,db_delete,db_update,db_allocate,db_adaptive,w_delete,w_update,w_allocate"

func newWarm(warm []workload.Request, capacity int64, keep func(uint64) bool) *lru {
	c := newLRU(capacity)
	fill(c, warm, capacity, keep)
	return c
}

// fill loads the most popular of warm's kept keys, least popular first.
func fill(c *lru, warm []workload.Request, capacity int64, keep func(uint64) bool) {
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
		c.Put(in[i].H, itemBytes(in[i]))
	}
}

const (
	actDelete   = int(shadow.Delete)
	actUpdate   = int(shadow.Update)
	actAllocate = int(shadow.Install)
	numActs     = int(shadow.NumActions)
)

func write(c *lru, r workload.Request, act int) { c.Write(r.H, itemBytes(r), shadow.Action(act)) }

// adaptive is one cache whose writes follow a shadow.Chooser.
type adaptive struct {
	main *lru
	ch   *shadow.Chooser
	db   int64
	used [numActs]int64 // writes handled by each action
}

func newAdaptive(warm []workload.Request, capacity int64, rate uint64) *adaptive {
	a := &adaptive{ch: shadow.NewChooser(capacity, rate), main: newWarm(warm, capacity, func(uint64) bool { return true })}
	for i := 0; i < numActs; i++ {
		fill(a.ch.Cache(shadow.Action(i)), warm, capacity/int64(rate), func(h uint64) bool { return shadow.Sampled(h, rate) })
	}
	return a
}

func (a *adaptive) step(r workload.Request, count bool) {
	act := int(a.ch.Action())
	isWrite := r.Op != workload.Get
	if isWrite {
		write(a.main, r, act)
		if count {
			a.used[act]++
		}
	} else if !a.main.Get(r.H) {
		if count {
			a.db++
		}
		a.main.Put(r.H, itemBytes(r))
	}
	if shadow.Sampled(r.H, a.ch.Rate) {
		a.ch.Access(r.H, itemBytes(r), isWrite)
	}
	a.ch.Advance(1)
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
				ad.step(r, count)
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
					if !c.Get(r.H) {
						if count {
							db[k]++
						}
						c.Put(r.H, itemBytes(r))
					}
				}
			}
			log.Printf("%s frac %.2f %s done", name, frac, start)
			fmt.Fprintf(w, "%s,%.2f,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", name, frac, start, reads, writes, db[0], db[1], db[2],
				ad.db, ad.used[0], ad.used[1], ad.used[2])
		}
	}
}

const causesHeader = "cluster,cache_frac,reads,writes,db_delete,db_update,db_allocate,miss_write_cached,miss_write_absent,miss_other," +
	"ad_r8,ad_r32,ad_r128,ad_e10k,ad_e200k"

// causes splits delete's misses by what came before them, and varies the
// adaptive policy's sampling rate and decision interval. miss_write_cached: the
// key's previous request was a write that removed a copy (updating would have
// kept it); miss_write_absent: a write that found no copy (only installing would
// have helped); miss_other: the previous request was a read, or there was none.
func causes(w io.Writer, name string, reqs []workload.Request, dataBytes int64, from int, fracs []float64) {
	for _, frac := range fracs {
		capacity := int64(frac * float64(dataBytes))
		var cs [numActs]*lru
		for k := range cs {
			cs[k] = newLRU(capacity)
		}
		ad := []*adaptive{newAdaptive(nil, capacity, 8), newAdaptive(nil, capacity, 32), newAdaptive(nil, capacity, 128),
			newAdaptive(nil, capacity, 32), newAdaptive(nil, capacity, 32)}
		ad[3].ch.Epoch, ad[4].ch.Epoch = 10_000, 200_000
		var db [numActs]int64
		var miss [3]int64
		var reads, writes int64
		last := map[uint64]uint8{} // 1: write that removed a copy, 2: write that found none
		for i, r := range reqs {
			count := i >= from
			for _, a := range ad {
				a.step(r, count)
			}
			if r.Op != workload.Get {
				if count {
					writes++
				}
				if cs[actDelete].Has(r.H) {
					last[r.H] = 1
				} else if last[r.H] != 1 { // a second write in a row keeps the first one's cause
					last[r.H] = 2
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
				if c.Get(r.H) {
					continue
				}
				if count {
					db[k]++
					if k == actDelete {
						miss[(last[r.H]+2)%3]++
					}
				}
				c.Put(r.H, itemBytes(r))
			}
			delete(last, r.H)
		}
		log.Printf("%s frac %.2f causes done", name, frac)
		fmt.Fprintf(w, "%s,%.2f,%d,%d,%d,%d,%d,%d,%d,%d", name, frac, reads, writes, db[0], db[1], db[2], miss[0], miss[1], miss[2])
		for _, a := range ad {
			fmt.Fprintf(w, ",%d", a.db)
		}
		fmt.Fprintln(w)
	}
}

const robustHeader = "cluster,variant,cache_frac,start,reads,writes,db_delete,db_update,db_allocate,db_adaptive"

// robust repeats explore's comparison from an empty cache with sizes known only
// from the past (variant "sizes") and with the trace's TTLs as well ("ttl").
func robust(w io.Writer, name string, recs []workload.TraceRecord, sizes *workload.SizeDist, from int, fracs []float64) {
	reqs, times, ttls := workload.CausalReplay(recs, sizes, "r0:")
	size := map[uint64]int64{}
	var dataBytes int64
	for _, r := range reqs {
		dataBytes += itemBytes(r) - size[r.H]
		size[r.H] = itemBytes(r)
	}
	for _, variant := range []string{"sizes", "ttl"} {
		for _, frac := range fracs {
			capacity := int64(frac * float64(dataBytes))
			var cs [numActs]*lru
			for k := range cs {
				cs[k] = newLRU(capacity)
			}
			ad := newAdaptive(nil, capacity, shadow.Rate)
			all := append([]*lru{ad.main}, cs[:]...)
			for k := range cs {
				all = append(all, ad.ch.Cache(shadow.Action(k)))
			}
			var db [numActs]int64
			var reads, writes int64
			for i, r := range reqs {
				if variant == "ttl" {
					for _, c := range all {
						c.Now, c.TTL = times[i], ttls[i]
					}
				}
				count := i >= from
				ad.step(r, count)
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
					if !c.Get(r.H) {
						if count {
							db[k]++
						}
						c.Put(r.H, itemBytes(r))
					}
				}
			}
			log.Printf("%s %s frac %.2f done", name, variant, frac)
			fmt.Fprintf(w, "%s,%s,%.2f,empty,%d,%d,%d,%d,%d,%d\n", name, variant, frac, reads, writes, db[0], db[1], db[2], ad.db)
		}
	}
}

var margins = []float64{0, 0.02, 0.05, 0.1}

const marginHeader = "cluster,cache_frac,start,reads,writes,db_delete,db_update,db_allocate,ad_m0,ad_m2,ad_m5,ad_m10"

// marginRuns compares the adaptive policy at several margins, from an empty cache.
func marginRuns(w io.Writer, name string, reqs []workload.Request, dataBytes int64, from int, fracs []float64) {
	for _, frac := range fracs {
		capacity := int64(frac * float64(dataBytes))
		var cs [numActs]*lru
		for k := range cs {
			cs[k] = newLRU(capacity)
		}
		var ad []*adaptive
		for _, m := range margins {
			a := newAdaptive(nil, capacity, shadow.Rate)
			a.ch.Margin = m
			ad = append(ad, a)
		}
		var db [numActs]int64
		var reads, writes int64
		for i, r := range reqs {
			count := i >= from
			for _, a := range ad {
				a.step(r, count)
			}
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
				if !c.Get(r.H) {
					if count {
						db[k]++
					}
					c.Put(r.H, itemBytes(r))
				}
			}
		}
		log.Printf("%s frac %.2f margins done", name, frac)
		fmt.Fprintf(w, "%s,%.2f,empty,%d,%d,%d,%d,%d", name, frac, reads, writes, db[0], db[1], db[2])
		for _, a := range ad {
			fmt.Fprintf(w, ",%d", a.db)
		}
		fmt.Fprintln(w)
	}
}
