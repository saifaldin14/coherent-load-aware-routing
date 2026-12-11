// Command backend is the backing key-value store. Every request costs a fixed
// service time and at most -concurrency requests are served at once; the rest
// wait in a FIFO queue, so a miss storm turns into real queueing delay.
//
// With -pg the store is a real PostgreSQL table kv(k text primary key,
// ver bigint, v bytea) reached through a pool of -concurrency connections.
//
// Values carry a version in their first 8 bytes (little endian). A write
// stores max(current, new) version, so the database always holds the newest
// acknowledged write and clients can detect stale cache reads.
//
// With VERSIONING assign the store instead orders writes itself: each write
// of a key gets the next version in commit order, which is written into the
// value's prefix and returned in the reply ("O <ver>").
package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"flag"
	"hash/maphash"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"chash/internal/proto"

	"github.com/jackc/pgx/v5/pgxpool"
)

// versions is the emulated store's version table (keys never written are at 0).
type versions struct {
	seed   maphash.Seed
	shards [256]struct {
		mu sync.Mutex
		m  map[string]uint64
	}
}

func newVersions() *versions {
	v := &versions{seed: maphash.MakeSeed()}
	for i := range v.shards {
		v.shards[i].m = map[string]uint64{}
	}
	return v
}

func (v *versions) shard(k string) int { return int(maphash.String(v.seed, k) & 255) }

func (v *versions) get(k string) uint64 {
	sh := &v.shards[v.shard(k)]
	sh.mu.Lock()
	defer sh.mu.Unlock()
	return sh.m[k]
}

func (v *versions) put(k string, ver uint64) {
	sh := &v.shards[v.shard(k)]
	sh.mu.Lock()
	if ver > sh.m[k] {
		sh.m[k] = ver
	}
	sh.mu.Unlock()
}

// next assigns the key's next version (commit order) and returns it.
func (v *versions) next(k string) uint64 {
	sh := &v.shards[v.shard(k)]
	sh.mu.Lock()
	defer sh.mu.Unlock()
	sh.m[k]++
	return sh.m[k]
}

func (v *versions) reset() {
	for i := range v.shards {
		v.shards[i].mu.Lock()
		v.shards[i].m = map[string]uint64{}
		v.shards[i].mu.Unlock()
	}
}

// Version reads the version prefix of a value (0 if shorter than 8 bytes).
func Version(val []byte) uint64 {
	if len(val) < 8 {
		return 0
	}
	return binary.LittleEndian.Uint64(val)
}

type backend struct {
	service  time.Duration
	slots    atomic.Pointer[chan struct{}] // swapped by CONC; in-flight requests release the channel they took
	requests atomic.Int64
	gets     atomic.Int64
	sets     atomic.Int64
	waiting  atomic.Int64
	maxWait  atomic.Int64

	// Deterministic mode (MODE vt): a FIFO queue in front of conc servers whose
	// finish times are computed virtually, so the capacity is exactly
	// conc/service even when timers overshoot. The default mode holds one of
	// conc slots while sleeping for the service time.
	vt     atomic.Bool
	vtMu   sync.Mutex
	vtFree []time.Time

	vers *versions
	pg   *pgxpool.Pool
	pgQ  atomic.Int64 // requests waiting for or holding a PostgreSQL connection
	// assign: the store assigns versions in commit order (VERSIONING assign).
	assign atomic.Bool
}

// value builds an n-byte value whose first 8 bytes hold ver.
func value(dst []byte, n int, ver uint64) []byte {
	if cap(dst) < n {
		dst = make([]byte, n)
	}
	dst = dst[:n]
	clear(dst)
	if n >= 8 {
		binary.LittleEndian.PutUint64(dst, ver)
	}
	return dst
}

func (b *backend) pgGet(key string, n int, dst []byte) ([]byte, error) {
	b.pgQ.Add(1)
	defer b.pgQ.Add(-1)
	var ver int64
	var v []byte
	err := b.pg.QueryRow(context.Background(), "SELECT ver, v FROM kv WHERE k=$1", key).Scan(&ver, &v)
	if err != nil && err.Error() != "no rows in result set" {
		return dst, err
	}
	dst = value(dst, n, uint64(ver))
	if len(v) > 8 {
		copy(dst[8:], v[min(8, len(v)):])
	}
	return dst, nil
}

func (b *backend) pgSet(key string, val []byte) error {
	b.pgQ.Add(1)
	defer b.pgQ.Add(-1)
	_, err := b.pg.Exec(context.Background(),
		"INSERT INTO kv(k, ver, v) VALUES($1, $2, $3) ON CONFLICT (k) DO UPDATE SET ver=EXCLUDED.ver, v=EXCLUDED.v WHERE kv.ver < EXCLUDED.ver",
		key, int64(Version(val)), val)
	return err
}

// pgSetAssign stores val under the next version of key and returns it.
func (b *backend) pgSetAssign(key string, val []byte) (uint64, error) {
	b.pgQ.Add(1)
	defer b.pgQ.Add(-1)
	var ver int64
	err := b.pg.QueryRow(context.Background(),
		"INSERT INTO kv(k, ver, v) VALUES($1, 1, $2) ON CONFLICT (k) DO UPDATE SET ver=kv.ver+1, v=EXCLUDED.v RETURNING ver",
		key, val).Scan(&ver)
	return uint64(ver), err
}

func (b *backend) workVT() {
	b.vtMu.Lock()
	k := 0
	for i := range b.vtFree {
		if b.vtFree[i].Before(b.vtFree[k]) {
			k = i
		}
	}
	now := time.Now()
	start := b.vtFree[k]
	if start.Before(now) {
		start = now
	}
	finish := start.Add(b.service)
	b.vtFree[k] = finish
	b.vtMu.Unlock()
	time.Sleep(time.Until(start))
	b.waiting.Add(-1)
	time.Sleep(time.Until(finish))
}

