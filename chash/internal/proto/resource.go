package proto

import (
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
)

// Bytes received and sent by this process over connections made with NewConn
// (data and admin traffic).
var netIn, netOut atomic.Int64

type countingConn struct{ net.Conn }

func (c countingConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	netIn.Add(int64(n))
	return n, err
}

func (c countingConn) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	netOut.Add(int64(n))
	return n, err
}

// Resource returns this process's CPU time (user + system, seconds), resident
// memory (bytes) and network bytes, for the per-run overhead accounting.
func Resource() map[string]any {
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	cpu := float64(ru.Utime.Sec+ru.Stime.Sec) + float64(ru.Utime.Usec+ru.Stime.Usec)/1e6
	mem := rss()
	if mem == 0 && runtime.GOOS == "darwin" {
		mem = int64(ru.Maxrss) // peak RSS in bytes on macOS (no /proc)
	}
	return map[string]any{"cpu_s": cpu, "rss_bytes": mem, "net_in": netIn.Load(), "net_out": netOut.Load()}
}

// rss reads the current resident set size on Linux; elsewhere it returns 0.
func rss() int64 {
	b, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return 0
	}
	f := strings.Fields(string(b))
	if len(f) < 2 {
		return 0
	}
	pages, _ := strconv.ParseInt(f[1], 10, 64)
	return pages * int64(os.Getpagesize())
}

// AddResource merges Resource() into a stats map.
func AddResource(m map[string]any) map[string]any {
	for k, v := range Resource() {
		m[k] = v
	}
	return m
}
