// Command membership is the view service. Cache servers register and
// heartbeat; a server joins or leaves the view gracefully on request, and is
// removed by the failure detector if its heartbeats stop for -timeout.
// Proxies subscribe and receive every new view:
//
//	VIEW <version> <id>=<data addr> ...
//
// The experiment runner bootstraps a view with "RESET id,id,...".
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"chash/internal/proto"
)

type member struct {
	data, admin string
	lastHB      time.Time
}

type service struct {
	mu       sync.Mutex
	timeout  time.Duration
	version  int
	members  map[int]*member // registered servers
	admitted map[int]bool    // servers in the view
	subs     map[*proto.Conn]bool
	events   []string
}

func (s *service) viewLocked() string {
	ids := make([]int, 0, len(s.admitted))
	for id := range s.admitted {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	var b strings.Builder
	fmt.Fprintf(&b, "VIEW %d", s.version)
	for _, id := range ids {
		fmt.Fprintf(&b, " %d=%s", id, s.members[id].data)
	}
	return b.String()
}

// publishLocked bumps the version and pushes the view to all subscribers.
func (s *service) publishLocked(reason string) {
	s.version++
	v := s.viewLocked()
	s.events = append(s.events, fmt.Sprintf("%d %d %s", time.Now().UnixMilli(), s.version, reason))
	for c := range s.subs {
		_ = c.C.SetWriteDeadline(time.Now().Add(time.Second))
		if c.WriteLine(v) != nil || c.Flush() != nil {
			delete(s.subs, c)
			c.Close()
		}
	}
}

func (s *service) handle(c net.Conn) {
	pc := proto.NewConn(c)
	defer pc.Close()
	for {
		line, err := pc.ReadLine()
		if err != nil {
			s.mu.Lock()
			delete(s.subs, pc)
			s.mu.Unlock()
			return
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		reply := ""
		s.mu.Lock()
		switch f[0] {
		case "REG": // REG id data admin
			if len(f) == 4 {
				id, _ := strconv.Atoi(f[1])
				s.members[id] = &member{data: f[2], admin: f[3], lastHB: time.Now()}
			}
		case "HB":
			id, _ := strconv.Atoi(f[1])
			if m, ok := s.members[id]; ok {
				m.lastHB = time.Now()
			}
		case "JOIN":
			id, _ := strconv.Atoi(f[1])
			if m, ok := s.members[id]; ok && !s.admitted[id] {
				m.lastHB = time.Now()
				s.admitted[id] = true
				s.publishLocked(fmt.Sprintf("join %d", id))
			}
		case "LEAVE":
			id, _ := strconv.Atoi(f[1])
			if s.admitted[id] {
				delete(s.admitted, id)
				s.publishLocked(fmt.Sprintf("leave %d", id))
			}
		case "SUB":
			// Written under the lock so it cannot interleave with a publish.
			s.subs[pc] = true
			_ = pc.WriteLine(s.viewLocked())
			_ = pc.Flush()
		case "RESET": // RESET id,id,...
			s.admitted = map[int]bool{}
			missing := []string{}
			if len(f) == 2 {
				for _, x := range strings.Split(f[1], ",") {
					id, _ := strconv.Atoi(x)
					if m, ok := s.members[id]; ok {
						m.lastHB = time.Now()
						s.admitted[id] = true
					} else {
						missing = append(missing, x)
					}
				}
			}
			s.publishLocked("reset")
			if len(missing) > 0 {
				reply = "E unregistered " + strings.Join(missing, ",")
			} else {
				reply = fmt.Sprintf("O %d", s.version)
			}
		case "MEMBERS": // registered servers: id=data=admin
			ids := make([]int, 0, len(s.members))
			for id := range s.members {
				ids = append(ids, id)
			}
			sort.Ints(ids)
			parts := []string{"O"}
			for _, id := range ids {
				parts = append(parts, fmt.Sprintf("%d=%s=%s", id, s.members[id].data, s.members[id].admin))
			}
			reply = strings.Join(parts, " ")
		case "VIEW":
			reply = s.viewLocked()
		case "EVENTS":
			reply = "O " + strings.Join(s.events, ";")
			s.events = nil
		default:
			reply = "E unknown command"
		}
		s.mu.Unlock()
		if reply != "" {
			if pc.WriteLine(reply) != nil || pc.Flush() != nil {
				return
			}
		}
	}
}

// detect removes admitted servers whose heartbeats stopped. If the detector
// itself was paused (its 20 ms tick arrived much later than due), every
// heartbeat is treated as fresh: the silence may be our own pause, not theirs.
func (s *service) detect() {
	last := time.Now()
	for range time.Tick(20 * time.Millisecond) {
		s.mu.Lock()
		now := time.Now()
		if now.Sub(last) > 200*time.Millisecond {
			for _, m := range s.members {
				m.lastHB = now
			}
			s.events = append(s.events, fmt.Sprintf("%d %d pause %dms", now.UnixMilli(), s.version, now.Sub(last).Milliseconds()))
		}
		last = now
		var failed []int
		for id := range s.admitted {
			if now.Sub(s.members[id].lastHB) > s.timeout {
				failed = append(failed, id)
			}
		}
		if len(failed) > 0 {
			sort.Ints(failed)
			for _, id := range failed {
				delete(s.admitted, id)
			}
			s.publishLocked(fmt.Sprintf("fail %v", failed))
		}
		s.mu.Unlock()
	}
}

func main() {
	listen := flag.String("listen", ":9100", "listen address")
	timeout := flag.Duration("timeout", 1500*time.Millisecond, "heartbeat timeout")
	flag.Parse()
	s := &service{timeout: *timeout, members: map[int]*member{}, admitted: map[int]bool{}, subs: map[*proto.Conn]bool{}}
	go s.detect()
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("membership on %s (timeout %v)", *listen, *timeout)
	for {
		c, err := ln.Accept()
		if err != nil {
			continue
		}
		go s.handle(c)
	}
}
