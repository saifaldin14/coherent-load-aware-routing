package router

import (
	"fmt"
	"math/bits"

	"chash/internal/hashing"
)

// =====================================================================
// Inner consistent hash functions (LIFO only). They map a key digest onto
// [0, n) and are the engines for MementoHash.
// =====================================================================

// Inner selects the constant-memory consistent hash used inside Memento.
type Inner int

const (
	InnerJump Inner = iota
	InnerBinomial
	InnerJumpBack
)

func (in Inner) String() string {
	switch in {
	case InnerBinomial:
		return "binomial"
	case InnerJumpBack:
		return "jumpback"
	}
	return "jump"
}

func (in Inner) bucket(h uint64, n int) int {
	switch in {
	case InnerBinomial:
		return BinomialHash(h, n)
	case InnerJumpBack:
		return JumpBackHash(h, n)
	}
	return JumpHash(h, n)
}

// JumpHash is Lamping & Veach's jump consistent hash (arXiv:1406.2294).
func JumpHash(key uint64, n int) int {
	b, j := int64(-1), int64(0)
	for j < int64(n) {
		b = j
		key = key*2862933555777941757 + 1
		j = int64(float64(b+1) * (float64(int64(1)<<31) / float64((key>>33)+1)))
	}
	return int(b)
}

// binomialOmega is the number of rehash attempts (omega) in BinomialHash.
// The paper bounds the relative imbalance by 2^-omega and analyses omega=5.
const binomialOmega = 5

// relocateWithinLevel is Alg. 2 of BinomialHash: it moves bucket b to a
// pseudo-random position in the same level of the hanging binary tree.
func relocateWithinLevel(b, h uint64) uint64 {
	if b < 2 {
		return b
	}
	d := uint(63 - bits.LeadingZeros64(b))
	f := uint64(1)<<d - 1
	r := hashing.Mix(h, f)
	return uint64(1)<<d + (r & f)
}

// BinomialHash is Alg. 1 of Coluzzi et al., "BinomialHash: A constant time,
// minimal memory consistent hash algorithm" (IEEE HPCC 2025).
func BinomialHash(h uint64, n int) int {
	if n < 2 {
		return 0
	}
	e := uint64(1) << uint(bits.Len64(uint64(n-1))) // enclosing tree capacity E >= n
	m := e >> 1                                     // minor tree capacity M
	un := uint64(n)
	hi := h
	for i := 0; i < binomialOmega; i++ {
		b := hi & (e - 1)
		c := relocateWithinLevel(b, hi)
		if c < m {
			return int(relocateWithinLevel(h&(m-1), h))
		}
		if c < un {
			return int(c)
		}
		hi = hashing.Mix(h, uint64(i+1))
	}
	return int(relocateWithinLevel(h&(m-1), h))
}

// JumpBackHash is Alg. 5 of Ertl, "JumpBackHash: Say goodbye to the modulo
// operation to distribute keys uniformly to buckets" (SPE 2025), with M=64
// and SplitMix64 as the pseudo-random generator seeded by the key digest.
func JumpBackHash(h uint64, n int) int {
	if n <= 1 {
		return 0
	}
	rng := hashing.NewSplitMix64(h)
	v := [2]uint64{rng.Next(), rng.Next()}
	u := v[0] ^ v[1]
	m := uint(bits.Len64(uint64(n - 1))) // floor(log2(n-1)) + 1
	if m < 64 {
		u &= uint64(1)<<m - 1
	}
	un := uint64(n)
	for u != 0 {
		m = uint(63 - bits.LeadingZeros64(u))
		s := bits.OnesCount64(u) & 1
		b := uint64(1)<<m + (v[s] & (uint64(1)<<m - 1))
		for {
			if b < un {
				return int(b)
			}
			w := rng.Next()
			b = w & (uint64(1)<<(m+1) - 1)
			if b < uint64(1)<<m {
				break
			}
		}
		u ^= uint64(1) << m
	}
	return 0
}

// LIFO wraps an inner function as a router that only supports removing the
// most recently added server (Jump, BinomialHash and JumpBackHash alone).
type LIFO struct {
	inner Inner
	n     int
	bm    *bucketMap
}

func NewLIFO(ids []int, inner Inner) *LIFO {
	r := &LIFO{inner: inner, bm: newBucketMap()}
	for i, id := range ids {
		r.bm.set(i, id)
	}
	r.n = len(ids)
	return r
}

