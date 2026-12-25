package main

// Comparisons registered in paper/REGISTRATIONS.md, "A second company, an
// object-level policy, and a workload that changes".

import (
	"fmt"
	"io"
	"log"

	"chash/internal/shadow"
	"chash/workload"
)

// objectPolicy decides per object, by Mao et al.'s practical rule (HotNets'24,
// section 3.3): act on the copy if the expected number of writes between reads
// times the cost of an update is below the cost of a miss, else delete it.
type objectPolicy struct {
	ratio float64       // cost of an update over the cost of a miss
	act   shadow.Action // Update or Install
	main  *lru
	hist  map[uint64]*writesBetweenReads
	db    int64
	acted int64 // writes that did not delete
}

type writesBetweenReads struct{ sum, n, run float64 }

func (p *objectPolicy) step(r workload.Request, count bool) {
	w := p.hist[r.H]
	if w == nil {
		w = &writesBetweenReads{}
		p.hist[r.H] = w
	}
	if r.Op != workload.Get {
		w.run++
		act := p.act
		if w.n > 0 && w.sum/w.n*p.ratio >= 1 {
			act = shadow.Delete
		} else if count {
			p.acted++
		}
		p.main.Write(r.H, itemBytes(r), act)
		return
	}
	if w.run > 0 {
		w.sum, w.n, w.run = w.sum+w.run, w.n+1, 0
	}
	if !p.main.Get(r.H) {
		if count {
			p.db++
		}
		p.main.Put(r.H, itemBytes(r))
	}
}

var objectRatios = []float64{0.1, 0.5, 1}

const policiesHeader = "cluster,cache_frac,reads,writes,keys,db_delete,db_update,db_allocate,miss_write_cached,miss_write_absent,db_adaptive," +
	"w_delete,w_update,w_allocate,obj_upd_01,obj_upd_05,obj_upd_1,obj_ins_01,obj_ins_05,obj_ins_1"

// policies runs the fixed actions, the online policy and the object-level
// policies over reqs from an empty cache, and counts from index from.
func policies(w io.Writer, name string, reqs []workload.Request, dataBytes int64, keys, from int, fracs []float64) {
	for _, frac := range fracs {
		capacity := int64(frac * float64(dataBytes))
		var cs [numActs]*lru
		for k := range cs {
			cs[k] = newLRU(capacity)
		}
		ad := newAdaptive(nil, capacity, shadow.Rate)
		var obj []*objectPolicy
		for _, a := range []shadow.Action{shadow.Update, shadow.Install} {
			for _, x := range objectRatios {
				obj = append(obj, &objectPolicy{ratio: x, act: a, main: newLRU(capacity), hist: map[uint64]*writesBetweenReads{}})
			}
		}
		var db [numActs]int64
		var miss [3]int64
		var reads, writes int64
		last := map[uint64]uint8{} // as in causes
		for i, r := range reqs {
			count := i >= from
			ad.step(r, count)
			for _, p := range obj {
				p.step(r, count)
			}
			if r.Op != workload.Get {
				if count {
					writes++
				}
				if cs[actDelete].Has(r.H) {
					last[r.H] = 1
				} else if last[r.H] != 1 {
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
		log.Printf("%s frac %.2f policies done", name, frac)
		fmt.Fprintf(w, "%s,%.2f,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d", name, frac, reads, writes, keys, db[0], db[1], db[2], miss[0], miss[1],
			ad.db, ad.used[0], ad.used[1], ad.used[2])
		for _, p := range obj {
			fmt.Fprintf(w, ",%d", p.db)
		}
		fmt.Fprintln(w)
	}
}

func dataOf(reqs []workload.Request) (int64, int) {
	size := map[uint64]int64{}
	var sum int64
	for _, r := range reqs {
		sum += itemBytes(r) - size[r.H]
		size[r.H] = itemBytes(r)
	}
	return sum, len(size)
}

const switchBlock = 100_000

const switchHeader = "first,second,block,db_delete,db_update,db_allocate,db_adaptive,action"

// switchRun sends a's requests and then b's through one cache that holds 25% of
// the mean of their data, and prints the database reads of every block of
// requests. Blocks of the second part start at 0, those of the first are negative.
func switchRun(w io.Writer, aName, bName string, a, b []workload.Request) {
	da, _ := dataOf(a)
	db, _ := dataOf(b)
	capacity := (da + db) / 8
	var cs [numActs]*lru
	for k := range cs {
		cs[k] = newLRU(capacity)
	}
	ad := newAdaptive(nil, capacity, shadow.Rate)
	var n [numActs]int64
	done := 0
	flush := func(block int) {
		fmt.Fprintf(w, "%s,%s,%d,%d,%d,%d,%d,%d\n", aName, bName, block, n[0], n[1], n[2], ad.db, ad.ch.Action())
		n, ad.db = [numActs]int64{}, 0
	}
	run := func(reqs []workload.Request, first int) {
		for i, r := range reqs {
			ad.step(r, true)
			for k, c := range cs {
				if r.Op != workload.Get {
					write(c, r, k)
				} else if !c.Get(r.H) {
					n[k]++
					c.Put(r.H, itemBytes(r))
				}
			}
			if (i+1)%switchBlock == 0 {
				flush(first + i/switchBlock)
			}
		}
		if len(reqs)%switchBlock != 0 {
			flush(first + len(reqs)/switchBlock)
		}
		done += len(reqs)
	}
	run(a, -((len(a) + switchBlock - 1) / switchBlock))
	run(b, 0)
	log.Printf("%s then %s: %d requests", aName, bName, done)
}
