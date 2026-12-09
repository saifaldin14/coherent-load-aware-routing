// Package sketch holds the popularity summaries used by the selective router:
// a lock-free count-min sketch that every proxy updates per request, a
// decayed float version kept by the controller (the merged view of all
// proxies), and a space-saving top-K list that names the heavy hitters.
//
// Proxies ship their counts as sparse deltas; the controller merges them
// into Rates, decays Rates every period, and pushes Rates back to the proxies,
// which use it to rank keys for cold-key shedding.
package sketch

import (
	"encoding/binary"
	"errors"
	"math"
	"sort"
	"sync"
	"sync/atomic"

	"chash/internal/hashing"
)

const Depth = 4

var seeds = [Depth]uint64{0x9e3779b97f4a7c15, 0xc2b2ae3d27d4eb4f, 0x165667b19e3779f9, 0x27d4eb2f165667c5}

func index(h uint64, row int, width int) int {
	return row*width + hashing.Reduce(hashing.Mix(h, seeds[row]), width)
}

// Counter is a count-min sketch with atomic uint32 counters.
type Counter struct {
	Width int
	c     []atomic.Uint32
}

func NewCounter(width int) *Counter {
	return &Counter{Width: width, c: make([]atomic.Uint32, Depth*width)}
}

func (s *Counter) Add(h uint64) {
	for r := 0; r < Depth; r++ {
		s.c[index(h, r, s.Width)].Add(1)
	}
}

func (s *Counter) Estimate(h uint64) uint32 {
	m := uint32(math.MaxUint32)
	for r := 0; r < Depth; r++ {
		if v := s.c[index(h, r, s.Width)].Load(); v < m {
			m = v
		}
	}
	return m
}

// TakeSparse returns the non-zero counters as (index, value) pairs and
// zeroes them, so successive calls return disjoint deltas. Concurrent Adds
// are never lost: each counter is swapped atomically.
func (s *Counter) TakeSparse() []byte {
	out := make([]byte, 8, 8+1024)
	binary.LittleEndian.PutUint32(out[0:], uint32(s.Width))
	n := 0
	var b [8]byte
	for i := range s.c {
		if s.c[i].Load() == 0 {
			continue
		}
		v := s.c[i].Swap(0)
		if v == 0 {
			continue
		}
		binary.LittleEndian.PutUint32(b[0:], uint32(i))
		binary.LittleEndian.PutUint32(b[4:], v)
		out = append(out, b[:]...)
		n++
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(n))
	return out
}

// Rates is a float count-min sketch: decayed counts merged from all proxies.
type Rates struct {
	Width int
	C     []float32
}

func NewRates(width int) *Rates { return &Rates{Width: width, C: make([]float32, Depth*width)} }

// AddSparse merges a delta produced by Counter.TakeSparse.
func (s *Rates) AddSparse(b []byte) error {
	if len(b) < 8 {
		return errors.New("short sparse sketch")
	}
	if int(binary.LittleEndian.Uint32(b[0:])) != s.Width {
		return errors.New("sketch width mismatch")
	}
	n := int(binary.LittleEndian.Uint32(b[4:]))
	if len(b) != 8+8*n {
		return errors.New("bad sparse sketch length")
	}
	for i := 0; i < n; i++ {
		idx := binary.LittleEndian.Uint32(b[8+8*i:])
		v := binary.LittleEndian.Uint32(b[12+8*i:])
		if int(idx) < len(s.C) {
			s.C[idx] += float32(v)
		}
	}
	return nil
}

func (s *Rates) Scale(f float32) {
	for i := range s.C {
		s.C[i] *= f
	}
}

func (s *Rates) Estimate(h uint64) float32 {
	m := float32(math.MaxFloat32)
	for r := 0; r < Depth; r++ {
		if v := s.C[index(h, r, s.Width)]; v < m {
			m = v
		}
	}
	return m
}

// Total is the (decayed) number of counted events (row 0 sum).
func (s *Rates) Total() float64 {
	t := 0.0
	for _, v := range s.C[:s.Width] {
		t += float64(v)
	}
	return t
}

// Encode writes the dense float32 array (little endian).
func (s *Rates) Encode() []byte {
	out := make([]byte, 4+4*len(s.C))
	binary.LittleEndian.PutUint32(out, uint32(s.Width))
	for i, v := range s.C {
		binary.LittleEndian.PutUint32(out[4+4*i:], math.Float32bits(v))
	}
	return out
}

func DecodeRates(b []byte) (*Rates, error) {
	if len(b) < 4 {
		return nil, errors.New("short rates")
	}
	w := int(binary.LittleEndian.Uint32(b))
	if len(b) != 4+4*Depth*w {
		return nil, errors.New("bad rates length")
	}
	s := NewRates(w)
	for i := range s.C {
		s.C[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4+4*i:]))
	}
	return s, nil
}

// TopK is a space-saving heavy-hitter summary over key digests, with the
// write count of each tracked key.
type TopK struct {
	mu    sync.Mutex
	k     int
	items map[uint64]*Item
	min   atomic.Uint32 // count of the smallest tracked item once full (admission bar)
}

type Item struct {
	H             uint64
	Count, Writes uint32
}

func NewTopK(k int) *TopK { return &TopK{k: k, items: make(map[uint64]*Item, k)} }

// Offer adds h only if its count-min estimate est could place it in the
// top-K (or the key is already tracked), so cold keys skip the lock.
func (t *TopK) Offer(h uint64, write bool, est uint32) {
	if m := t.min.Load(); m > 0 && est <= m {
		t.mu.Lock()
		_, ok := t.items[h]
		t.mu.Unlock()
		if !ok {
			return
		}
	}
	t.Add(h, write)
}

func (t *TopK) Add(h uint64, write bool) {
	t.mu.Lock()
	it, ok := t.items[h]
	if !ok {
		if len(t.items) < t.k {
			it = &Item{H: h}
		} else {
			// Evict the minimum (linear scan; k is small).
			var min *Item
			for _, x := range t.items {
				if min == nil || x.Count < min.Count {
					min = x
				}
			}
			delete(t.items, min.H)
			it = &Item{H: h, Count: min.Count}
			t.min.Store(min.Count + 1)
		}
		t.items[h] = it
	}
	it.Count++
	if write {
		it.Writes++
	}
	t.mu.Unlock()
}

// Take returns the tracked items (hottest first) and resets the summary.
func (t *TopK) Take() []Item {
	t.mu.Lock()
	out := make([]Item, 0, len(t.items))
	for _, x := range t.items {
		out = append(out, *x)
	}
	t.items = make(map[uint64]*Item, t.k)
	t.min.Store(0)
	t.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out
}

func EncodeItems(items []Item) []byte {
	out := make([]byte, 16*len(items))
	for i, x := range items {
		binary.LittleEndian.PutUint64(out[16*i:], x.H)
		binary.LittleEndian.PutUint32(out[16*i+8:], x.Count)
		binary.LittleEndian.PutUint32(out[16*i+12:], x.Writes)
	}
	return out
}

func DecodeItems(b []byte) ([]Item, error) {
	if len(b)%16 != 0 {
		return nil, errors.New("bad items length")
	}
	out := make([]Item, len(b)/16)
	for i := range out {
		out[i] = Item{H: binary.LittleEndian.Uint64(b[16*i:]), Count: binary.LittleEndian.Uint32(b[16*i+8:]),
			Writes: binary.LittleEndian.Uint32(b[16*i+12:])}
	}
	return out, nil
}
