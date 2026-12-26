package main

import (
	"math"
	"strings"
	"testing"

	"chash/internal/shadow"
	"chash/workload"
)

// Rows of one second list a refill before the read that missed.
func TestInterpretMeta(t *testing.T) {
	trace := `op_time,key,key_size,op,op_count,size,cache_hits,ttl,usecase,sub_usecase
10,0a,5,SET,1,100,0,60,1,1
10,0a,5,GET,3,0,0,0,1,1
11,0a,5,SET,1,100,0,60,1,1
13,0a,5,SET,1,100,0,60,1,1
13,0a,5,GET,2,100,2,0,1,1
13,0a,5,SET,1,100,0,60,2,2
14,0b,5,SET_LEASE,1,100,0,60,1,1
15,0b,5,DELETE,1,0,0,0,1,1
`
	var got []string
	parts := map[string][]byte{}
	st := interpretMeta(strings.NewReader(trace), func(use string, _ int64, r metaRow) {
		got = append(got, use+"rdsflpt"[r.kind:r.kind+1])
		parts[use] = append(parts[use], encodeMeta(r)...)
	})
	// The miss is later in file order (t) for the first store and in the previous second (p) for the next.
	if want := "1t 1r 1p 1s 1r 2s 1l 1d"; strings.Join(got, " ") != want {
		t.Fatalf("got %v, want %s", got, want)
	}
	if st.reads != 5 || st.writes != 3 || st.refills != 3 || st.setRefills != 2 {
		t.Fatalf("%+v", st)
	}
	sizes := (&workload.SizeDist{}).WithMin(8) // empty: a key without a known size would panic
	for variant, want := range map[string]string{
		"": "rrrwrrw", "nosets": "rrrrrw", "allsets": "wrrrwwrrw",
		"same": "rrrwwrrw", "prior": "wrrrwrrw",
	} {
		var ops string
		for _, r := range decodeMeta(parts["1"], variant, sizes) {
			ops += "rw"[r.Op : r.Op+1]
			if r.Size != 105 {
				t.Errorf("%s: size %d, want 105 (value and key)", variant, r.Size)
			}
		}
		if ops != want {
			t.Errorf("%q: %s, want %s", variant, ops, want)
		}
	}
	if n := len(decodeMeta(parts["1"], "shuffled", sizes)); n != 7 {
		t.Errorf("shuffled: %d requests, want 7", n)
	}
}

// Whatever a variant does with stores, it must measure the reads that the main rule measures.
func TestMetaAnchorKeepsReads(t *testing.T) {
	var b []byte
	kinds := []metaKind{metaRefill, metaRead, metaSet, metaLaterOnly, metaRead, metaLease, metaDelete, metaPrevOnly, metaRead}
	for i, k := range kinds {
		b = append(b, encodeMeta(metaRow{h: uint64(i % 3), size: 100, count: uint32(i%2 + 2), kind: k})...)
	}
	sizes := (&workload.SizeDist{}).WithMin(8)
	readsFrom := func(reqs []workload.Request, from int) (n int) {
		for _, r := range reqs[from:] {
			if r.Op == workload.Get {
				n++
			}
		}
		return n
	}
	main := decodeMeta(b, "", sizes)
	for from := 0; from <= len(main); from++ {
		if got := metaAnchor(b, "", from); got != from {
			t.Fatalf("main rule: anchor %d, want %d", got, from)
		}
		for _, v := range []string{"allsets", "nosets", "same", "prior"} {
			got, want := readsFrom(decodeMeta(b, v, sizes), metaAnchor(b, v, from)), readsFrom(main, from)
			if got != want {
				t.Errorf("%s from %d: %d reads, want %d", v, from, got, want)
			}
		}
	}
}

func TestMetaTimingLabels(t *testing.T) {
	trace := `10,0a,5,SET_LEASE,1,100,0,60,1,1
10,0a,5,GET_LEASE,1,0,0,0,1,1
10,0a,5,SET_LEASE,1,100,0,60,1,1
11,0a,5,SET_LEASE,1,100,0,60,1,1
11,0a,5,SET,1,100,0,60,2,2
`
	var rows []byte
	stats := interpretMeta(strings.NewReader(trace), func(_ string, _ int64, r metaRow) {
		rows = append(rows, encodeMeta(r)...)
	})
	if stats.leaseByRule != 3 || stats.leasePrevOnly != 1 || stats.leaseLaterOnly != 1 || stats.setRefills != 0 {
		t.Fatalf("unexpected matches: %+v", stats)
	}
	for _, variant := range []string{"same", "prior", "allsets"} {
		if len(decodeMeta(rows, variant, &workload.SizeDist{})) != 2 {
			t.Errorf("%s must preserve the read and other tenant's store and exclude all lease fills", variant)
		}
	}
}

func TestObjectPolicy(t *testing.T) {
	get, set := workload.Request{H: 1, Op: workload.Get, Size: 1}, workload.Request{H: 1, Op: workload.Set, Size: 1}
	run := func(ratio float64, act shadow.Action, reqs ...workload.Request) int64 {
		p := &objectPolicy{ratio: ratio, act: act, main: newLRU(math.MaxInt64), hist: map[uint64]*writesBetweenReads{}}
		for _, r := range reqs {
			p.step(r, true)
		}
		return p.db
	}
	// Three writes between reads. At a ratio of 0.1 the copy is kept up to date; at
	// 0.5 the rule deletes from the second round on.
	round := []workload.Request{set, set, set, get}
	seq := append([]workload.Request{get}, append(append(append([]workload.Request{}, round...), round...), round...)...)
	if n := run(0.1, shadow.Update, seq...); n != 1 {
		t.Errorf("ratio 0.1: %d database reads, want 1", n)
	}
	if n := run(0.5, shadow.Update, seq...); n != 3 {
		t.Errorf("ratio 0.5: %d database reads, want 3", n)
	}
	if u, i := run(0.1, shadow.Update, set, get), run(0.1, shadow.Install, set, get); u != 1 || i != 0 {
		t.Errorf("write before the first read: update %d, install %d database reads", u, i)
	}
}
