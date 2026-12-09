package mc

import (
	"os"
	"strconv"
	"testing"
	"time"

	"chash/internal/proto"
)

// TestRealMemcachedUpdates checks, against a real memcached, the behaviours
// CoLA's in-place updates rely on beyond the lease sequence of
// TestRealMemcached: CAS conflicts, placeholders seen by an updater, and
// replica TTLs. Runs only when MC_ADDR is set.
func TestRealMemcachedUpdates(t *testing.T) {
	addr := os.Getenv("MC_ADDR")
	if addr == "" {
		t.Skip("MC_ADDR not set")
	}
	dial := func() *proto.Conn {
		c, err := proto.Dial(addr, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	a, b := dial(), dial()
	defer a.Close()
	defer b.Close()
	key := "upd-test-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	val := func(v byte) []byte { return []byte{v, 0, 0, 0, 0, 0, 0, 0} }

	// A version-guarded update succeeds with the current CAS token and fails
	// with a token another writer has already consumed.
	if ok, _ := Set(a, key, val(1), 0, 0); !ok {
		t.Fatal("plain set failed")
	}
	_, r, err := Get(a, key, 0, nil)
	if err != nil || !r.Hit || r.CAS == 0 {
		t.Fatalf("read for update: %+v %v", r, err)
	}
	if ok, _ := Set(b, key, val(2), r.CAS, 0); !ok {
		t.Fatal("update with the current token failed")
	}
	if ok, _ := Set(a, key, val(3), r.CAS, 0); ok {
		t.Fatal("update with a consumed token succeeded")
	}

	// An updater (no lease request) must not mistake a lease placeholder for
	// a value; the proxy deletes such placeholders.
	ph := key + "-ph"
	if _, w, _ := Get(a, ph, 10, nil); !w.Win {
		t.Fatalf("lease not won: %+v", w)
	}
	_, u, err := Get(b, ph, 0, nil)
	if err != nil || u.Hit || (!u.Other && u.CAS == 0) {
		t.Fatalf("placeholder seen by updater: %+v %v", u, err)
	}

	// Replica copies carry a TTL and expire.
	ttl := key + "-ttl"
	if ok, _ := Set(a, ttl, val(4), 0, 1); !ok {
		t.Fatal("set with TTL failed")
	}
	time.Sleep(2100 * time.Millisecond)
	if _, e, _ := Get(a, ttl, 0, nil); e.Hit {
		t.Fatal("copy with TTL 1 s did not expire")
	}
}
