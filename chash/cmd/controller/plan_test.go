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

// TestUpdateKeysLimitsWriteRate checks CoLA's per-key choice: hot keys with
// at most upd_wmax writes/s are updated in place, hotter-written keys are
// invalidated, and other modes keep updating every written hot key.
func TestUpdateKeysLimitsWriteRate(t *testing.T) {
	hot := []policy.HotKey{{H: 1, Writes: 0}, {H: 2, Writes: 5}, {H: 3, Writes: 10}, {H: 4, Writes: 50}}
	got := updateKeys("cola", hot, 10)
	if got[1] || !got[2] || !got[3] || got[4] {
		t.Fatalf("cola, wmax 10: %v, want keys 2 and 3", got)
	}
	if got := updateKeys("cola", hot, 0); !got[4] || got[1] {
		t.Fatalf("cola, no limit: %v, want every written key", got)
	}
	if got := updateKeys("sel2", hot, 10); !got[4] {
		t.Fatalf("other modes are unchanged: %v", got)
	}
}

// TestSheddingThreshold checks that the threshold rises under persistent
// overload and decays once the load is clearly below the cap.
func TestSheddingThreshold(t *testing.T) {
	const mu, capL = 2000.0, 1800.0
	if got := nextTheta("cola", 2000, capL, 3, 0, mu); got <= 0 {
		t.Fatalf("persistent overload: threshold %v, want it to rise", got)
	}
	if got := nextTheta("cola", 1500, capL, 0, 10, mu); got >= 10 {
		t.Fatalf("below the cap: threshold %v, want it to decay", got)
	}
}

// TestQuietPeriodCoversLateFills checks that after a reset no replica becomes
// readable until copies filled by reads routed before the reset have expired:
// such a fill can land up to leaseBound after routing and lives replicaTTL.
func TestQuietPeriodCoversLateFills(t *testing.T) {
	c := &ctl{replicaTTL: 60 * time.Second, width: 64}
	c.resetLocked()
	const h = uint64(42)
	start := time.Now()
	c.plan[h] = &policy.Assignment{H: h, Servers: []int{3, 7}, Reads: []float64{0.5, 0.5}}
	c.addedAt[h] = map[int]time.Time{7: start.Add(-time.Hour)}
	hs := strconv.FormatUint(h, 10)
	if got := c.wirePlanLocked(start.Add(c.replicaTTL + planGrace + leaseBound/2)).Hot[hs].S; len(got) != 1 {
		t.Fatalf("replica readable %v before late fills from before the reset expired", got)
	}
	if got := c.wirePlanLocked(start.Add(c.replicaTTL + planGrace + leaseBound + time.Second)).Hot[hs].S; len(got) != 2 {
		t.Fatalf("replica still unreadable %v after the quiet period", got)
	}
}
