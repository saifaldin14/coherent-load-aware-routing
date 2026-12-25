package workload

import (
	"strings"
	"testing"
)

func TestInterpret(t *testing.T) {
	// time,key,key size,value size,client,operation,ttl
	const trace = `0,a,1,0,1,get,0
1,a,1,40,1,set,0
1,b,1,9,1,get,0
1,b,1,9,1,set,0
2,c,1,0,1,get,0
2,c,1,9,2,set,0
3,d,1,0,1,get,0
8,d,1,9,1,add,0
9,e,1,0,1,delete,0
9,e,1,9,1,incr,0
`
	recs, err := ScanTrace(strings.NewReader(trace), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		window  int64
		refills int
		ops     string
	}{
		{1, 1, "get get set get set get add set set"}, // only a's set follows its own recent miss
		{10, 2, "get get set get set get set set"},    // d's late add is a refill too
		{-1, 0, "get set get set get set get add set set"},
	} {
		out, n := Interpret(recs, c.window)
		var ops []string
		for _, r := range out {
			ops = append(ops, r.Op)
		}
		if got := strings.Join(ops, " "); n != c.refills || got != c.ops {
			t.Errorf("window %d: %d refills, ops %q; want %d, %q", c.window, n, got, c.refills, c.ops)
		}
		if c.window >= 0 && out[0].ValueSize != 40 {
			t.Errorf("window %d: the miss did not take the refill's size", c.window)
		}
	}
}

func TestCausalReplay(t *testing.T) {
	const trace = `5,a,1,0,1,get,0
6,a,1,40,1,set,60
7,a,1,90,2,set,0
8,a,1,0,1,get,0
`
	recs, err := ScanTrace(strings.NewReader(trace), 0)
	if err != nil {
		t.Fatal(err)
	}
	view, _ := Interpret(recs, 1)
	reqs, times, ttls := CausalReplay(view, FixedSizes(7), "")
	if len(reqs) != 3 || reqs[0].Size != 40 || reqs[1].Size != 90 || reqs[2].Size != 90 {
		t.Fatalf("sizes: %+v", reqs)
	}
	if times[0] != 5 || ttls[0] != 60 || ttls[1] != 60 || reqs[1].Op != Set {
		t.Fatalf("times %v ttls %v", times, ttls)
	}
}
