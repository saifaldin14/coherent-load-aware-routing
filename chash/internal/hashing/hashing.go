// Package hashing provides the single 64-bit hash function shared by every
// router, plus the derived seeded hashes and the pseudo-random generator that
// some algorithms need. Keeping one hash function for all schemes means the
// comparison measures algorithm design rather than hash quality.
package hashing

import "math/bits"

const (
	fnvOffset = 14695981039346656037
	fnvPrime  = 1099511628211
)

// fmix64 is a 64-bit avalanche finalizer (the MurmurHash3 finalizer). It turns
// the weakly mixed FNV-1a state into a well-distributed 64-bit digest.
func fmix64(x uint64) uint64 {
	x ^= x >> 33
	x *= 0xff51afd7ed558ccd
	x ^= x >> 33
	x *= 0xc4ceb9fe1a85ec53
	x ^= x >> 33
	return x
}

// String hashes a key: FNV-1a over the bytes followed by fmix64.
func String(s string) uint64 {
	h := uint64(fnvOffset)
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= fnvPrime
	}
	return fmix64(h)
}

// Bytes is String for byte slices.
func Bytes(b []byte) uint64 {
	h := uint64(fnvOffset)
	for _, c := range b {
		h ^= uint64(c)
		h *= fnvPrime
	}
	return fmix64(h)
}

// Mix derives an independent 64-bit hash from a key digest and a seed. All
// "hash(key, i)" calls in the papers (Anchor's H_b, Memento's hash(key,b),
// RJ-CH's hash(key, attempt), HRW scores, ...) are implemented with Mix.
func Mix(h, seed uint64) uint64 {
	return fmix64(h ^ (seed+1)*0x9e3779b97f4a7c15)
}

// SplitMix64 is the pseudo-random generator used where an algorithm asks for
// a PRNG seeded with the key (DxHash, JumpBackHash).
type SplitMix64 struct{ s uint64 }

// NewSplitMix64 creates a generator seeded with seed.
func NewSplitMix64(seed uint64) SplitMix64 { return SplitMix64{s: seed} }

// Next returns the next 64-bit value.
func (r *SplitMix64) Next() uint64 {
	r.s += 0x9e3779b97f4a7c15
	z := r.s
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// Reduce maps a 64-bit hash uniformly onto [0, n) using Lemire's
// multiply-shift, which avoids the cost of a 64-bit division.
func Reduce(h uint64, n int) int {
	hi, _ := bits.Mul64(h, uint64(n))
	return int(hi)
}
