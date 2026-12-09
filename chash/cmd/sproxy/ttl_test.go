package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"net"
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

// directConn executes each request immediately (no scheduler), reusing the
// checker's in-memory cache and database executors.
type directConn struct {
	exec    func(req []byte) ([]byte, int, string, bool)
	in, out bytes.Buffer
}

func (c *directConn) Write(b []byte) (int, error) {
	c.in.Write(b)
	for {
		if _, _, _, ok := c.exec(c.in.Bytes()); !ok { // parse
			break
		}
		rep, used, _, _ := c.exec(c.in.Bytes()) // execute
		c.out.Write(rep)
		c.in.Next(used)
	}
	return len(b), nil
}
func (c *directConn) Read(b []byte) (int, error) {
	if c.out.Len() == 0 {
		return 0, errors.New("no reply")
	}
	return c.out.Read(b)
}
func (c *directConn) Close() error                     { return nil }
func (c *directConn) LocalAddr() net.Addr              { return nil }
func (c *directConn) RemoteAddr() net.Addr             { return nil }
func (c *directConn) SetDeadline(time.Time) error      { return nil }
func (c *directConn) SetReadDeadline(time.Time) error  { return nil }
func (c *directConn) SetWriteDeadline(time.Time) error { return nil }

// TestReplicaUpdateKeepsTTL checks that an in-place update of a non-home
// replica keeps the replica TTL. A replica copy that never expired could
// outlive the retirement window, and a server re-added to the key's replica
// set would then serve it after newer writes (stale read).
func TestReplicaUpdateKeepsTTL(t *testing.T) {
	const key = "hot"
	h := hashing.String(key)
	ids := []int{0, 1}
	caches := []*lru.LRU{lru.New(1 << 20), lru.New(1 << 20)}
	db := &versionDB{ver: map[string]uint64{}}
	p := &sproxy{
		pools: map[int]*pool{}, view: map[int]string{0: "s0", 1: "s1"}, cacheTimeout: time.Second,
		backendTimeout: time.Second, leaseTTL: 10, replicaTTL: 1, zWait: time.Millisecond, syncFill: true,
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
	r, _ := router.New("memento", ids, router.Options{})
	p.r, p.kind, p.scheme = r, kindPlan, "plan"
	p.setMembersLocked()
	home := r.Lookup(h)
	other := 1 - home
	hs := strconv.FormatUint(h, 10)
	pl := &Plan{Hot: map[string]*hotKey{hs: {S: []int{home, other}, W: []float64{1, 1}}}, Upd: []string{hs}}
	if err := pl.compile(); err != nil {
		t.Fatal(err)
	}
	p.plan.Store(pl)

	old := make([]byte, 16)
	binary.LittleEndian.PutUint64(old, 1)
	for _, c := range caches {
		c.MetaSet(key, old, 0, 0) // both copies hold v1
	}
	val := make([]byte, 16)
	binary.LittleEndian.PutUint64(val, 2)
	if err := p.write(key, "S "+key+" 16\n", val); err != nil {
		t.Fatal(err)
	}
	for _, s := range []int{home, other} {
		found, v, _, _ := caches[s].MetaGet(key, 0, nil)
		if !found || binary.LittleEndian.Uint64(v) != 2 {
			t.Fatalf("server %d: copy not updated in place (found=%v)", s, found)
		}
	}
	time.Sleep(1200 * time.Millisecond)
	if found, _, _, _ := caches[other].MetaGet(key, 0, nil); found {
		t.Fatal("updated replica copy never expires: it can outlive the retirement window")
	}
	if found, _, _, _ := caches[home].MetaGet(key, 0, nil); !found {
		t.Fatal("home copy should not expire")
	}
}