func (r *LIFO) Name() string        { return r.inner.String() }
func (r *LIFO) Lookup(h uint64) int { return r.bm.b2s[r.inner.bucket(h, r.n)] }
func (r *LIFO) Servers() []int      { return r.bm.servers() }
func (r *LIFO) MemoryBytes() int    { return 8 }
func (r *LIFO) Add(id int) error {
	if _, ok := r.bm.s2b[id]; ok {
		return fmt.Errorf("server %d already present", id)
	}
	r.bm.set(r.n, id)
	r.n++
	return nil
}
func (r *LIFO) Remove(id int) error {
	b, ok := r.bm.s2b[id]
	if !ok {
		return fmt.Errorf("server %d not present", id)
	}
	if b != r.n-1 {
		return ErrUnsupported
	}
	r.bm.del(id)
	r.n--
	return nil
}

// =====================================================================
// A5 AnchorHash (Mendelson et al., IEEE/ACM ToN 2021), Alg. 3.
// =====================================================================

type Anchor struct {
	a          int
	A, K, W, L []int32
	R          []int32 // stack of removed buckets
	n          int     // number of working buckets
	bm         *bucketMap
}

// NewAnchor builds AnchorHash with capacity a (default 2*len(ids)).
func NewAnchor(ids []int, a int) (*Anchor, error) {
	w := len(ids)
	if a <= 0 {
		a = 2 * w
	}
	if a < w {
		return nil, fmt.Errorf("anchor capacity %d below initial size %d", a, w)
	}
	r := &Anchor{
		a: a, n: w, bm: newBucketMap(),
		A: make([]int32, a), K: make([]int32, a), W: make([]int32, a), L: make([]int32, a),
	}
	for b := 0; b < a; b++ {
		r.K[b], r.L[b], r.W[b] = int32(b), int32(b), int32(b)
	}
	for b := a - 1; b >= w; b-- {
		r.R = append(r.R, int32(b))
		r.A[b] = int32(b)
	}
	for i, id := range ids {
		r.bm.set(i, id)
	}
	return r, nil
}

func (r *Anchor) Name() string { return fmt.Sprintf("anchor-a%d", r.a) }

func (r *Anchor) bucket(h uint64) int32 {
	b := int32(hashing.Reduce(h, r.a))
	for r.A[b] > 0 {
		c := int32(hashing.Reduce(hashing.Mix(h, uint64(b)), int(r.A[b])))
		for r.A[c] >= r.A[b] {
			c = r.K[c]
		}
		b = c
	}
	return b
}

func (r *Anchor) Lookup(h uint64) int { return r.bm.b2s[r.bucket(h)] }

func (r *Anchor) Add(id int) error {
	if _, ok := r.bm.s2b[id]; ok {
		return fmt.Errorf("server %d already present", id)
	}
	if len(r.R) == 0 {
		return fmt.Errorf("anchor capacity %d exhausted", r.a)
	}
	b := r.R[len(r.R)-1]
	r.R = r.R[:len(r.R)-1]
	r.A[b] = 0
	r.L[r.W[r.n]] = int32(r.n)
	r.W[r.L[b]] = b
	r.K[b] = b
	r.n++
	r.bm.set(int(b), id)
	return nil
}

func (r *Anchor) Remove(id int) error {
	bi, ok := r.bm.s2b[id]
	if !ok {
		return fmt.Errorf("server %d not present", id)
	}
	if r.n <= 1 {
		return fmt.Errorf("cannot remove the last working bucket")
	}
	r.bm.del(id)
	b := int32(bi)
	r.R = append(r.R, b)
	r.n--
	r.A[b] = int32(r.n)
	r.W[r.L[b]] = r.W[r.n]
	r.K[b] = r.W[r.n]
	r.L[r.W[r.n]] = r.L[b]
	return nil
}

func (r *Anchor) Servers() []int   { return r.bm.servers() }
func (r *Anchor) MemoryBytes() int { return 16*r.a + 4*cap(r.R) }

// =====================================================================
// A6 DxHash (Dong, Wang, Feng, ACM TOIT 2024), native version (Alg. 1).
// =====================================================================

type Dx struct {
	size   int      // NSArray length (power of two)
	active []uint64 // NSArray as a bitset
	queue  []int32  // IQueue: FIFO of inactive IDs
	bm     *bucketMap
}

// NewDx builds DxHash with an NSArray of at least capacity entries
// (default 2*len(ids)), rounded up to a power of two.
func NewDx(ids []int, capacity int) *Dx {
	if capacity < len(ids) {
		capacity = 2 * len(ids)
	}
	size := 1
	for size < capacity {
		size <<= 1
	}
	r := &Dx{size: size, active: make([]uint64, (size+63)/64), bm: newBucketMap()}
	for i, id := range ids {
		r.setActive(i, true)
		r.bm.set(i, id)
	}
	for b := len(ids); b < size; b++ {
		r.queue = append(r.queue, int32(b))
	}
	return r
}

func (r *Dx) Name() string { return fmt.Sprintf("dx-a%d", r.size) }

