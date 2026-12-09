package router

import (
	"fmt"
	"math"
	"sort"

	"chash/internal/hashing"
)

// loadWindow tracks the servers chosen for the last w requests. A server's
// load is its share of that window, i.e. its recent request rate. Capacity
// follows Mirrokni et al.: ceil((1+eps) * m / n) with m the number of
// requests in the window including the one being placed.
type loadWindow struct {
	eps   float64
	w     int
	buf   []int32
	head  int
	count int
	load  []int32
}

func newLoadWindow(eps float64, w int) *loadWindow {
	if w <= 0 {
		w = 2000
	}
	return &loadWindow{eps: eps, w: w, buf: make([]int32, w)}
}

func (lw *loadWindow) loadOf(s int) int32 {
	if s < len(lw.load) {
		return lw.load[s]
	}
	return 0
}

// begin evicts the oldest request if the window is full and returns the
// capacity for placing the next request across n servers.
func (lw *loadWindow) begin(n int) int32 {
	if lw.count == lw.w {
		old := lw.buf[lw.head]
		lw.load[old]--
		lw.count--
		lw.head = (lw.head + 1) % lw.w
	}
	return int32(math.Ceil((1 + lw.eps) * float64(lw.count+1) / float64(n)))
}

func (lw *loadWindow) record(s int) {
	for len(lw.load) <= s {
		lw.load = append(lw.load, 0)
	}
	lw.load[s]++
	lw.buf[(lw.head+lw.count)%lw.w] = int32(s)
	lw.count++
}

func (lw *loadWindow) reset() {
	lw.head, lw.count = 0, 0
	for i := range lw.load {
		lw.load[i] = 0
	}
}

// ------------------------------------- A8 Consistent hashing w/ bounded loads

// CHBL is consistent hashing with bounded loads (Mirrokni, Thorup and
// Zadimoghaddam, SODA'18): a request whose home server is at capacity walks
// clockwise to the next server below capacity.
type CHBL struct {
	*Ring
	lw *loadWindow
}

func NewCHBL(ids []int, v int, eps float64, w int) *CHBL {
	return &CHBL{Ring: NewRing(ids, v), lw: newLoadWindow(eps, w)}
}

func (r *CHBL) Name() string { return fmt.Sprintf("chbl-e%g", r.lw.eps) }

func (r *CHBL) Route(h uint64) int {
	capacity := r.lw.begin(len(r.members))
	s := r.walk(r.successor(h), capacity)
	r.lw.record(s)
	return s
}

// walk returns the first server at or after ring index i below capacity.
func (r *CHBL) walk(i int, capacity int32) int {
	n := len(r.points)
	for step := 0; step < n; step++ {
		s := int(r.owners[(i+step)%n])
		if r.lw.loadOf(s) < capacity {
			return s
		}
	}
	return int(r.owners[i])
}

func (r *CHBL) ResetLoad() { r.lw.reset() }

// RouteBounded is CH-BL restricted to the key's first c distinct ring
// successors (its candidate set): the first candidate below capacity, or the
// least loaded candidate if all are at capacity. Because the candidate set
// depends only on the key and the membership, every proxy agrees on it, and a
// writer that invalidates Candidates(h, c) reaches every copy.
func (r *CHBL) RouteBounded(h uint64, c int) int {
	capacity := r.lw.begin(len(r.members))
	cs := r.Candidates(h, c)
	best := cs[0]
	s := -1
	for _, x := range cs {
		if r.lw.loadOf(x) < capacity {
			s = x
			break
		}
		if r.lw.loadOf(x) < r.lw.loadOf(best) {
			best = x
		}
	}
	if s < 0 {
		s = best
	}
	r.lw.record(s)
	return s
}

// Candidates returns the first c distinct servers clockwise from h (home first).
func (r *CHBL) Candidates(h uint64, c int) []int {
	n := len(r.points)
	i := r.successor(h)
	out := make([]int, 0, c)
	for step := 0; step < n && len(out) < c; step++ {
		s := int(r.owners[(i+step)%n])
		dup := false
		for _, y := range out {
			if y == s {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, s)
		}
	}
	return out
}

// ------------------------------------------ A9 Random-jump consistent hashing

// rjchMaxProbes bounds the probe sequence before a deterministic linear scan
// takes over, so a lookup always terminates.
const rjchMaxProbes = 1 << 16

// RJCH is random-jump consistent hashing (Chen, Coleman, Shrivastava, AAAI
// 2021), implemented as in the paper's Appendix M: every server occupies v
// slots of a sparse power-of-two array, and a key probes the indices
// hash(key, 0), hash(key, 1), ... until it hits a slot whose server is below
// capacity. Because the attempt number is part of the hash, two overflowing
// keys rarely follow the same path, which breaks CH-BL's cascaded overflow;
// overflow lands uniformly on the servers with room. The home server (no load
// bound) is the first occupied slot in the key's probe sequence.
type RJCH struct {
	v       int
	slots   []int32 // -1 = empty, otherwise server ID
	mask    uint64
	members map[int]bool
	lw      *loadWindow
}

// NewRJCH sizes the array to the smallest power of two >= 8*N*v slots (at
// least 64), fixed at construction like a deployed table.
func NewRJCH(ids []int, v int, eps float64, w int) *RJCH {
	if v <= 0 {
		v = 1
	}
	m := 64
	for m < 8*len(ids)*v {
		m <<= 1
	}
	return newRJCHSize(ids, v, m, eps, w)
}

func newRJCHSize(ids []int, v, m int, eps float64, w int) *RJCH {
	r := &RJCH{v: v, slots: make([]int32, m), mask: uint64(m - 1), members: map[int]bool{}, lw: newLoadWindow(eps, w)}
	for i := range r.slots {
		r.slots[i] = -1
	}
	for _, id := range ids {
		r.place(id)
	}
	return r
}

