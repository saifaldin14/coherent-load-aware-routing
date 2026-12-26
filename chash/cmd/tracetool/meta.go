package main

// Reader for Meta's public key-value cache trace (CacheLib, kvcache/202401):
// op_time,key,key_size,op,op_count,size,cache_hits,ttl,usecase,sub_usecase

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"chash/workload"
)

type metaKind uint8

const (
	metaRead      metaKind = iota
	metaDelete             // a write
	metaSet                // a write by the refill rule
	metaRefill             // a SET that the rule calls a refill
	metaLease              // SET_LEASE, always a refill
	metaPrevOnly           // miss in the preceding second only
	metaLaterOnly          // first eligible miss is later in the same second's file order
)

// requests is how many replayed requests a row stands for.
func (r metaRow) requests() int64 {
	if r.kind >= metaRefill {
		return 0
	}
	return int64(r.count)
}

// metaRow is one row after interpretation: count requests of one kind.
type metaRow struct {
	h     uint64
	size  uint32 // value size, 0 if the row does not say
	count uint32
	ksize uint16
	kind  metaKind
	first bool // first row of the application in its second
}

type metaRaw struct {
	h     uint64
	use   string
	op    string
	size  uint32
	count uint32
	hits  uint32
	ksize uint16
	time  int64
}

type metaKey struct {
	h   uint64
	use string
}

// metaStats counts what the refill rule does.
type metaStats struct {
	rows, reads, writes, refills   int64 // requests, except rows
	leaseRows, leaseByRule         int64 // SET_LEASE rows, and those the rule for SET would mark
	setRows, setRefills, otherRows int64
	leasePrevOnly, leaseLaterOnly  int64
	setPrevOnly, setLaterOnly      int64
}

func parseMeta(line string) (metaRaw, bool) {
	p := strings.Split(line, ",")
	if len(p) != 10 {
		return metaRaw{}, false
	}
	t, e1 := strconv.ParseInt(p[0], 10, 64)
	h, e2 := strconv.ParseUint(p[1], 16, 64)
	ks, e3 := strconv.ParseUint(p[2], 10, 16)
	n, e4 := strconv.ParseUint(p[4], 10, 32)
	sz, e5 := strconv.ParseUint(p[5], 10, 32)
	hits, e6 := strconv.ParseUint(p[6], 10, 32)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || e6 != nil {
		return metaRaw{}, false
	}
	return metaRaw{h: h, use: p[8], op: p[3], size: uint32(sz), count: uint32(n), hits: uint32(hits), ksize: uint16(ks), time: t}, true
}

// interpretMeta calls emit for every row in the order of the trace, refills included.
// Rows of one second are not in causal order (a refill precedes the read that
// missed), so a SET is a refill if a read of its key missed in the same second
// or the one before. SET_LEASE is always a refill.
func interpretMeta(r io.Reader, emit func(use string, t int64, row metaRow)) metaStats {
	var st metaStats
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	var sec []metaRaw
	prev, cur := map[metaKey]bool{}, map[metaKey]bool{} // keys whose reads missed
	flush := func() {
		seen := map[string]bool{}
		earlier := map[metaKey]bool{}
		for _, x := range sec {
			st.rows++
			k := metaKey{x.h, x.use}
			row := metaRow{h: x.h, size: x.size, count: x.count, ksize: x.ksize}
			switch x.op {
			case "GET", "GET_LEASE":
				st.reads += int64(x.count)
				if x.hits < x.count {
					earlier[k] = true
				}
			case "SET_LEASE":
				st.leaseRows++
				if cur[k] || prev[k] {
					st.leaseByRule++
					if !cur[k] {
						st.leasePrevOnly++
					} else if !prev[k] && !earlier[k] {
						st.leaseLaterOnly++
					}
				}
				st.refills += int64(x.count)
				row.kind = metaLease
			case "SET":
				st.setRows++
				if cur[k] || prev[k] {
					st.setRefills++
					st.refills += int64(x.count)
					row.kind = metaRefill
					if !cur[k] {
						st.setPrevOnly++
						row.kind = metaPrevOnly
					} else if !prev[k] && !earlier[k] {
						st.setLaterOnly++
						row.kind = metaLaterOnly
					}
					break
				}
				row.kind = metaSet
				st.writes += int64(x.count)
			case "DELETE":
				row.kind = metaDelete
				st.writes += int64(x.count)
			default:
				st.otherRows++
				continue
			}
			row.first = !seen[x.use]
			seen[x.use] = true
			emit(x.use, x.time, row)
		}
		sec = sec[:0]
	}
	var now int64
	for sc.Scan() {
		x, ok := parseMeta(sc.Text())
		if !ok {
			continue
		}
		if x.time != now {
			flush()
			if x.time == now+1 {
				prev = cur
			} else {
				prev = map[metaKey]bool{}
			}
			cur = map[metaKey]bool{}
			now = x.time
		}
		if (x.op == "GET" || x.op == "GET_LEASE") && x.hits < x.count {
			cur[metaKey{x.h, x.use}] = true
		}
		sec = append(sec, x)
	}
	flush()
	if err := sc.Err(); err != nil {
		log.Fatal(err)
	}
	return st
}

const (
	metaRowBytes = 19
	metaFirst    = 0x80 // flag in the kind byte
)

func encodeMeta(row metaRow) []byte {
	b := make([]byte, metaRowBytes)
	binary.LittleEndian.PutUint64(b[0:], row.h)
	binary.LittleEndian.PutUint32(b[8:], row.size)
	binary.LittleEndian.PutUint32(b[12:], row.count)
	binary.LittleEndian.PutUint16(b[16:], row.ksize)
	b[18] = byte(row.kind)
	if row.first {
		b[18] |= metaFirst
	}
	return b
}

