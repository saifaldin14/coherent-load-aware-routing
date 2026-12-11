package main

import (
	"encoding/binary"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"chash/internal/hashing"
	"chash/internal/lru"
	"chash/internal/proto"
	"chash/internal/sketch"
	"chash/router"
)

// newTwoServerProxy returns a proxy whose plan spreads key over both servers
// (delete on write). down[i] makes cache server i unreachable.
func newTwoServerProxy(t *testing.T, key string, down [2]bool) (*sproxy, []*lru.LRU, *versionDB) {
	t.Helper()
	h := hashing.String(key)
	caches := []*lru.LRU{lru.New(1 << 20), lru.New(1 << 20)}
	db := &versionDB{ver: map[string]uint64{}}
	p := &sproxy{
		pools: map[int]*pool{}, view: map[int]string{0: "s0", 1: "s1"}, cacheTimeout: 50 * time.Millisecond,
		backendTimeout: time.Second, leaseTTL: 10, replicaTTL: 60, zWait: time.Millisecond, syncFill: true,
		cms: sketch.NewCounter(64), topk: sketch.NewTopK(4), spread: newSpreadMap(),
	}
	p.flights = &flightGroup{m: map[uint64]*flight{}, coalesced: &p.c.coalesced}
	p.dialer = func(addr string) (*proto.Conn, error) {
		if addr == "db" {
			return proto.NewConn(&directConn{exec: db.exec()}), nil
		}
		i, _ := strconv.Atoi(strings.TrimPrefix(addr, "s"))
		if down[i] {
			return nil, errors.New("server unreachable")
		}
		return proto.NewConn(&directConn{exec: cacheExec(caches[i])}), nil
	}
	p.backend = &pool{addr: "db", maxIdle: 4, dial: p.dialer}
	r, _ := router.New("memento", []int{0, 1}, router.Options{})
	p.r, p.kind, p.scheme = r, kindPlan, "plan"
	p.setMembersLocked()
	home := r.Lookup(h)
	hs := strconv.FormatUint(h, 10)
	pl := &Plan{Hot: map[string]*hotKey{hs: {S: []int{home, 1 - home}, W: []float64{1, 1}}}}
	if err := pl.compile(); err != nil {
		t.Fatal(err)
	}
	p.plan.Store(pl)
	p.planAt.Store(time.Now().UnixNano())
	return p, caches, db
}

// TestWriteFailsWhenInvalidationFails checks that a write is not acknowledged
// while a copy on a server that is still in the view could not be removed.
func TestWriteFailsWhenInvalidationFails(t *testing.T) {
	const key = "hot"
	val := make([]byte, 16)
	binary.LittleEndian.PutUint64(val, 2)

	p, _, _ := newTwoServerProxy(t, key, [2]bool{})
	if err := p.write(key, "S "+key+" 16\n", val); err != nil {
		t.Fatalf("all servers reachable: write failed: %v", err)
	}

	for down := 0; down < 2; down++ {
		var d [2]bool
		d[down] = true
		p, _, _ := newTwoServerProxy(t, key, d)
		err := p.write(key, "S "+key+" 16\n", val)
		if !errors.Is(err, errInvalidation) {
			t.Fatalf("server %d unreachable but in the view: want errInvalidation, got %v", down, err)
		}
		if p.c.writeFailures.Load() != 1 {
			t.Fatalf("write_failures = %d, want 1", p.c.writeFailures.Load())
		}
		// Once the server has left the view, its copies can no longer be read,
		// so the write is acknowledged.
		p.mu.Lock()
		p.inView[down] = false
		p.mu.Unlock()
		if err := p.write(key, "S "+key+" 16\n", val); err != nil {
			t.Fatalf("server %d left the view: write should succeed, got %v", down, err)
		}
	}
}