func (r *Dx) isActive(b int) bool { return r.active[b>>6]&(1<<(uint(b)&63)) != 0 }
func (r *Dx) setActive(b int, on bool) {
	if on {
		r.active[b>>6] |= 1 << (uint(b) & 63)
	} else {
		r.active[b>>6] &^= 1 << (uint(b) & 63)
	}
}

func (r *Dx) bucket(h uint64) int {
	rng := hashing.NewSplitMix64(h)
	mask := uint64(r.size - 1)
	limit := 8 * r.size // the paper's search-length threshold
	var b int
	for i := 0; i < limit; i++ {
		b = int(rng.Next() & mask)
		if r.isActive(b) {
			return b
		}
	}
	// Threshold reached (probability about e^-8): fall back to the next
	// active ID after the last probe so the result stays deterministic.
	for i := 1; i <= r.size; i++ {
		c := (b + i) & int(mask)
		if r.isActive(c) {
			return c
		}
	}
	return -1
}

func (r *Dx) Lookup(h uint64) int { return r.bm.b2s[r.bucket(h)] }

// scale doubles the NSArray when every ID is active (Alg. 2 of the paper).
func (r *Dx) scale() {
	old := r.size
	r.size *= 2
	na := make([]uint64, (r.size+63)/64)
	copy(na, r.active)
	r.active = na
	for b := old; b < r.size; b++ {
		r.queue = append(r.queue, int32(b))
	}
}

func (r *Dx) Add(id int) error {
	if _, ok := r.bm.s2b[id]; ok {
		return fmt.Errorf("server %d already present", id)
	}
	if len(r.queue) == 0 {
		r.scale()
	}
	b := int(r.queue[0])
	r.queue = r.queue[1:]
	r.setActive(b, true)
	r.bm.set(b, id)
	return nil
}

func (r *Dx) Remove(id int) error {
	b, ok := r.bm.del(id)
	if !ok {
		return fmt.Errorf("server %d not present", id)
	}
	r.setActive(b, false)
	r.queue = append(r.queue, int32(b))
	return nil
}

func (r *Dx) Servers() []int   { return r.bm.servers() }
func (r *Dx) MemoryBytes() int { return r.size/8 + 4*len(r.queue) }

// =====================================================================
// A7 MementoHash (Coluzzi et al., IEEE/ACM ToN 2024), Alg. 1-4, with a
// pluggable inner function (Jump, BinomialHash or JumpBackHash).
// =====================================================================

type replacement struct{ c, p int32 }

type Memento struct {
	inner Inner
	n     int // size of the b-array
	l     int // last removed bucket
	R     *replSet
	bm    *bucketMap
}

func NewMemento(ids []int, inner Inner) *Memento {
	r := &Memento{inner: inner, n: len(ids), l: len(ids), R: newReplSet(), bm: newBucketMap()}
	for i, id := range ids {
		r.bm.set(i, id)
	}
	return r
}

func (r *Memento) Name() string {
	if r.inner == InnerJump {
		return "memento"
	}
	return "memento-" + r.inner.String()
}

func (r *Memento) bucket(h uint64) int {
	b := int32(r.inner.bucket(h, r.n))
	if r.R.len() == 0 {
		return int(b)
	}
	for {
		rep, removed := r.R.get(b)
		if !removed {
			return int(b)
		}
		wb := rep.c // working buckets right after b was removed
		d := int32(hashing.Reduce(hashing.Mix(h, uint64(b)), int(wb)))
		for {
			u, ok := r.R.get(d)
			if !ok || u.c < wb {
				break
			}
			d = u.c
		}
		b = d
	}
}

func (r *Memento) Lookup(h uint64) int { return r.bm.b2s[r.bucket(h)] }

func (r *Memento) Add(id int) error {
	if _, ok := r.bm.s2b[id]; ok {
		return fmt.Errorf("server %d already present", id)
	}
	var b int
	if r.R.len() == 0 {
		b = r.n
		r.n++
		r.l = r.n
	} else {
		b = r.l
		rep, _ := r.R.get(int32(b))
		r.R.del(int32(b))
		r.l = int(rep.p)
	}
	r.bm.set(b, id)
	return nil
}

func (r *Memento) Remove(id int) error {
	b, ok := r.bm.s2b[id]
	if !ok {
		return fmt.Errorf("server %d not present", id)
	}
	if r.n-r.R.len() <= 1 {
		return fmt.Errorf("cannot remove the last working bucket")
	}
	r.bm.del(id)
	if b == r.n-1 && r.R.len() == 0 {
		r.n--
	} else {
		w := r.n - r.R.len()
		r.R.put(int32(b), replacement{c: int32(w - 1), p: int32(r.l)})
	}
	r.l = b
	return nil
}

func (r *Memento) Servers() []int { return r.bm.servers() }

// MemoryBytes is the replacement table plus the two integers n and l.
func (r *Memento) MemoryBytes() int { return 16 + r.R.bytes() }
