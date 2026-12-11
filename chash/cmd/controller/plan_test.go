package main

import (
	"strconv"
	"testing"
	"time"

	"chash/internal/policy"
)

// TestQuietPeriodAfterReset checks that a controller that has lost its
// retired sets (start or reset) publishes replicas write-only until old
// copies have expired, unless told that every cache was just emptied, and
// that plan versions only grow.
func TestQuietPeriodAfterReset(t *testing.T) {
	c := &ctl{replicaTTL: 60 * time.Second, width: 64}
	c.resetLocked()
	const h = uint64(42)
	hs := strconv.FormatUint(h, 10)
	now := time.Now()
	c.plan[h] = &policy.Assignment{H: h, Servers: []int{3, 7}, Reads: []float64{0.5, 0.5}}
	c.addedAt[h] = map[int]time.Time{7: now.Add(-time.Hour)} // old enough to be readable

	p1 := c.wirePlanLocked(now)
	if !p1.All {
		t.Fatal("right after a reset, plans must tell writers to maintain every server")
	}
	if got := p1.Hot[hs].S; len(got) != 1 || got[0] != 3 {
		t.Fatalf("quiet period: readable set %v, want home only", got)
	}
	if got := p1.Retired[hs]; len(got) != 1 || got[0] != 7 {
		t.Fatalf("quiet period: replica must stay in the write set, got %v", got)
	}

	if err := c.setParam("cold=1"); err != nil {
		t.Fatal(err)
	}
	p2 := c.wirePlanLocked(now)
	if p2.All {
		t.Fatal("after cold=1 the all-servers period must end")
	}
	if got := p2.Hot[hs].S; len(got) != 2 {
		t.Fatalf("after cold=1: readable set %v, want both servers", got)
	}
	if p2.Ver <= p1.Ver {
		t.Fatalf("plan version did not grow: %d then %d", p1.Ver, p2.Ver)
	}

	// A restarted controller starts above every version issued before. (Plans
	// are at least a control period apart, so versions never run ahead of the
	// millisecond clock by more than a restart takes.)
	time.Sleep(5 * time.Millisecond)
	c2 := &ctl{replicaTTL: 60 * time.Second, width: 64}
	c2.resetLocked()
	if p3 := c2.wirePlanLocked(time.Now()); p3.Ver <= p2.Ver {
		t.Fatalf("restarted controller issued version %d <= %d", p3.Ver, p2.Ver)
	}
}
