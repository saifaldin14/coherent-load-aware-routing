// Command cacheserver is a fixed-capacity LRU GET/SET server. It registers
// with the membership service and heartbeats; admin commands let the
// experiment runner flush it, resize it, make it join or leave gracefully, and
// emulate a crash (it stops heartbeating and stops answering requests).
package main

import (
	"bytes"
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

	"chash/internal/lru"
	"chash/internal/proto"
)

type server struct {
	id         int
	dataAddr   string
	adminAddr  string
	membership string
	cache      *lru.LRU

	crashed  atomic.Bool
	ops      atomic.Int64 // every data operation (the server's load)
	dels     atomic.Int64
	gets     atomic.Int64
	hits     atomic.Int64
	sets     atomic.Int64
	inflight atomic.Int64
	maxQ     atomic.Int64

	memMu   sync.Mutex
	memConn *proto.Conn

	// Optional service-time model: requests are served one at a time in
	// arrival order, each taking svc. Virtual finish times make the capacity
	// exactly 1/svc regardless of timer granularity.
	svcMu    sync.Mutex
	qBound   time.Duration
	rejected atomic.Int64
	svc      time.Duration
	nextFree time.Time
	// opCost scales svc per operation (OPCOST admin command); empty means
	// every operation costs svc. Keys: mg, ms, md (delete of a present key),
	// md_absent (delete of a missing key).
	opCost   map[string]float64
	opCostOn atomic.Bool
}

// serveTime blocks for the request's queueing delay plus service time. With
// a queue bound (MAXQ) and mayReject, a request that would wait longer than
// the bound is rejected at once and consumes no service time: it models a
// server that sheds work its clients have already given up on, so overload
// does not leave an ever-growing backlog behind.
func (s *server) serveTime(mayReject bool, op string) bool {
	s.svcMu.Lock()
	if s.svc <= 0 {
		s.svcMu.Unlock()
		return true
	}
	now := time.Now()
	start := s.nextFree
	if start.Before(now) {
		start = now
	}
	if mayReject && s.qBound > 0 && start.Sub(now) > s.qBound {
		s.svcMu.Unlock()
		s.rejected.Add(1)
		return false
	}
	cost := s.svc
	if m, ok := s.opCost[op]; ok {
		cost = time.Duration(float64(s.svc) * m)
	}
	finish := start.Add(cost)
	s.nextFree = finish
	s.svcMu.Unlock()
	time.Sleep(time.Until(finish))
	return true
}

func (s *server) handleData(c net.Conn) {
	pc := proto.NewConn(c)
	defer pc.Close()
	var buf, val []byte
	var out bytes.Buffer
	for {
		line, err := pc.ReadLine()
		if err != nil {
			return
		}
		if s.crashed.Load() {
			// A crashed machine never answers; keep the socket open but silent
			// so clients observe timeouts, as with a real host failure.
			for s.crashed.Load() {
				time.Sleep(10 * time.Millisecond)
			}
			return
		}
		q := s.inflight.Add(1)
		for {
			m := s.maxQ.Load()
			if q <= m || s.maxQ.CompareAndSwap(m, q) {
				break
			}
		}
		f := strings.Fields(line)
		s.ops.Add(1)
		meta := len(f) > 0 && len(f[0]) == 2 && f[0][0] == 'm'
		op := ""
		if meta {
			op = f[0]
			if op == "md" && len(f) >= 2 && s.opCostOn.Load() && !s.cache.Has(f[1]) {
				op = "md_absent"
			}
		}
		// Deletes are never rejected: a lost invalidation would leave a stale copy.
		if !s.serveTime(meta && f[0] != "md", op) {
			if f[0] == "ms" && len(f) >= 3 {
				n, _ := strconv.Atoi(f[2])
				if buf, err = pc.ReadPayload(n+2, buf); err != nil {
					return
				}
			}
			s.inflight.Add(-1)
			if pc.WriteLine("SERVER_ERROR busy\r") != nil || pc.Flush() != nil {
				return
			}
			continue
		}
		switch {
		case len(f) >= 1 && len(f[0]) == 2 && f[0][0] == 'm':
			// meta protocol (shared with the protocol checker)
			var payload []byte
			if f[0] == "ms" && len(f) >= 3 {
				n, _ := strconv.Atoi(f[2])
				if buf, err = pc.ReadPayload(n+2, buf); err != nil {
					break
				}
				payload = buf[:n]
				s.sets.Add(1)
			}
			switch f[0] {
			case "mg":
				s.gets.Add(1)
			case "md":
				s.dels.Add(1)
			}
			out.Reset()
			var hit bool
			hit, val = s.cache.Meta(f, payload, &out, val)
			if hit {
				s.hits.Add(1)
			}
			_, err = pc.W.Write(out.Bytes())
		case len(f) >= 2 && f[0] == "G":
			s.gets.Add(1)
			var ok bool
			val, ok = s.cache.Get(f[1], val)
			if ok {
				s.hits.Add(1)
				err = pc.WriteValue('V', val, len(val))
			} else {
				err = pc.WriteLine("N")
			}
		case len(f) == 3 && f[0] == "S":
			n, _ := strconv.Atoi(f[2])
			buf, err = pc.ReadPayload(n, buf)
			if err == nil {
				s.sets.Add(1)
				s.cache.Set(f[1], buf)
				err = pc.WriteLine("O")
			}
		case len(f) == 2 && f[0] == "D":
			s.cache.Del(f[1])
			err = pc.WriteLine("O")
		default:
			err = pc.WriteLine("E bad request")
		}
		s.inflight.Add(-1)
		if err == nil {
			err = pc.Flush()
		}
		if err != nil {
			return
		}
	}
}

