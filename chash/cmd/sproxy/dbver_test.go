package main

import (
	"encoding/binary"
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

// TestStoreAssignedVersions checks that when the store numbers writes itself
// (commit order), the proxy installs the store's version in every replica it
// updates in place, not the version the client put in the value.
func TestStoreAssignedVersions(t *testing.T) {
	const key = "hot"
	h := hashing.String(key)
	caches := []*lru.LRU{lru.New(1 << 20), lru.New(1 << 20)}
	db := &versionDB{ver: map[string]uint64{}, assign: true}
	p := &sproxy{
		pools: map[int]*pool{}, view: map[int]string{0: "s0", 1: "s1"}, cacheTimeout: time.Second,
		backendTimeout: time.Second, leaseTTL: 10, replicaTTL: 60, zWait: time.Millisecond, syncFill: true,
		cms: sketch.NewCounter(64), topk: sketch.NewTopK(4), spread: newSpreadMap(),
	}
	p.flights = &flightGroup{m: map[uint64]*flight{}, coalesced: &p.c.coalesced}
	p.dialer = func(addr string) (*proto.Conn, error) {
		if addr == "db" {
			return proto.NewConn(&directConn{exec: db.exec()}), nil
		}
		i, _ := strconv.Atoi(strings.TrimPrefix(addr, "s"))
		return proto.NewConn(&directConn{exec: cacheExec(caches[i])}), nil
	}
	p.backend = &pool{addr: "db", maxIdle: 4, dial: p.dialer}
	r, _ := router.New("memento", []int{0, 1}, router.Options{})
	p.r, p.kind, p.scheme = r, kindPlan, "plan"
	p.setMembersLocked()
	home := r.Lookup(h)
	hs := strconv.FormatUint(h, 10)
	pl := &Plan{Hot: map[string]*hotKey{hs: {S: []int{home, 1 - home}, W: []float64{1, 1}}}, Upd: []string{hs}}
	if err := pl.compile(); err != nil {
		t.Fatal(err)
	}
	p.plan.Store(pl)
	zero := make([]byte, 16)
	for _, c := range caches {
		c.MetaSet(key, zero, 0, 0) // both copies hold version 0
	}
	for want := uint64(1); want <= 2; want++ {
		val := make([]byte, 16)
		binary.LittleEndian.PutUint64(val, 999) // the client's number is ignored
		if err := p.write(key, "S "+key+" 16\n", val); err != nil {
			t.Fatal(err)
		}
		if got := binary.LittleEndian.Uint64(val); got != want {
			t.Fatalf("write %d: payload carries version %d, want the store's %d", want, got, want)
		}
		for s, c := range caches {
			found, v, _, _ := c.MetaGet(key, 0, nil)
			if !found || binary.LittleEndian.Uint64(v) != want {
				t.Fatalf("write %d: server %d holds %v (found=%v), want version %d", want, s, v[:8], found, want)
			}
		}
	}
}
