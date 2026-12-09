# Reproducing the paper

Everything quoted in the paper (`vldb.tex`) is generated from archived results; no number
is typed by hand. Each experiment run appends one line to
`<exp>_manifest.jsonl` with its configuration, arrival seed, outcome, timing,
host, command line, and the SHA-256 of every binary involved.

## 1. Smoke test (one machine, about 3 minutes)

Requirements: Go 1.24, Python 3 with pandas, numpy, scipy, matplotlib.

    cd chash
    bash scripts/smoke.sh

It builds every component, starts a local testbed (9 cache servers, 2
proxies), and runs 10-second experiments. Expected output:

    scheme                  stale/1e6    hit db reads/s
    chbl-e0.25+naive          ~100000   ~0.76       ~630
    chbl-e0.25                 ~2000    ~0.73       ~710
    memento                        0    ~0.78       ~570
    cola                           0    ~0.83       ~440

CH-BL as deployed serves stale reads, local tracking still does with two
proxies, and CoLA is coherent with the fewest database reads.

### 1b. Against real memcached (>= 1.6)

```bash
brew install memcached        # or your package manager
MEMCACHED=1 KEYS=1000000 bash scripts/smoke.sh       # add REPS=3 RATES=3000,10000 for the paper's runs
memcached -p 11311 -U 0 -l 127.0.0.1 -d && MC_ADDR=127.0.0.1:11311 go test -run RealMemcached -v ./internal/mc
```

`cmd/mcshim` registers each memcached with the membership service and maps the
admin commands to `flush_all`, `stats` and `cache_memlimit` (memcached needs at
least 8 MB per server, hence 10^6 keys). The emulated service time is ignored.

## 2. Correctness checks

    cd chash
    go test ./...                                     # unit tests and the interleaving checker
    CHECK_FULL=1 go test -run ProtocolChecker ./cmd/sproxy   # exhaustive + 200k random (~7 min)
    cd ../paper/spec
    java -cp tla2tools.jar tlc2.TLC -deadlock -config ok_lb_coherent.cfg LookAside.tla

Every `ok_*.cfg` must pass; every `bug_*.cfg` must report a FreshRead violation.

## 3. Full evaluation (cluster)

Testbed: 4 hosts (front end with the load generator, backing store, controller;
33 cache-server processes on one host, of which the experiments use 16; up to 8
proxies on two hosts). `paper_cluster.sh`
starts and stops all services; host addresses are at the top of each queue
script.

    bash scripts/paper_queue_coh.sh     # staleness: routers x invalidation modes x proxies, write ratio, traces, skew, load, c
    bash scripts/paper_queue_cola.sh    # CoLA (with overload shedding) in the same configurations
    bash scripts/paper_queue_shed.sh    # shedding baselines (CH and CH-BL with the same shedding)
    bash scripts/paper_queue_ttl.sh     # rerun of all CoLA runs (cola, pegasus+upd) with the replica-TTL fix
    python3 scripts/merge_ttl_rerun.py <res_ttl dir> results/paper   # replaces those rows; old rows go to results/paper/pre_ttl_fix/

Before a campaign, print and review its exact schedule (no cluster contact):

    bin/bench -plan -exp stale -specs cola,memento -reads 0.9,0.8 -reps 2 -nproxies 4 ...

Runs already in `<exp>_summary.csv` are skipped, so a queue can be stopped and
restarted. Each run warms up for 60 s and measures for 30 s; runs whose load
generator stalls for more than 1 s are retried (up to 3 attempts) unless the
backlog shows the system itself collapsed, in which case the run is recorded
and marked in the manifest.

## 3b. Part I: comparison of key-to-server mappings (testbed A)

All Part I raw data is in `chash/results/` (`e1_balance.csv`, `e3_remap.csv`,
`e4_cost.csv`, `live/`, `live_nonetem/`, `multihost/`). To rerun it:

```bash
cd chash
scripts/run_experiments.sh offline   # E1 balance, remapping, E4 router cost (idle machine)
scripts/run_experiments.sh live      # churn (E3), then steady state (E2), Docker + netem
scripts/run_experiments.sh extra     # tight store (E5), finite-capacity caches (E6), no-netem check
# multi-host check: see the header of scripts/run_multihost.sh
python3 scripts/analyze.py           # aggregates (results/agg_*.csv) and tables (report/tables/)
```

Re-running resumes: completed live runs are skipped. `go test ./router` runs the
property tests (balance, minimal disruption, monotonicity, restoration) and the
reproduction of the RJ-CH full-bin experiment.

## 4. Rebuild numbers, tables, figures and PDFs

    cd chash
    bash scripts/make_paper.sh          # from results/paper/
    SYNC=1 bash scripts/make_paper.sh   # copy fresh results from the cluster first

This runs the analysis regression tests, then writes
`paper/eval/numbers.tex` (every number quoted in the text, as LaTeX macros),
`paper/eval/tex/*.tex` (tables), `paper/eval/figs/fig_*.pdf` (figures), and
builds `vldb.pdf` (the paper) and `appendix.pdf` (the per-configuration result tables).

## 5. Where each claim comes from

See `CLAIMS.md`.
