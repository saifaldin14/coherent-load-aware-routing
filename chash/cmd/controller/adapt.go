package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"chash/internal/proto"
	"chash/internal/shadow"
)

const adaptPeriod = 250 * time.Millisecond

type sample struct {
	at, h uint64
	bytes int64
	write bool
}

// pullSamples fetches and clears a proxy's sampled requests and request count.
func pullSamples(addr string) ([]sample, int, error) {
	c, err := proto.Dial(addr, time.Second)
	if err != nil {
		return nil, 0, err
	}
	defer c.Close()
	_ = c.C.SetDeadline(time.Now().Add(2 * time.Second))
	if err := c.WriteLine("SAMPLES"); err != nil {
		return nil, 0, err
	}
	if err := c.Flush(); err != nil {
		return nil, 0, err
	}
	line, err := c.ReadLine()
	if err != nil {
		return nil, 0, err
	}
	var size, n int
	if _, err := fmt.Sscanf(line, "B %d %d", &size, &n); err != nil {
		return nil, 0, fmt.Errorf("SAMPLES: unexpected %q", line)
	}
	buf, err := c.ReadPayload(size, nil)
	if err != nil {
		return nil, 0, err
	}
	return decodeSamples(buf), n, nil
}

func decodeSamples(buf []byte) []sample {
	var out []sample
	for ; len(buf) >= 24; buf = buf[24:] {
		x := binary.LittleEndian.Uint64(buf[16:])
		out = append(out, sample{at: binary.LittleEndian.Uint64(buf), h: binary.LittleEndian.Uint64(buf[8:]), bytes: int64(x >> 1), write: x&1 == 1})
	}
	return out
}

// actionOpt is the proxy option that selects a write action. Proxies may switch
// at different times: any mix of the actions is safe.
func actionOpt(a shadow.Action) string {
	b := map[bool]string{true: "1", false: "0"}
	return "OPT updall=" + b[a == shadow.Update] + " alloc=" + b[a == shadow.Install]
}

func sendLine(addr, line string) error {
	c, err := proto.Dial(addr, time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.C.SetDeadline(time.Now().Add(2 * time.Second))
	if err := c.WriteLine(line); err != nil {
		return err
	}
	if err := c.Flush(); err != nil {
		return err
	}
	resp, err := c.ReadLine()
	if err == nil && !strings.HasPrefix(resp, "O") {
		err = fmt.Errorf("%s: %s", line, resp)
	}
	return err
}

// adapt starts choosing the write action for a cache of capacity bytes, or stops
// (capacity <= 0).
func (c *ctl) adapt(capacity int64) {
	c.adaptMu.Lock()
	defer c.adaptMu.Unlock()
	if c.adaptStop != nil {
		close(c.adaptStop)
		c.adaptStop = nil
	}
	if capacity <= 0 {
		return
	}
	c.adaptLog, c.adaptUse = nil, [shadow.NumActions]time.Duration{}
	c.adaptStop = make(chan struct{})
	c.mu.Lock()
	proxies := append([]string(nil), c.proxies...)
	c.mu.Unlock()
	go c.adaptLoop(c.adaptStop, proxies, shadow.NewChooser(capacity, shadow.Rate))
}

func (c *ctl) adaptLoop(stop chan struct{}, proxies []string, ch *shadow.Chooser) {
	start, last := time.Now(), time.Now()
	cur := ch.Action()
	told := map[string]shadow.Action{} // proxies start by deleting
	tick := time.NewTicker(adaptPeriod)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
		}
		var all []sample
		total := 0
		for _, p := range proxies {
			s, n, err := pullSamples(p)
			if err != nil {
				log.Printf("samples from %s: %v", p, err)
				continue
			}
			all = append(all, s...)
			total += n
		}
		sort.Slice(all, func(i, j int) bool { return all[i].at < all[j].at })
		for _, s := range all {
			ch.Access(s.h, s.bytes, s.write)
		}
		ch.Advance(total)
		c.adaptMu.Lock()
		if c.adaptStop != stop {
			c.adaptMu.Unlock()
			return
		}
		c.adaptUse[cur] += time.Since(last)
		last = time.Now()
		if a := ch.Action(); a != cur {
			cur = a
			c.adaptLog = append(c.adaptLog, strconv.Itoa(int(time.Since(start).Seconds()))+"s:"+[]string{"delete", "update", "install"}[a])
		}
		// Also retries proxies that missed an earlier change.
		for _, p := range proxies {
			if told[p] == cur {
				continue
			}
			if err := sendLine(p, actionOpt(cur)); err != nil {
				log.Printf("action to %s: %v", p, err)
				continue
			}
			told[p] = cur
		}
		c.adaptMu.Unlock()
	}
}

func (c *ctl) adaptStats() string {
	c.adaptMu.Lock()
	defer c.adaptMu.Unlock()
	u := c.adaptUse
	return fmt.Sprintf("O delete=%.0fs update=%.0fs install=%.0fs changes=%s", u[0].Seconds(), u[1].Seconds(), u[2].Seconds(), strings.Join(c.adaptLog, ","))
}
