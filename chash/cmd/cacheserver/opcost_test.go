package main

import (
	"net"
	"testing"
	"time"

	"chash/internal/lru"
	"chash/internal/mc"
	"chash/internal/proto"
)

// TestOpCostScalesServiceTime checks the OPCOST model: a delete of a missing
// key can be made cheaper than other operations, and by default every
// operation costs the same.
func TestOpCostScalesServiceTime(t *testing.T) {
	// A long service time keeps scheduling overhead small next to it.
	s := &server{cache: lru.New(1 << 20), svc: 10 * time.Millisecond}
	a, b := net.Pipe()
	go s.handleData(b)
	defer a.Close()
	c := proto.NewConn(a)
	timeDeletes := func(n int) time.Duration {
		t0 := time.Now()
		for i := 0; i < n; i++ {
			if err := mc.Delete(c, "absent"); err != nil {
				t.Fatal(err)
			}
		}
		return time.Since(t0)
	}
	uniform := timeDeletes(20)
	s.svcMu.Lock()
	s.opCost = map[string]float64{"md_absent": 0.1}
	s.svcMu.Unlock()
	s.opCostOn.Store(true)
	cheap := timeDeletes(20)
	if uniform < 190*time.Millisecond || cheap > uniform/2 {
		t.Fatalf("uniform %v, with md_absent=0.1 %v: want about 200ms and under half of it", uniform, cheap)
	}
}
