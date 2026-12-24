// Command mccal measures what each cache operation costs a memcached server,
// to calibrate the emulated cache server's per-operation service times.
//
// Run memcached with one worker thread (memcached -t 1) so the server is the
// bottleneck, then:
//
//	mccal -addr 127.0.0.1:11211 -conns 32 -ops 200000
//
// For each operation it drives the server to saturation from -conns
// connections and reports the throughput and the implied service time
// (1/throughput), plus the latency of a single unloaded connection.
//
// With -rate it instead sends get hits at a fixed total rate for -dur and
// reports latency measured from each request's intended send time, so server
// stalls count against every request they delay.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"chash/internal/mc"
	"chash/internal/proto"
)

type result struct {
	Op         string  `json:"op"`
	Throughput float64 `json:"ops_per_s"`
	ServiceUS  float64 `json:"service_us"`
	SingleUS   float64 `json:"single_conn_latency_us"`
}

type opFn func(c *proto.Conn, i int) error

func main() {
	addr := flag.String("addr", "127.0.0.1:11211", "memcached address")
	conns := flag.Int("conns", 32, "concurrent connections at saturation")
	ops := flag.Int("ops", 200000, "operations per measurement")
	size := flag.Int("value-size", 109, "value size (bytes); 109 is the median of the cluster-34 sample")
	keys := flag.Int("keys", 100000, "number of distinct keys")
	rate := flag.Float64("rate", 0, "send get hits at this many per second instead of calibrating")
	dur := flag.Duration("dur", 10*time.Second, "-rate: how long")
	flag.Parse()
	if *rate > 0 {
		fixedRate(*addr, *conns, *rate, *dur, *size, *keys)
		return
	}

	val := make([]byte, *size)
	key := func(prefix string, i int) string { return prefix + strconv.Itoa(i%*keys) }
	present := func(c *proto.Conn, i int) error { _, err := mc.Set(c, key("p", i), val, 0, 0); return err }
	opsList := []struct {
		name  string
		setup opFn // run once per key before each measurement
		fn    opFn
	}{
		{"get_hit", present, func(c *proto.Conn, i int) error { _, _, err := mc.Get(c, key("p", i), 0, nil); return err }},
		{"get_miss_lease", nil, func(c *proto.Conn, i int) error {
			_, _, err := mc.Get(c, "m"+strconv.Itoa(i), 1, nil)
			return err
		}},
		{"set", nil, func(c *proto.Conn, i int) error { _, err := mc.Set(c, key("s", i), val, 0, 0); return err }},
		{"cas_update", present, func(c *proto.Conn, i int) error {
			_, r, err := mc.Get(c, key("p", i), 0, nil)
			if err != nil {
				return err
			}
			_, err = mc.Set(c, key("p", i), val, r.CAS, 60)
			return err
		}},
		{"delete_present", present, func(c *proto.Conn, i int) error { return mc.Delete(c, key("p", i)) }},
		{"delete_absent", nil, func(c *proto.Conn, i int) error { return mc.Delete(c, key("a", i)) }},
	}
	dial := func() *proto.Conn {
		c, err := proto.Dial(*addr, 5*time.Second)
		if err != nil {
			log.Fatal(err)
		}
		return c
	}
	var out []result
	for _, o := range opsList {
		setup := func() {
			if o.setup == nil {
				return
			}
			c := dial()
			defer c.Close()
			for i := 0; i < *keys; i++ {
				if err := o.setup(c, i); err != nil {
					log.Fatal(err)
				}
			}
		}
		// Unloaded latency from one connection.
		setup()
		c := dial()
		n1 := min(*ops/10, 20000)
		t0 := time.Now()
		for i := 0; i < n1; i++ {
			if err := o.fn(c, i); err != nil {
				log.Fatalf("%s: %v", o.name, err)
			}
		}
		single := time.Since(t0).Seconds() / float64(n1) * 1e6
		c.Close()
		// Saturation throughput from many connections.
		setup()
		var next atomic.Int64
		next.Store(int64(n1)) // fresh indices: misses stay misses
		var wg sync.WaitGroup
		t0 = time.Now()
		for w := 0; w < *conns; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c := dial()
				defer c.Close()
				for {
					i := int(next.Add(1)) - 1
					if i >= n1+*ops {
						return
					}
					if err := o.fn(c, i); err != nil {
						log.Fatalf("%s: %v", o.name, err)
					}
				}
			}()
		}
		wg.Wait()
		tput := float64(*ops) / time.Since(t0).Seconds()
		r := result{Op: o.name, Throughput: tput, ServiceUS: 1e6 / tput, SingleUS: single}
		out = append(out, r)
		fmt.Fprintf(os.Stderr, "%-16s %9.0f ops/s  service %6.2f us  single-conn %6.1f us\n", r.Op, r.Throughput, r.ServiceUS, r.SingleUS)
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(b))
}

func fixedRate(addr string, conns int, rate float64, dur time.Duration, size, keys int) {
	dial := func() *proto.Conn {
		c, err := proto.Dial(addr, 5*time.Second)
		if err != nil {
			log.Fatal(err)
		}
		return c
	}
	key := func(i int) string { return "p" + strconv.Itoa(i%keys) }
	c := dial()
	val := make([]byte, size)
	for i := 0; i < keys; i++ {
		if _, err := mc.Set(c, key(i), val, 0, 0); err != nil {
			log.Fatal(err)
		}
	}
	c.Close()
	total := int(rate * dur.Seconds())
	lat := make([]time.Duration, total)
	var next atomic.Int64
	var wg sync.WaitGroup
	start := time.Now()
	for w := 0; w < conns; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := dial()
			defer c.Close()
			for {
				i := int(next.Add(1)) - 1
				if i >= total {
					return
				}
				due := start.Add(time.Duration(float64(i) / rate * float64(time.Second)))
				time.Sleep(time.Until(due))
				_ = c.C.SetDeadline(time.Now().Add(5 * time.Second))
				if _, _, err := mc.Get(c, key(i), 0, nil); err != nil {
					log.Fatal(err)
				}
				lat[i] = time.Since(due)
			}
		}()
	}
	wg.Wait()
	sent := float64(total) / time.Since(start).Seconds()
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	ms := func(q float64) float64 { return float64(lat[int(q*float64(total-1))].Microseconds()) / 1000 }
	b, _ := json.Marshal(map[string]float64{"rate": rate, "achieved": sent, "p50_ms": ms(0.5), "p99_ms": ms(0.99), "p999_ms": ms(0.999)})
	fmt.Println(string(b))
}
