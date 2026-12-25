package shadow

import "testing"

func TestExpiry(t *testing.T) {
	c := NewLRU(1000)
	c.Now, c.TTL = 10, 5
	c.Put(1, 10)
	if c.Now = 14; !c.Get(1) {
		t.Fatal("expired early")
	}
	if c.Now = 15; c.Has(1) {
		t.Fatal("not expired")
	}
	c.Write(1, 10, Update) // an expired copy is not updated
	if c.Has(1) || c.Get(1) {
		t.Fatal("update revived an expired copy")
	}
	c.Write(1, 10, Install)
	if !c.Get(1) {
		t.Fatal("install did not store")
	}
}

// A margin keeps deleting when another action is only slightly better.
func TestMargin(t *testing.T) {
	for _, c := range []struct {
		margin float64
		want   Action
	}{{0, Install}, {0.05, Delete}, {0.01, Install}} {
		ch := NewChooser(1<<20, 1)
		ch.Margin = c.margin
		ch.miss = [NumActions]float64{100, 100, 97}
		ch.Advance(ch.Epoch)
		if ch.Action() != c.want {
			t.Errorf("margin %.2f: action %d, want %d", c.margin, ch.Action(), c.want)
		}
	}
}
