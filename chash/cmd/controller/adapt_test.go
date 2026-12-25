package main

import (
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"chash/internal/proto"
	"chash/internal/shadow"
)

// TestAdaptSwitchesProxies feeds two fake proxies a workload in which keys are
// written and then read once, and expects both to be told to install.
func TestAdaptSwitchesProxies(t *testing.T) {
	var mu sync.Mutex
	opts := map[int]string{}
	next := uint64(0)
	start := func(id int) string {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close() })
		go func() {
			for {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				c := proto.NewConn(conn)
				line, _ := c.ReadLine()
				mu.Lock()
				if line == "SAMPLES" {
					var b []byte
					for i := 0; i < 1000; i++ {
						for w := uint64(1); w < 2; w-- { // the write, then the read
							b = binary.LittleEndian.AppendUint64(b, uint64(time.Now().UnixMicro()))
							b = binary.LittleEndian.AppendUint64(b, next)
							b = binary.LittleEndian.AppendUint64(b, 100<<1|w)
						}
						next++
					}
					fmt.Fprintf(c.W, "B %d %d\n", len(b), 60_000)
					c.W.Write(b)
				} else {
					opts[id] = line
					c.W.WriteString("O\n")
				}
				mu.Unlock()
				_ = c.Flush()
				c.Close()
			}
		}()
		return ln.Addr().String()
	}
	c := &ctl{proxies: []string{start(0), start(1)}}
	c.adapt(int64(shadow.Rate) * 1 << 20)
	defer c.adapt(0)
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		mu.Lock()
		ok := strings.Contains(opts[0], "alloc=1") && strings.Contains(opts[1], "alloc=1")
		mu.Unlock()
		if ok {
			return
		}
	}
	t.Fatalf("proxies were told %v; controller: %s", opts, c.adaptStats())
}