func (b *backend) work() {
	w := b.waiting.Add(1)
	for {
		m := b.maxWait.Load()
		if w <= m || b.maxWait.CompareAndSwap(m, w) {
			break
		}
	}
	if b.vt.Load() {
		b.workVT()
		return
	}
	slots := *b.slots.Load()
	slots <- struct{}{}
	b.waiting.Add(-1)
	time.Sleep(b.service)
	<-slots
}

func (b *backend) handle(c net.Conn) {
	pc := proto.NewConn(c)
	defer pc.Close()
	var buf, out []byte
	for {
		line, err := pc.ReadLine()
		if err != nil {
			return
		}
		f := strings.Fields(line)
		switch {
		case len(f) == 3 && f[0] == "G":
			n, _ := strconv.Atoi(f[2])
			b.requests.Add(1)
			b.gets.Add(1)
			if b.pg != nil {
				var perr error
				if out, perr = b.pgGet(f[1], n, out); perr != nil {
					err = pc.WriteLine("E " + perr.Error())
					break
				}
			} else {
				b.work()
				out = value(out, n, b.vers.get(f[1]))
			}
			err = pc.WriteValue('V', out, len(out))
		case len(f) == 3 && f[0] == "S":
			n, _ := strconv.Atoi(f[2])
			buf, err = pc.ReadPayload(n, buf)
			if err == nil {
				b.requests.Add(1)
				b.sets.Add(1)
				assign := b.assign.Load()
				var ver uint64
				if b.pg != nil {
					var perr error
					if assign {
						ver, perr = b.pgSetAssign(f[1], buf)
					} else {
						perr = b.pgSet(f[1], buf)
					}
					if perr != nil {
						err = pc.WriteLine("E " + perr.Error())
						break
					}
				} else {
					b.work()
					if assign {
						ver = b.vers.next(f[1])
					} else {
						b.vers.put(f[1], Version(buf))
					}
				}
				if assign {
					err = pc.WriteLine("O " + strconv.FormatUint(ver, 10))
				} else {
					err = pc.WriteLine("O")
				}
			}
		case len(f) == 2 && f[0] == "VERSIONING": // VERSIONING assign|client
			b.assign.Store(f[1] == "assign")
			err = pc.WriteLine("O")
		case len(f) == 1 && f[0] == "RESETVERSIONS":
			b.vers.reset()
			err = pc.WriteLine("O")
		case len(f) == 1 && f[0] == "STATS":
			m := map[string]any{
				"requests": b.requests.Load(), "gets": b.gets.Load(), "sets": b.sets.Load(),
				"waiting": b.waiting.Load(), "max_waiting": b.maxWait.Swap(b.waiting.Load()),
				"busy": len(*b.slots.Load()), "concurrency": cap(*b.slots.Load()), "vt": b.vt.Load(),
				"pg": b.pg != nil, "pg_queue": b.pgQ.Load(),
			}
			if b.pg != nil {
				m["waiting"] = max(0, b.pgQ.Load()-int64(b.pg.Config().MaxConns))
			}
			js, _ := json.Marshal(proto.AddResource(m))
			err = pc.WriteLine("J " + string(js))
		case len(f) == 2 && f[0] == "CONC":
			n, cerr := strconv.Atoi(f[1])
			if cerr != nil || n < 1 {
				err = pc.WriteLine("E bad concurrency")
				break
			}
			ch := make(chan struct{}, n)
			b.slots.Store(&ch)
			b.vtMu.Lock()
			b.vtFree = make([]time.Time, n)
			b.vtMu.Unlock()
			err = pc.WriteLine("O")
		case len(f) == 2 && f[0] == "MODE" && (f[1] == "vt" || f[1] == "sleep"):
			b.vt.Store(f[1] == "vt")
			err = pc.WriteLine("O")
		case len(f) == 1 && f[0] == "RESETSTATS":
			b.requests.Store(0)
			b.gets.Store(0)
			b.sets.Store(0)
			b.maxWait.Store(0)
			err = pc.WriteLine("O")
		default:
			err = pc.WriteLine("E bad request")
		}
		if err == nil {
			err = pc.Flush()
		}
		if err != nil {
			return
		}
	}
}

func main() {
	listen := flag.String("listen", ":9200", "listen address")
	service := flag.Duration("service", 5*time.Millisecond, "service time per request")
	conc := flag.Int("concurrency", 32, "requests served in parallel (PostgreSQL: pool size)")
	pgURL := flag.String("pg", "", "PostgreSQL URL; empty = emulated store")
	flag.Parse()
	b := &backend{service: *service, vers: newVersions()}
	if *pgURL != "" {
		cfg, err := pgxpool.ParseConfig(*pgURL)
		if err != nil {
			log.Fatal(err)
		}
		cfg.MaxConns = int32(*conc)
		cfg.MinConns = int32(*conc)
		if b.pg, err = pgxpool.NewWithConfig(context.Background(), cfg); err != nil {
			log.Fatal(err)
		}
		if err := b.pg.Ping(context.Background()); err != nil {
			log.Fatal(err)
		}
	}
	ch := make(chan struct{}, *conc)
	b.slots.Store(&ch)
	b.vtFree = make([]time.Time, *conc)
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("backend on %s: service=%v concurrency=%d", *listen, *service, *conc)
	for {
		c, err := ln.Accept()
		if err != nil {
			continue
		}
		go b.handle(c)
	}
}