func (s *server) stats() string {
	items, used, capB := s.cache.Size()
	m := map[string]any{
		"id": s.id, "ops": s.ops.Load(), "rejected": s.rejected.Load(), "dels": s.dels.Load(), "gets": s.gets.Load(), "hits": s.hits.Load(), "sets": s.sets.Load(),
		"inflight": s.inflight.Load(), "max_queue": s.maxQ.Swap(s.inflight.Load()),
		"items": items, "bytes": used, "capacity": capB, "tail_age": s.cache.TailAge(), "crashed": s.crashed.Load(),
	}
	b, _ := json.Marshal(proto.AddResource(m))
	return "J " + string(b)
}

func (s *server) resetStats() {
	s.ops.Store(0)
	s.rejected.Store(0)
	s.dels.Store(0)
	s.gets.Store(0)
	s.hits.Store(0)
	s.sets.Store(0)
	s.maxQ.Store(0)
}

func (s *server) handleAdmin(c net.Conn) {
	pc := proto.NewConn(c)
	defer pc.Close()
	for {
		line, err := pc.ReadLine()
		if err != nil {
			return
		}
		f := strings.Fields(line)
		resp := "O"
		switch {
		case len(f) == 0:
			resp = "E empty"
		case f[0] == "STATS":
			resp = s.stats()
		case f[0] == "FLUSH":
			s.cache.Reset(0)
			s.resetStats()
		case f[0] == "CAP" && len(f) == 2:
			n, _ := strconv.ParseInt(f[1], 10, 64)
			s.cache.Reset(n)
			s.resetStats()
		case f[0] == "RESETSTATS":
			s.resetStats()
		case f[0] == "SVC" && len(f) == 2:
			us, _ := strconv.Atoi(f[1])
			s.svcMu.Lock()
			s.svc = time.Duration(us) * time.Microsecond
			s.nextFree = time.Time{}
			s.svcMu.Unlock()
		case f[0] == "OPCOST": // OPCOST [op=multiplier ...]; no arguments resets
			costs := map[string]float64{}
			for _, kv := range f[1:] {
				k, v, _ := strings.Cut(kv, "=")
				x, err := strconv.ParseFloat(v, 64)
				if err != nil || x < 0 {
					resp = "E bad OPCOST " + kv
					break
				}
				costs[k] = x
			}
			if resp == "O" {
				s.svcMu.Lock()
				s.opCost = costs
				s.opCostOn.Store(len(costs) > 0)
				s.svcMu.Unlock()
			}
		case f[0] == "MAXQ" && len(f) == 2:
			us, _ := strconv.Atoi(f[1])
			s.svcMu.Lock()
			s.qBound = time.Duration(us) * time.Microsecond
			s.svcMu.Unlock()
		case f[0] == "CRASH":
			s.crashed.Store(true)
		case f[0] == "RECOVER":
			// A recovered process restarts with an empty cache.
			s.cache.Reset(0)
			s.resetStats()
			s.crashed.Store(false)
		case f[0] == "JOIN" || f[0] == "LEAVE":
			if err := s.sendMembership(fmt.Sprintf("%s %d", f[0], s.id)); err != nil {
				resp = "E " + err.Error()
			}
		default:
			resp = "E unknown command"
		}
		if pc.WriteLine(resp) != nil || pc.Flush() != nil {
			return
		}
	}
}

func (s *server) sendMembership(line string) error {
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

// heartbeat keeps a connection to the membership service, registers, and
// sends a heartbeat every interval unless the server is crashed.
func (s *server) heartbeat(interval time.Duration) {
	for {
		c, err := proto.Dial(s.membership, time.Second)
		if err != nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		s.memMu.Lock()
		s.memConn = c
		s.memMu.Unlock()
		if s.sendMembership(fmt.Sprintf("REG %d %s %s", s.id, s.dataAddr, s.adminAddr)) != nil {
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

func serve(addr string, h func(net.Conn)) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	for {
		c, err := ln.Accept()
		if err != nil {
			log.Print(err)
			continue
		}
		go h(c)
	}
}

func main() {
	id := flag.Int("id", 0, "server ID")
	listen := flag.String("listen", ":9300", "data listen address")
	admin := flag.String("admin", ":9301", "admin listen address")
	advertise := flag.String("advertise", "", "data address advertised to the membership service (host:port)")
	advAdmin := flag.String("advertise-admin", "", "admin address advertised (host:port)")
	membership := flag.String("membership", "127.0.0.1:9100", "membership service address")
	capacity := flag.Int64("capacity", 64<<20, "cache capacity in bytes")
	hb := flag.Duration("heartbeat", 100*time.Millisecond, "heartbeat interval")
	flag.Parse()

	s := &server{id: *id, membership: *membership, cache: lru.New(*capacity),
		dataAddr: *advertise, adminAddr: *advAdmin}
	if s.dataAddr == "" {
		s.dataAddr = "127.0.0.1" + *listen
	}
	if s.adminAddr == "" {
		s.adminAddr = "127.0.0.1" + *admin
	}
	go serve(*admin, s.handleAdmin)
	go s.heartbeat(*hb)
	log.Printf("cache %d serving %s (admin %s)", s.id, *listen, *admin)
	serve(*listen, s.handleData)
}
