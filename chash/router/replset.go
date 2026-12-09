package router

// replSet is MementoHash's replacement set R: an open-addressing hash table
// (linear probing, backward-shift deletion) from a removed bucket b to its
// replacement <c, p>. It stores only removed buckets, as the paper requires,
// without the overhead of a general-purpose map on the lookup path.
type replSet struct {
	keys []int32 // -1 marks an empty slot
	vals []replacement
	n    int
	mask uint32
}

func newReplSet() *replSet { return &replSet{} }

func (s *replSet) slot(b int32) uint32 {
	x := uint32(b) * 0x9e3779b1
	return (x ^ x>>16) & s.mask
}

func (s *replSet) get(b int32) (replacement, bool) {
	if s.n == 0 {
		return replacement{}, false
	}
	for i := s.slot(b); ; i = (i + 1) & s.mask {
		k := s.keys[i]
		if k == b {
			return s.vals[i], true
		}
		if k < 0 {
			return replacement{}, false
		}
	}
}

func (s *replSet) put(b int32, v replacement) {
	if 2*(s.n+1) > len(s.keys) {
		s.grow()
	}
	i := s.slot(b)
	for s.keys[i] >= 0 && s.keys[i] != b {
		i = (i + 1) & s.mask
	}
	if s.keys[i] < 0 {
		s.n++
	}
	s.keys[i], s.vals[i] = b, v
}

func (s *replSet) grow() {
	size := 16
	for size < 2*(s.n+1) {
		size <<= 1
	}
	oldK, oldV := s.keys, s.vals
	s.keys = make([]int32, size)
	s.vals = make([]replacement, size)
	s.mask = uint32(size - 1)
	for i := range s.keys {
		s.keys[i] = -1
	}
	s.n = 0
	for i, k := range oldK {
		if k >= 0 {
			s.put(k, oldV[i])
		}
	}
}

func (s *replSet) del(b int32) {
	if s.n == 0 {
		return
	}
	i := s.slot(b)
	for s.keys[i] != b {
		if s.keys[i] < 0 {
			return
		}
		i = (i + 1) & s.mask
	}
	s.n--
	// Backward-shift deletion keeps probe sequences intact without tombstones.
	j := i
	for {
		j = (j + 1) & s.mask
		if s.keys[j] < 0 {
			break
		}
		h := s.slot(s.keys[j])
		if (j > i && (h <= i || h > j)) || (j < i && h <= i && h > j) {
			s.keys[i], s.vals[i] = s.keys[j], s.vals[j]
			i = j
		}
	}
	s.keys[i] = -1
}

func (s *replSet) len() int { return s.n }

// bytes is the table's footprint (12 bytes per slot).
func (s *replSet) bytes() int { return 12 * len(s.keys) }
