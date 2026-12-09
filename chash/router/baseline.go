package router

import (
	"fmt"
	"sort"

	"chash/internal/hashing"
)

// serverSeed is the stable per-server identity hash used by ring positions,
// HRW scores and Maglev permutations.
func serverSeed(id int) uint64 { return hashing.Mix(uint64(id), 0x5e7e7) }

// ---------------------------------------------------------------- A1 Modulo

// Modulo maps h to servers[h mod N]. Removing a server shifts the list, so
// almost every key moves: the lower bound on stability.
type Modulo struct{ servers []int }

func NewModulo(ids []int) *Modulo { return &Modulo{servers: append([]int(nil), ids...)} }

func (m *Modulo) Name() string { return "modulo" }
func (m *Modulo) Lookup(h uint64) int {
	if len(m.servers) == 0 {
		return -1
	}
	return m.servers[h%uint64(len(m.servers))]
}
func (m *Modulo) Servers() []int   { s := append([]int(nil), m.servers...); sort.Ints(s); return s }
func (m *Modulo) MemoryBytes() int { return 8 * len(m.servers) }
func (m *Modulo) Add(id int) error {
	for _, s := range m.servers {
		if s == id {
			return fmt.Errorf("server %d already present", id)
		}
	}
	m.servers = append(m.servers, id)
	return nil
}
func (m *Modulo) Remove(id int) error {
	if len(m.servers) <= 1 {
		return fmt.Errorf("cannot remove the last server")
	}
	for i, s := range m.servers {
		if s == id {
			m.servers = append(m.servers[:i], m.servers[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("server %d not present", id)
}

// ------------------------------------------------------ A2 Ring with vnodes

// Ring is Karger et al.'s consistent hashing ring with v virtual nodes per
// server. Points are kept in one sorted array; lookups binary-search it.
type Ring struct {
	v       int
	points  []uint64
	owners  []int32
	members map[int]bool
}

func NewRing(ids []int, v int) *Ring {
	if v <= 0 {
		v = 100
	}
	r := &Ring{v: v, members: map[int]bool{}}
	for _, id := range ids {
		r.members[id] = true
	}
	r.rebuild()
	return r
}

func (r *Ring) Name() string { return fmt.Sprintf("ring-v%d", r.v) }

func vnodePoints(id, v int) []uint64 {
	seed := serverSeed(id)
	p := make([]uint64, v)
	for j := 0; j < v; j++ {
		p[j] = hashing.Mix(seed, uint64(j))
	}
	return p
}

type ringPoint struct {
	pos   uint64
	owner int32
}

func (r *Ring) rebuild() {
	all := make([]ringPoint, 0, len(r.members)*r.v)
	for id := range r.members {
		for _, p := range vnodePoints(id, r.v) {
			all = append(all, ringPoint{p, int32(id)})
		}
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].pos != all[j].pos {
			return all[i].pos < all[j].pos
		}
		return all[i].owner < all[j].owner
	})
	r.points = make([]uint64, len(all))
	r.owners = make([]int32, len(all))
	for i, p := range all {
		r.points[i], r.owners[i] = p.pos, p.owner
	}
}

// successor returns the index of the first point at or after h (wrapping).
func (r *Ring) successor(h uint64) int {
	lo, hi := 0, len(r.points)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if r.points[mid] < h {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo == len(r.points) {
		return 0
	}
	return lo
}

func (r *Ring) Lookup(h uint64) int { return int(r.owners[r.successor(h)]) }

// Add merges the new server's sorted points into the ring in O(Nv).
func (r *Ring) Add(id int) error {
	if r.members[id] {
		return fmt.Errorf("server %d already present", id)
	}
	r.members[id] = true
	np := vnodePoints(id, r.v)
	sort.Slice(np, func(i, j int) bool { return np[i] < np[j] })
	points := make([]uint64, 0, len(r.points)+len(np))
	owners := make([]int32, 0, len(r.points)+len(np))
	i, j := 0, 0
	for i < len(r.points) || j < len(np) {
		if j == len(np) || (i < len(r.points) && r.points[i] <= np[j]) {
			points = append(points, r.points[i])
			owners = append(owners, r.owners[i])
			i++
		} else {
			points = append(points, np[j])
			owners = append(owners, int32(id))
			j++
		}
	}
	r.points, r.owners = points, owners
	return nil
}

// Remove filters out the server's points in O(Nv).
func (r *Ring) Remove(id int) error {
	if !r.members[id] {
		return fmt.Errorf("server %d not present", id)
	}
	delete(r.members, id)
	k := 0
	for i := range r.points {
		if int(r.owners[i]) != id {
			r.points[k], r.owners[k] = r.points[i], r.owners[i]
			k++
		}
	}
	r.points, r.owners = r.points[:k], r.owners[:k]
	return nil
}

func (r *Ring) Servers() []int {
	out := make([]int, 0, len(r.members))
	for id := range r.members {
		out = append(out, id)
	}
	sort.Ints(out)
	return out
}

func (r *Ring) MemoryBytes() int { return 12 * len(r.points) }

// --------------------------------------------------- A3 Rendezvous (HRW)

// HRW picks the server with the highest score hash(key, server). It keeps no
// state beyond the member list but costs O(N) per lookup.
type HRW struct {
	ids   []int
	seeds []uint64
}

func NewHRW(ids []int) *HRW {
	r := &HRW{}
	for _, id := range ids {
		r.ids = append(r.ids, id)
		r.seeds = append(r.seeds, serverSeed(id))
	}
	return r
}

func (r *HRW) Name() string { return "hrw" }

func (r *HRW) Lookup(h uint64) int {
	best, bestScore := 0, uint64(0)
	for i, s := range r.seeds {
		if sc := hashing.Mix(h, s); sc >= bestScore {
			best, bestScore = i, sc
		}
	}
	return r.ids[best]
}

func (r *HRW) Add(id int) error {
	for _, s := range r.ids {
		if s == id {
			return fmt.Errorf("server %d already present", id)
		}
	}
	r.ids = append(r.ids, id)
	r.seeds = append(r.seeds, serverSeed(id))
	return nil
}

func (r *HRW) Remove(id int) error {
	for i, s := range r.ids {
		if s == id {
			r.ids = append(r.ids[:i], r.ids[i+1:]...)
			r.seeds = append(r.seeds[:i], r.seeds[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("server %d not present", id)
}

func (r *HRW) Servers() []int   { s := append([]int(nil), r.ids...); sort.Ints(s); return s }
func (r *HRW) MemoryBytes() int { return 16 * len(r.ids) }

// ------------------------------------------------------------- A4 Maglev

// Maglev fills a prime-sized lookup table from per-server permutations
// (Eisenbud et al., NSDI'16) and rebuilds it on every membership change.
type Maglev struct {
	m       int
	members []int
	table   []int32
}

func isPrime(n int) bool {
	if n < 2 {
		return false
	}
	for d := 2; d*d <= n; d++ {
		if n%d == 0 {
			return false
		}
	}
	return true
}

func nextPrime(n int) int {
	for !isPrime(n) {
		n++
	}
	return n
}

// maglevSize follows the paper's guidance that M should exceed 100*N. The size
// is fixed when the router is built, as a deployed Maglev table would be.
func maglevSize(n int) int {
	if 100*n <= 65537 {
		return 65537
	}
	return nextPrime(100 * n)
}

func NewMaglev(ids []int, m int) *Maglev {
	g := &Maglev{members: append([]int(nil), ids...)}
	if m > 0 {
		g.m = nextPrime(m)
	} else {
		g.m = maglevSize(len(ids))
	}
	g.populate()
	return g
}

func (g *Maglev) Name() string { return "maglev" }

func (g *Maglev) populate() {
	sort.Ints(g.members)
	m := uint64(g.m)
	n := len(g.members)
	offset := make([]uint64, n)
	skip := make([]uint64, n)
	next := make([]uint64, n)
	for i, id := range g.members {
		s := serverSeed(id)
		offset[i] = hashing.Mix(s, 1) % m
		skip[i] = hashing.Mix(s, 2)%(m-1) + 1
	}
	table := make([]int32, g.m)
	for i := range table {
		table[i] = -1
	}
	filled := 0
	for filled < g.m {
		for i := 0; i < n && filled < g.m; i++ {
			c := (offset[i] + next[i]*skip[i]) % m
			for table[c] >= 0 {
				next[i]++
				c = (offset[i] + next[i]*skip[i]) % m
			}
			table[c] = int32(g.members[i])
			next[i]++
			filled++
		}
	}
	g.table = table
}

func (g *Maglev) Lookup(h uint64) int { return int(g.table[hashing.Reduce(h, g.m)]) }

func (g *Maglev) Add(id int) error {
	for _, s := range g.members {
		if s == id {
			return fmt.Errorf("server %d already present", id)
		}
	}
	g.members = append(g.members, id)
	g.populate()
	return nil
}

func (g *Maglev) Remove(id int) error {
	for i, s := range g.members {
		if s == id {
			g.members = append(g.members[:i], g.members[i+1:]...)
			g.populate()
			return nil
		}
	}
	return fmt.Errorf("server %d not present", id)
}

func (g *Maglev) Servers() []int   { s := append([]int(nil), g.members...); sort.Ints(s); return s }
func (g *Maglev) MemoryBytes() int { return 4 * len(g.table) }
