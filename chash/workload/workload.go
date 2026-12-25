package workload

import (
	"bufio"
	"fmt"
	"io"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"strings"

	"chash/internal/hashing"
)

type Op uint8

const (
	Get Op = iota
	Set
)

// Request is one cache operation.
type Request struct {
	Key  string
	H    uint64 // hashing.String(Key)
	Op   Op
	Size int // value size in bytes
	Rank int // popularity rank (synthetic) or -1 (trace)
}

// Generator produces an endless request stream.
type Generator interface {
	Next() Request
}

// SizeDist is an empirical value-size distribution stored as a sorted sample.
type SizeDist struct {
	sizes []int
	min   int // lower bound applied to every size (0 = none)
}

// LoadSizes reads one size per line (e.g. data/value_sizes_cluster34.txt).
func LoadSizes(path string) (*SizeDist, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []int
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		v, err := strconv.Atoi(line)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no sizes", path)
	}
	sort.Ints(out)
	return &SizeDist{sizes: out}, nil
}

// WithMin returns a copy in which every size is at least n bytes. The load
// generator uses n = 8 so every value can carry its 8-byte version prefix and
// every read can be checked for freshness.
func (d *SizeDist) WithMin(n int) *SizeDist {
	out := &SizeDist{sizes: make([]int, len(d.sizes)), min: n}
	for i, v := range d.sizes {
		out.sizes[i] = max(v, n)
	}
	return out
}

// FixedSizes returns a degenerate distribution.
func FixedSizes(n int) *SizeDist { return &SizeDist{sizes: []int{n}} }

// ForKey deterministically assigns a size to a key so every request for the
// key carries the same value size.
func (d *SizeDist) ForKey(h uint64) int {
	return d.sizes[hashing.Reduce(hashing.Mix(h, 0x517e), len(d.sizes))]
}

// Mean returns the average size.
func (d *SizeDist) Mean() float64 {
	s := 0
	for _, v := range d.sizes {
		s += v
	}
	return float64(s) / float64(len(d.sizes))
}

// Synthetic draws Zipfian keys with a fixed read ratio. The salt changes the
// key names (and therefore their placement) between repetitions while keeping
// the same popularity distribution.
type Synthetic struct {
	r         *rand.Rand
	s         Sampler
	readRatio float64
	keys      []string
	hashes    []uint64
	sizes     []int32
}

func KeyName(salt string, rank int) string { return fmt.Sprintf("%sk%08d", salt, rank) }

func NewSynthetic(seed int64, nkeys int, theta, readRatio float64, sizes *SizeDist, salt string) *Synthetic {
	g := &Synthetic{
		r: rand.New(rand.NewSource(seed)), s: NewZipf(nkeys, theta), readRatio: readRatio,
		keys: make([]string, nkeys), hashes: make([]uint64, nkeys), sizes: make([]int32, nkeys),
	}
	for i := 0; i < nkeys; i++ {
		g.keys[i] = KeyName(salt, i)
		g.hashes[i] = hashing.String(g.keys[i])
		g.sizes[i] = int32(sizes.ForKey(g.hashes[i]))
	}
	return g
}

func (g *Synthetic) Next() Request {
	k := g.s.Next(g.r)
	op := Get
	if g.r.Float64() >= g.readRatio {
		op = Set
	}
	return Request{Key: g.keys[k], H: g.hashes[k], Op: op, Size: int(g.sizes[k]), Rank: k}
}

// Key returns the request for rank k without drawing (used for pre-warming).
func (g *Synthetic) Key(k int) Request {
	return Request{Key: g.keys[k], H: g.hashes[k], Op: Get, Size: int(g.sizes[k]), Rank: k}
}

// NumKeys is the key-space size.
func (g *Synthetic) NumKeys() int { return len(g.keys) }

// TraceRecord is one parsed line of the Twitter cache traces
// (timestamp,key,key size,value size,client id,operation,TTL).
type TraceRecord struct {
	Time      int64
	Key       string
	ValueSize int
	Op        string
	Client    string
	TTL       int64 // seconds, 0 if none was given
}

// ReadTrace parses up to max records (max<=0 means all), skipping malformed
// lines such as a truncated last line.
func ReadTrace(path string, max int) ([]TraceRecord, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ScanTrace(f, max)
}

// ScanTrace is ReadTrace on an open stream.
func ScanTrace(f io.Reader, max int) ([]TraceRecord, error) {
	var out []TraceRecord
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		p := strings.Split(sc.Text(), ",")
		if len(p) != 7 {
			continue
		}
		ts, err1 := strconv.ParseInt(p[0], 10, 64)
		vs, err2 := strconv.Atoi(p[3])
		if err1 != nil || err2 != nil {
			continue
		}
		ttl, _ := strconv.ParseInt(p[6], 10, 64)
		out = append(out, TraceRecord{Time: ts, Key: p[1], ValueSize: vs, Op: p[5], Client: p[4], TTL: ttl})
		if max > 0 && len(out) >= max {
			break
		}
	}
	return out, sc.Err()
}

// Replay cycles through a trace. Reads (get, gets) become GETs; writes (set,
// add, cas, replace, append, prepend) become SETs; deletes are skipped. A
// GET that missed in production carries value size 0, so the key's last
// known size (or the empirical distribution) is used instead.
type Replay struct {
	reqs []Request
	i    int
}

func NewReplay(recs []TraceRecord, sizes *SizeDist, salt string) *Replay {
	known := map[string]int{}
	for _, r := range recs {
		if r.ValueSize > 0 {
			known[r.Key] = r.ValueSize
		}
	}
	g := &Replay{}
	for _, r := range recs {
		var op Op
		switch r.Op {
		case "get", "gets":
			op = Get
		case "set", "add", "cas", "replace", "append", "prepend":
			op = Set
		default:
			continue
		}
		key := salt + r.Key
		h := hashing.String(key)
		size := known[r.Key]
		if size == 0 {
			size = sizes.ForKey(h)
		}
		size = max(size, sizes.min)
		g.reqs = append(g.reqs, Request{Key: key, H: h, Op: op, Size: size, Rank: -1})
	}
	return g
}

func (g *Replay) Next() Request {
	r := g.reqs[g.i]
	g.i++
	if g.i == len(g.reqs) {
		g.i = 0
	}
	return r
}

// Len is the number of replayable requests.
func (g *Replay) Len() int { return len(g.reqs) }

// DistinctKeys returns the number of distinct keys in the replay.
func (g *Replay) DistinctKeys() int {
	m := map[uint64]struct{}{}
	for _, r := range g.reqs {
		m[r.H] = struct{}{}
	}
	return len(m)
}

// Requests exposes the underlying request list.
func (g *Replay) Requests() []Request { return g.reqs }
