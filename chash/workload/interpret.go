package workload

import "chash/internal/hashing"

// Interpret reads a trace the way a look-aside database sees it
// (paper/REGISTRATIONS.md, "Update or delete"). A set or add is a refill when
// the previous request for its key was a get or gets that missed (value size
// 0), by the same client, at most window seconds earlier; refills are removed
// because the proxy fills on its own misses. Every other write, including
// delete, incr and decr, is returned as a set. A negative window keeps every
// set and add as a write. It returns the new records and the number of refills.
func Interpret(recs []TraceRecord, window int64) ([]TraceRecord, int) {
	type prev struct {
		miss   bool
		client string
		time   int64
		at     int // index in out
	}
	last := make(map[string]prev)
	out := make([]TraceRecord, 0, len(recs))
	refills := 0
	for _, r := range recs {
		p, seen := last[r.Key]
		switch r.Op {
		case "get", "gets":
			last[r.Key] = prev{miss: r.ValueSize == 0, client: r.Client, time: r.Time, at: len(out)}
			out = append(out, r)
			continue
		case "set", "add":
			if window >= 0 && seen && p.miss && p.client == r.Client && r.Time-p.time <= window {
				refills++
				if r.ValueSize > 0 {
					out[p.at].ValueSize = r.ValueSize // the size the miss was filled with
				}
				out[p.at].TTL = r.TTL
				last[r.Key] = prev{}
				continue
			}
		case "delete", "incr", "decr":
			r.Op = "set"
		}
		last[r.Key] = prev{}
		out = append(out, r)
	}
	return out, refills
}

// CausalReplay returns one request per record with the value size and TTL known
// at that moment: the record's own, else the key's last ones, else a size drawn
// from sizes and no TTL. (Replay gives every request the key's last size in the
// whole trace.) The three slices are parallel; times are the trace's seconds.
func CausalReplay(recs []TraceRecord, sizes *SizeDist, salt string) (reqs []Request, times, ttls []int64) {
	type state struct {
		size int
		ttl  int64
	}
	last := map[string]state{}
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
		st := last[r.Key]
		if r.ValueSize > 0 {
			st.size = r.ValueSize
		} else if st.size == 0 {
			st.size = sizes.ForKey(h)
		}
		if r.TTL > 0 {
			st.ttl = r.TTL
		}
		last[r.Key] = st
		reqs = append(reqs, Request{Key: key, H: h, Op: op, Size: max(st.size, sizes.min), Rank: -1})
		times, ttls = append(times, r.Time), append(ttls, st.ttl)
	}
	return reqs, times, ttls
}
