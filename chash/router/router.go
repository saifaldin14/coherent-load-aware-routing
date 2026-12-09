// Package router implements every key-to-server mapping compared in the
// project behind one Router interface. Servers are identified by small
// non-negative integers; keys are passed as 64-bit digests produced by
// hashing.String so that all schemes share one hash function.
package router

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Router maps key digests to server IDs and supports membership changes.
type Router interface {
	Name() string
	// Lookup returns the server that owns key digest h. It never mutates state.
	Lookup(h uint64) int
	// Add inserts server id into the working set.
	Add(id int) error
	// Remove deletes server id from the working set (arbitrary removal).
	Remove(id int) error
	// Servers returns the current working servers in ascending order.
	Servers() []int
	// MemoryBytes is the size of the scheme's lookup state in bytes,
	// computed from its data structures.
	MemoryBytes() int
}

// Balancer is implemented by load-aware schemes. Route picks a server while
// respecting the load bound and records the assignment; it is the operation a
// proxy uses per request. Lookup on a Balancer returns the load-oblivious
// "home" server.
type Balancer interface {
	Router
	Route(h uint64) int
	ResetLoad()
}

// BoundedBalancer is a load-aware router whose choice can be restricted to a
// per-key candidate set that depends only on the key and the membership.
type BoundedBalancer interface {
	Balancer
	RouteBounded(h uint64, c int) int
	Candidates(h uint64, c int) []int
}

// ErrUnsupported is returned when a scheme cannot perform an operation (for
// example, removing a non-last bucket from Jump).
var ErrUnsupported = errors.New("operation not supported by this scheme")

// Options holds tunable parameters. Zero values select defaults.
type Options struct {
	VNodes     int     // virtual nodes per server (ring-based schemes)
	Epsilon    float64 // load slack for CH-BL / RJ-CH
	Window     int     // sliding window of recent requests used as "load"
	Capacity   int     // preset capacity for Anchor / Dx
	MaglevSize int     // Maglev table size (prime)
	Candidates int     // LRH candidate count C
}

// Schemes lists the canonical scheme names accepted by New.
var Schemes = []string{
	"modulo", "ring", "hrw", "maglev", "anchor", "dx",
	"memento", "memento-binomial", "memento-jumpback",
	"jump", "binomial", "jumpback", "chbl", "rjch", "lrh",
}

// New builds a router from a spec such as "ring-v100", "chbl-e0.25",
// "anchor-a64", "lrh-c8" or "memento-binomial" over the initial servers.
func New(spec string, servers []int, opt Options) (Router, error) {
	name, opt, err := parseSpec(spec, opt)
	if err != nil {
		return nil, err
	}
	ids := append([]int(nil), servers...)
	sort.Ints(ids)
	switch name {
	case "modulo":
		return NewModulo(ids), nil
	case "ring":
		return NewRing(ids, opt.VNodes), nil
	case "hrw":
		return NewHRW(ids), nil
	case "maglev":
		return NewMaglev(ids, opt.MaglevSize), nil
	case "anchor":
		return NewAnchor(ids, opt.Capacity)
	case "dx":
		return NewDx(ids, opt.Capacity), nil
	case "memento":
		return NewMemento(ids, InnerJump), nil
	case "memento-binomial":
		return NewMemento(ids, InnerBinomial), nil
	case "memento-jumpback":
		return NewMemento(ids, InnerJumpBack), nil
	case "jump":
		return NewLIFO(ids, InnerJump), nil
	case "binomial":
		return NewLIFO(ids, InnerBinomial), nil
	case "jumpback":
		return NewLIFO(ids, InnerJumpBack), nil
	case "chbl":
		return NewCHBL(ids, opt.VNodes, opt.Epsilon, opt.Window), nil
	case "rjch":
		return NewRJCH(ids, opt.VNodes, opt.Epsilon, opt.Window), nil
	case "lrh":
		return NewLRH(ids, opt.VNodes, opt.Candidates), nil
	}
	return nil, fmt.Errorf("unknown scheme %q", spec)
}

// parseSpec splits "name-pVALUE-..." into a base name and options. Parameter
// prefixes: v (vnodes), e (epsilon), w (window), a (capacity), m (maglev
// size), c (LRH candidates).
func parseSpec(spec string, opt Options) (string, Options, error) {
	parts := strings.Split(spec, "-")
	name := parts[0]
	rest := parts[1:]
	if name == "memento" && len(rest) > 0 && (rest[0] == "binomial" || rest[0] == "jumpback" || rest[0] == "jump") {
		if rest[0] != "jump" {
			name += "-" + rest[0]
		}
		rest = rest[1:]
	}
	for _, p := range rest {
		if len(p) < 2 {
			return "", opt, fmt.Errorf("bad parameter %q in %q", p, spec)
		}
		val := p[1:]
		switch p[0] {
		case 'v':
			n, err := strconv.Atoi(val)
			if err != nil {
				return "", opt, err
			}
			opt.VNodes = n
		case 'e':
			f, err := strconv.ParseFloat(val, 64)
			if err != nil {
				return "", opt, err
			}
			opt.Epsilon = f
		case 'w':
			n, err := strconv.Atoi(val)
			if err != nil {
				return "", opt, err
			}
			opt.Window = n
		case 'a':
			n, err := strconv.Atoi(val)
			if err != nil {
				return "", opt, err
			}
			opt.Capacity = n
		case 'm':
			n, err := strconv.Atoi(val)
			if err != nil {
				return "", opt, err
			}
			opt.MaglevSize = n
		case 'c':
			n, err := strconv.Atoi(val)
			if err != nil {
				return "", opt, err
			}
			opt.Candidates = n
		default:
			return "", opt, fmt.Errorf("unknown parameter %q in %q", p, spec)
		}
	}
	return name, opt, nil
}

// Route returns the server for a request: Balancer.Route for load-aware
// schemes, Lookup otherwise.
func Route(r Router, h uint64) int {
	if b, ok := r.(Balancer); ok {
		return b.Route(h)
	}
	return r.Lookup(h)
}

func sortedKeys(m map[int]int) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

// bucketMap keeps the bijection between bucket indices (used by Anchor, Dx,
// Memento and Jump) and server IDs.
type bucketMap struct {
	b2s []int       // bucket -> server, -1 if unused
	s2b map[int]int // server -> bucket
}

func newBucketMap() *bucketMap { return &bucketMap{s2b: map[int]int{}} }

func (m *bucketMap) set(b, s int) {
	for len(m.b2s) <= b {
		m.b2s = append(m.b2s, -1)
	}
	m.b2s[b] = s
	m.s2b[s] = b
}

func (m *bucketMap) del(s int) (int, bool) {
	b, ok := m.s2b[s]
	if !ok {
		return 0, false
	}
	delete(m.s2b, s)
	m.b2s[b] = -1
	return b, true
}

func (m *bucketMap) servers() []int { return sortedKeys(m.s2b) }

func (m *bucketMap) bytes() int { return 8*len(m.b2s) + 16*len(m.s2b) }