func (r *RJCH) Name() string { return fmt.Sprintf("rjch-e%g", r.lw.eps) }

// place hashes the server's v slots into the array, rehashing on collisions.
func (r *RJCH) place(id int) {
	r.members[id] = true
	seed := serverSeed(id)
	for j := 0; j < r.v; j++ {
		for a := uint64(0); ; a++ {
			idx := hashing.Mix(hashing.Mix(seed, uint64(j)), a) & r.mask
			if r.slots[idx] < 0 {
				r.slots[idx] = int32(id)
				break
			}
		}
	}
}

// probe returns the first server in h's probe sequence accepted by ok.
func (r *RJCH) probe(h uint64, ok func(int) bool) int {
	var idx uint64
	for a := uint64(0); a < rjchMaxProbes; a++ {
		idx = hashing.Mix(h, a) & r.mask
		if s := r.slots[idx]; s >= 0 && ok(int(s)) {
			return int(s)
		}
	}
	for i := uint64(1); i <= r.mask+1; i++ {
		if s := r.slots[(idx+i)&r.mask]; s >= 0 && ok(int(s)) {
			return int(s)
		}
	}
	return -1
}

func (r *RJCH) Lookup(h uint64) int { return r.probe(h, func(int) bool { return true }) }

func (r *RJCH) Route(h uint64) int {
	capacity := r.lw.begin(len(r.members))
	s := r.probe(h, func(s int) bool { return r.lw.loadOf(s) < capacity })
	r.lw.record(s)
	return s
}

func (r *RJCH) ResetLoad() { r.lw.reset() }

func (r *RJCH) Add(id int) error {
	if r.members[id] {
		return fmt.Errorf("server %d already present", id)
	}
	if (len(r.members)+1)*r.v > len(r.slots)/2 {
		return fmt.Errorf("rjch array of %d slots is too full", len(r.slots))
	}
	r.place(id)
	return nil
}

func (r *RJCH) Remove(id int) error {
	if !r.members[id] {
		return fmt.Errorf("server %d not present", id)
	}
	delete(r.members, id)
	for i, s := range r.slots {
		if int(s) == id {
			r.slots[i] = -1
		}
	}
	return nil
}

func (r *RJCH) Servers() []int {
	out := make([]int, 0, len(r.members))
	for id := range r.members {
		out = append(out, id)
	}
	sort.Ints(out)
	return out
}

func (r *RJCH) MemoryBytes() int { return 4 * len(r.slots) }

// ----------------------------------------------- Local Rendezvous Hashing

// LRH is Local Rendezvous Hashing (Guan, arXiv:2512.23434): the key's ring
// successor defines a window of C distinct servers and the key goes to the
// candidate with the highest HRW score. Failures are handled by
// fixed-candidate filtering: removed servers stay in the ring topology and are
// skipped, so only keys of the failed server move.
type LRH struct {
	ring  *Ring
	c     int
	ndead int
	dead  []bool   // indexed by server ID
	seeds []uint64 // indexed by server ID
}

func (r *LRH) grow(id int) {
	for len(r.seeds) <= id {
		r.seeds = append(r.seeds, 0)
		r.dead = append(r.dead, false)
	}
}

func (r *LRH) isDead(id int) bool { return id < len(r.dead) && r.dead[id] }

func NewLRH(ids []int, v, c int) *LRH {
	if c <= 0 {
		c = 4
	}
	r := &LRH{ring: NewRing(ids, v), c: c}
	for _, id := range ids {
		r.grow(id)
		r.seeds[id] = serverSeed(id)
	}
	return r
}

func (r *LRH) Name() string { return fmt.Sprintf("lrh-c%d", r.c) }

func (r *LRH) Lookup(h uint64) int {
	n := len(r.ring.points)
	total := len(r.ring.members)
	i := r.ring.successor(h)
	var seen [64]int
	cand := seen[:0]
	best, bestScore, found := -1, uint64(0), false
	// Walk the ring collecting distinct servers in blocks of C; stop at the
	// end of the first block that contains a live server.
	for step := 0; step < n && len(cand) < total; step++ {
		s := int(r.ring.owners[(i+step)%n])
		dup := false
		for _, x := range cand {
			if x == s {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		cand = append(cand, s)
		if !r.dead[s] {
			if sc := hashing.Mix(h, r.seeds[s]); !found || sc > bestScore {
				best, bestScore, found = s, sc, true
			}
		}
		if len(cand)%r.c == 0 && found {
			break
		}
		if len(cand) == cap(seen) {
			break
		}
	}
	return best
}

func (r *LRH) Add(id int) error {
	if r.isDead(id) {
		r.dead[id] = false
		r.ndead--
		return nil
	}
	if err := r.ring.Add(id); err != nil {
		return err
	}
	r.grow(id)
	r.seeds[id] = serverSeed(id)
	return nil
}

func (r *LRH) Remove(id int) error {
	if !r.ring.members[id] || r.isDead(id) {
		return fmt.Errorf("server %d not present", id)
	}
	if len(r.ring.members)-r.ndead <= 1 {
		return fmt.Errorf("cannot remove the last server")
	}
	r.dead[id] = true
	r.ndead++
	return nil
}

func (r *LRH) Servers() []int {
	out := []int{}
	for id := range r.ring.members {
		if !r.isDead(id) {
			out = append(out, id)
		}
	}
	sort.Ints(out)
	return out
}

func (r *LRH) MemoryBytes() int { return r.ring.MemoryBytes() + 9*len(r.seeds) }
