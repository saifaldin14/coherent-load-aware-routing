package mc

import (
	"os"
	"testing"
	"time"

	"chash/internal/proto"
)

// TestRealMemcached runs the lease sequence against a real memcached when
// MC_ADDR is set (e.g. MC_ADDR=127.0.0.1:11211).
func TestRealMemcached(t *testing.T) {
	addr := os.Getenv("MC_ADDR")
	if addr == "" {
		t.Skip("MC_ADDR not set")
	}
	c, err := proto.Dial(addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	key := "lease-test-" + time.Now().Format("150405.000000")
	_, a, err := Get(c, key, 10, nil)
	if err != nil || !a.Win || a.Hit {
		t.Fatalf("first reader should win: %+v %v", a, err)
	}
	_, b, err := Get(c, key, 10, nil)
	if err != nil || !b.Other || b.Win || b.Hit {
		t.Fatalf("second reader should see Z: %+v %v", b, err)
	}
	if err := Delete(c, key); err != nil {
		t.Fatal(err)
	}
	if ok, err := Set(c, key, []byte("old"), a.CAS, 0); ok || err != nil {
		t.Fatalf("stale fill accepted (%v %v)", ok, err)
	}
	_, d, _ := Get(c, key, 10, nil)
	if ok, err := Set(c, key, []byte("new"), d.CAS, 0); !d.Win || !ok || err != nil {
		t.Fatalf("valid fill rejected: %+v %v %v", d, ok, err)
	}
	v, e, _ := Get(c, key, 10, nil)
	if !e.Hit || string(v) != "new" {
		t.Fatalf("expected hit: %q %+v", v, e)
	}
	if ok, _ := Set(c, key+"x", []byte("plain"), 0, 5); !ok {
		t.Fatal("plain set failed")
	}
}
