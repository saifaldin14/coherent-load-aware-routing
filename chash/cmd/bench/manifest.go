package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// manifestLog appends one JSON line per run attempt to <exp>_manifest.jsonl:
// the run's configuration, outcome, arrival seed and timing, plus the
// environment of the invocation (host, command line, binary hashes), so that
// every row of the result CSVs can be traced to the code and settings that
// produced it.
type manifestLog struct {
	mu  sync.Mutex
	f   *os.File
	env map[string]any
}

func openManifest(path string, e *env) *manifestLog {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		log.Printf("manifest: %v", err)
		return nil
	}
	host, _ := os.Hostname()
	exe, _ := os.Executable()
	bins := map[string]string{}
	for _, name := range []string{"bench", "sproxy", "controller", "cacheserver", "backend", "membership"} {
		if h := fileSHA256(filepath.Join(filepath.Dir(exe), name)); h != "" {
			bins[name] = h
		}
	}
	return &manifestLog{f: f, env: map[string]any{
		"host": host, "args": os.Args, "go": runtime.Version(), "binaries_sha256": bins,
		"warm_s": e.warm, "dur_s": e.dur, "cache_svc": e.cacheSvc.String(), "cache_timeout": e.cacheTimeout.String(),
		"workers": e.workers, "max_stall": e.maxStall.String(), "min_size": e.minSize, "opcost": e.opCost, "db_versions": e.dbVersions,
	}}
}

func (m *manifestLog) record(c config, sp spec, res *loadResult, started time.Time, outcome string) {
	if m == nil {
		return
	}
	rec := map[string]any{
		"key": c.key(), "exp": c.exp, "spec": c.spec, "workload": c.workload, "alpha": c.alpha, "rate": c.rate,
		"read": c.read, "n": c.n, "proxies": c.proxies, "event": c.event, "rep": c.rep,
		"scheme": sp.scheme, "controller_mode": sp.ctlMode, "proxy_opts": sp.opts,
		"outcome": outcome, "started": started.UTC().Format(time.RFC3339), "ended": time.Now().UTC().Format(time.RFC3339),
		"env": m.env,
	}
	if res != nil {
		rec["seed"] = res.seed
		rec["max_lag_ms"] = res.maxLag.Seconds() * 1000
		rec["backlog"] = res.backlog
		rec["dropped"] = res.dropped.Load()
	}
	b, _ := json.Marshal(rec)
	m.mu.Lock()
	defer m.mu.Unlock()
	_, _ = m.f.Write(append(b, '\n'))
}

func fileSHA256(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}