// metaSplit writes the first limit requests of every application in each half
// of the trace (split at time mid) to dir/<application>.<0|1>.bin. Applications
// whose files stay under least requests are removed at the end.
func metaSplit(in io.Reader, dir string, mid int64, limit, least int64) {
	type out struct {
		f *os.File
		w *bufio.Writer
		n int64
	}
	files := map[string]*out{}
	st := interpretMeta(in, func(use string, t int64, row metaRow) {
		half := "0"
		if t >= mid {
			half = "1"
		}
		name := use + "." + half
		o := files[name]
		if o == nil {
			f, err := os.Create(filepath.Join(dir, name+".bin"))
			if err != nil {
				log.Fatal(err)
			}
			o = &out{f: f, w: bufio.NewWriterSize(f, 1<<15)}
			files[name] = o
		}
		if o.n >= limit {
			return
		}
		row.count = uint32(min(int64(row.count), limit-o.n))
		o.n += row.requests()
		if _, err := o.w.Write(encodeMeta(row)); err != nil {
			log.Fatal(err)
		}
	})
	names := make([]string, 0, len(files))
	for name, o := range files {
		if err := o.w.Flush(); err != nil {
			log.Fatal(err)
		}
		if err := o.f.Close(); err != nil {
			log.Fatal(err)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	kept := 0
	for _, name := range names {
		use := name[:len(name)-2]
		a, b := files[use+".0"], files[use+".1"]
		if a == nil || b == nil || a.n < least || b.n < least {
			_ = os.Remove(filepath.Join(dir, name+".bin"))
			continue
		}
		fmt.Printf("%s,%d\n", name, files[name].n)
		kept++
	}
	log.Printf("%+v", st)
	log.Printf("%d parts kept of %d", kept, len(files))
}

// readMeta returns the requests of one part under a variant of the interpretation:
// "" (the refill rule, rows in the order of the file), "shuffled" (the requests of
// each second in random order), "allsets" (every SET without a lease is a write)
// or "nosets" (only DELETE is a write). The two timing checks exclude matches
// solely in the previous second ("same") or later in file order ("prior").
// As for the Twitter traces, every request has
// the key's last value size in the part, which may come from a refill.
func readMeta(path, variant string, sizes *workload.SizeDist) []workload.Request {
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	return decodeMeta(b, variant, sizes)
}

// readMetaAnchored returns the requests of a variant with the main rule's byte
// footprint and the index where measurement starts: the position in the trace
// at which the main rule's warm-up ends. Every variant then measures the same
// reads under the same budget, and differs only in which stores it keeps.
func readMetaAnchored(path, variant string, sizes *workload.SizeDist) (reqs []workload.Request, from int, dataBytes int64) {
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	main := decodeMeta(b, "", sizes)
	dataBytes, _ = dataOf(main)
	reqs = decodeMeta(b, variant, sizes)
	return reqs, metaAnchor(b, variant, len(main)*48/100), dataBytes
}

// metaAnchor translates index from of the main reading into an index of a variant.
func metaAnchor(b []byte, variant string, from int) int {
	seen, at := 0, 0
	for i := 0; i+metaRowBytes <= len(b); i += metaRowBytes {
		kind := metaKind(b[i+18] &^ metaFirst)
		n := int(binary.LittleEndian.Uint32(b[i+12:]))
		kept := metaKept(kind, variant)
		if metaKept(kind, "") {
			if seen+n > from {
				if kept {
					at += from - seen
				}
				return at
			}
			seen += n
		}
		if kept {
			at += n
		}
	}
	return at
}

// metaKept says whether a variant replays rows of this kind.
func metaKept(kind metaKind, variant string) bool {
	switch kind {
	case metaLease:
		return false
	case metaSet:
		return variant != "nosets"
	case metaRefill, metaPrevOnly, metaLaterOnly:
		return variant == "allsets" || (variant == "same" && kind == metaPrevOnly) || (variant == "prior" && kind == metaLaterOnly)
	}
	return true
}

func decodeMeta(b []byte, variant string, sizes *workload.SizeDist) []workload.Request {
	known := map[uint64]uint32{}
	for i := 0; i+metaRowBytes <= len(b); i += metaRowBytes {
		if s := binary.LittleEndian.Uint32(b[i+8:]); s > 0 {
			known[binary.LittleEndian.Uint64(b[i:])] = s
		}
	}
	rng := rand.New(rand.NewSource(1))
	var reqs []workload.Request
	second := 0 // where the requests of the current second begin
	shuffle := func() {
		if variant == "shuffled" {
			x := reqs[second:]
			rng.Shuffle(len(x), func(i, j int) { x[i], x[j] = x[j], x[i] })
		}
		second = len(reqs)
	}
	for i := 0; i+metaRowBytes <= len(b); i += metaRowBytes {
		if b[i+18]&metaFirst != 0 {
			shuffle()
		}
		op := workload.Set
		kind := metaKind(b[i+18] &^ metaFirst)
		if !metaKept(kind, variant) {
			continue
		}
		if kind == metaRead {
			op = workload.Get
		}
		h := binary.LittleEndian.Uint64(b[i:])
		size := int(known[h])
		if size == 0 {
			size = sizes.ForKey(h)
		}
		// the key itself is anonymised, so its length goes into the size
		r := workload.Request{H: h, Op: op, Size: size + int(binary.LittleEndian.Uint16(b[i+16:])), Rank: -1}
		for n := binary.LittleEndian.Uint32(b[i+12:]); n > 0; n-- {
			reqs = append(reqs, r)
		}
	}
	shuffle()
	return reqs
}
