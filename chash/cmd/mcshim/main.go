// Command mcshim puts a real memcached (>= 1.6) into the testbed. It registers
// the memcached address with the membership service, heartbeats for it, and
// serves the cache-server admin protocol by translating each command to
// memcached's own (flush_all, stats, cache_memlimit). The proxies talk to
// memcached directly with the meta protocol.
//
//	memcached -p 11311 -U 0 &
//	mcshim -id 0 -memcached 127.0.0.1:11311 -admin :9301 -membership 127.0.0.1:9100
//
// SVC and MAXQ (the emulated service time) are accepted and ignored: the point
// of this mode is real server speed. CRASH stops the heartbeats only, so the
// membership service removes the server; memcached itself keeps answering.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"chash/internal/proto"
)

type shim struct {
	id         int
	mcAddr     string
	adminAddr  string
	membership string
	crashed    atomic.Bool
	memMu      sync.Mutex
	memConn    *proto.Conn
	base       map[string]float64 // counters at the last reset
}

// mcCommand sends one text command to memcached and returns the reply lines
// up to the terminating line (END or OK).
func (s *shim) mcCommand(cmd string) ([]string, error) {
	c, err := proto.Dial(s.mcAddr, 2*time.Second)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	if err := c.WriteLine(cmd); err != nil {
		return nil, err
	}
	if err := c.Flush(); err != nil {
		return nil, err
	}
	var out []string
	for {
		line, err := c.ReadLine()
		if err != nil {
			return out, err
		}
		switch {
		case line == "END" || line == "OK":
			return out, nil
		case strings.HasPrefix(line, "ERROR"), strings.HasPrefix(line, "CLIENT_ERROR"), strings.HasPrefix(line, "SERVER_ERROR"),
			strings.HasPrefix(line, "MEMLIMIT_TOO_SMALL"):
			return out, fmt.Errorf("memcached: %s", line)
		}
		out = append(out, line)
	}
}

func (s *shim) counters() (map[string]float64, error) {
	lines, err := s.mcCommand("stats")
	if err != nil {
		return nil, err
	}
	m := map[string]float64{}
	for _, l := range lines {
		f := strings.Fields(l) // STAT name value
		if len(f) == 3 {
			if v, err := strconv.ParseFloat(f[2], 64); err == nil {
				m[f[1]] = v
			}
		}
	}
	return m, nil
}

func (s *shim) resetStats() {
	if m, err := s.counters(); err == nil {
		s.base = m
	}
}

func (s *shim) stats() string {
	m, err := s.counters()
	if err != nil {
		return "E " + err.Error()
	}
	d := func(k string) float64 { return m[k] - s.base[k] }
	gets, sets := d("cmd_get"), d("cmd_set")
	dels := d("delete_hits") + d("delete_misses")
	out := map[string]any{
		"id": s.id, "ops": gets + sets + dels, "gets": gets, "hits": d("get_hits"), "sets": sets, "dels": dels,
		"rejected": 0, "inflight": 0, "max_queue": 0, "items": m["curr_items"], "bytes": m["bytes"],
		"capacity": m["limit_maxbytes"], "tail_age": 0, "crashed": s.crashed.Load(), "memcached": true,
	}
	b, _ := json.Marshal(out)
	return "J " + string(b)
}

// setCap applies a byte budget with cache_memlimit and empties the cache.
// memcached accepts whole megabytes and at least 8 MB, so smaller budgets are
// rounded up (logged, since the cache is then larger than requested).
func (s *shim) setCap(bytes int64) error {
	mb := (bytes + (1<<20 - 1)) >> 20
	if mb < 8 {
		log.Printf("CAP %d bytes is below memcached's 8 MB minimum; using 8 MB", bytes)
		mb = 8
	}
	if _, err := s.mcCommand(fmt.Sprintf("cache_memlimit %d", mb)); err != nil {
		return err
	}
	_, err := s.mcCommand("flush_all")
	return err
}

func (s *shim) handleAdmin(c net.Conn) {
	pc := proto.NewConn(c)
	defer pc.Close()
	for {
		line, err := pc.ReadLine()
		if err != nil {
			return
		}
		f := strings.Fields(line)
		resp := "O"
		fail := func(err error) {
			if err != nil {
				resp = "E " + err.Error()
			}
		}
		switch {
		case len(f) == 0:
			resp = "E empty"
		case f[0] == "STATS":
			resp = s.stats()
		case f[0] == "FLUSH" || f[0] == "RECOVER":
			_, err := s.mcCommand("flush_all")
			fail(err)
			s.resetStats()
			s.crashed.Store(false)
		case f[0] == "CAP" && len(f) == 2:
			n, _ := strconv.ParseInt(f[1], 10, 64)
			fail(s.setCap(n))
			s.resetStats()
		case f[0] == "RESETSTATS":
			s.resetStats()
		case f[0] == "SVC" || f[0] == "MAXQ" || f[0] == "OPCOST":
			// Real speed: the emulated service time does not apply.
		case f[0] == "CRASH":
			s.crashed.Store(true)
		case f[0] == "JOIN" || f[0] == "LEAVE":
			fail(s.sendMembership(fmt.Sprintf("%s %d", f[0], s.id)))
		default:
			resp = "E unknown command"
		}
		if pc.WriteLine(resp) != nil || pc.Flush() != nil {
			return
		}
	}
}

func (s *shim) sendMembership(line string) error {
	s.memMu.Lock()
	defer s.memMu.Unlock()
	if s.memConn == nil {
		return fmt.Errorf("not connected to membership")
	}
	if err := s.memConn.WriteLine(line); err != nil {
		return err
	}
	return s.memConn.Flush()
}

func (s *shim) heartbeat(interval time.Duration) {
	for {
		c, err := proto.Dial(s.membership, time.Second)
		if err != nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		s.memMu.Lock()
		s.memConn = c
		s.memMu.Unlock()
		if s.sendMembership(fmt.Sprintf("REG %d %s %s", s.id, s.mcAddr, s.adminAddr)) != nil {
			c.Close()
			continue
		}
		for {
			time.Sleep(interval)
			if s.crashed.Load() {
				continue
			}
			if s.sendMembership(fmt.Sprintf("HB %d", s.id)) != nil {
				break
			}
		}
		s.memMu.Lock()
		s.memConn = nil
		s.memMu.Unlock()
		c.Close()
	}
}

func main() {
	id := flag.Int("id", 0, "server ID")
	mcAddr := flag.String("memcached", "127.0.0.1:11211", "memcached address (advertised to proxies)")
	admin := flag.String("admin", ":9301", "admin listen address")
	advAdmin := flag.String("advertise-admin", "", "admin address advertised (host:port)")
	membership := flag.String("membership", "127.0.0.1:9100", "membership service address")
	hb := flag.Duration("heartbeat", 100*time.Millisecond, "heartbeat interval")
	flag.Parse()
	s := &shim{id: *id, mcAddr: *mcAddr, adminAddr: *advAdmin, membership: *membership, base: map[string]float64{}}
	if s.adminAddr == "" {
		if strings.HasPrefix(*admin, ":") {
			s.adminAddr = "127.0.0.1" + *admin
		} else {
			s.adminAddr = *admin
		}
	}
	s.resetStats()
	go s.heartbeat(*hb)
	ln, err := net.Listen("tcp", *admin)
	if err != nil {
		log.Fatal(err)
	}
	for {
		c, err := ln.Accept()
		if err != nil {
			continue
		}
		go s.handleAdmin(c)
	}
}
