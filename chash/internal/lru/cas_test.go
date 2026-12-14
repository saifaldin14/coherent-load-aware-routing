package lru

import "testing"

// TestCASNotReusedAfterRestart checks that a server started later never
// reissues a CAS token of an earlier one, so a fill holding a token from before
// a restart cannot match a new lease placeholder.
func TestCASNotReusedAfterRestart(t *testing.T) {
	a := New(1 << 20)
	var last uint64
	for i := 0; i < 1000; i++ {
		_, _, last, _ = a.MetaGet("k", 1, nil)
		a.Del("k")
	}
	b := New(1 << 20)
	if _, _, first, _ := b.MetaGet("k", 1, nil); first <= last {
		t.Fatalf("restarted server issued token %d <= %d from before the restart", first, last)
	}
}
