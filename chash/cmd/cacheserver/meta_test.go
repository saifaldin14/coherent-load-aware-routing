package main

import (
	"net"
	"testing"

	"chash/internal/lru"
	"chash/internal/mc"
	"chash/internal/proto"
)

func pipeServer(t *testing.T) *proto.Conn {
	s := &server{cache: lru.New(1 << 20)}
	a, b := net.Pipe()
	go s.handleData(b)
	t.Cleanup(func() { a.Close() })
	return proto.NewConn(a)
}

func TestMetaLeaseBlocksStaleFill(t *testing.T) {
	c := pipeServer(t)
	// Reader A misses and wins the lease.
	_, a, err := mc.Get(c, "k", 10, nil)
	if err != nil || !a.Win || a.Hit {
		t.Fatalf("first reader should win the lease: %+v %v", a, err)
	}
	// Reader B sees A's lease and must not fill.
	_, b, _ := mc.Get(c, "k", 10, nil)
	if !b.Other || b.Win || b.Hit {
		t.Fatalf("second reader should see Z: %+v", b)
	}
	// A writer updates the database and invalidates.
	if err := mc.Delete(c, "k"); err != nil {
		t.Fatal(err)
	}
	// A's fill (old value) must be rejected.
	if ok, _ := mc.Set(c, "k", []byte("old"), a.CAS, 0); ok {
		t.Fatal("stale fill accepted after invalidation")
	}
	// The next reader wins a fresh lease and its fill succeeds.
	_, d, _ := mc.Get(c, "k", 10, nil)
	if !d.Win {
		t.Fatalf("expected a new lease: %+v", d)
	}
	if ok, _ := mc.Set(c, "k", []byte("new"), d.CAS, 0); !ok {
		t.Fatal("valid fill rejected")
	}
	v, e, _ := mc.Get(c, "k", 10, nil)
	if !e.Hit || string(v) != "new" {
		t.Fatalf("expected hit with new value, got %q %+v", v, e)
	}
	// Plain get without vivify on a missing key reports a miss only.
	if _, r, _ := mc.Get(c, "absent", 0, nil); r.Hit || r.Win || r.Other {
		t.Fatalf("plain miss: %+v", r)
	}
}
