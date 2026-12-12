# chash — consistent hashing for distributed caches

Code for the paper *Consistent Hashing for Look-Aside Caches: An Experimental
Comparison and Coherent Load-Aware Routing*. Everything
is written in Go with only the standard library; the analysis scripts use
Python (pandas, matplotlib, scipy).

## Layout

| Path | What it is |
|------|------------|
| `internal/hashing` | the one 64-bit hash every scheme uses (FNV-1a + fmix64), seeded `Mix`, SplitMix64 |
| `router/` | all key-to-server mappings behind one `Router` interface, plus property tests |
| `workload/` | Zipf generators (Gray et al. for α<1, exact alias sampler for α≥1), Twitter-trace parser and replay |
| `cmd/cacheserver` | fixed-capacity LRU GET/SET server with admin port (flush, resize, join, leave, crash, recover, optional per-request service time `SVC`) |
| `cmd/backend` | backing store with a fixed service time and limited concurrency (`CONC`); `MODE vt` gives an exact capacity |
| `cmd/membership` | view service: registration, heartbeats, failure detector, view push |
| `cmd/proxy` | routing proxy: look-aside fill from the backend, applies membership views to its router |
| `cmd/runner` | experiment driver + open-loop load generator (E2, E3, E5, E6); `-calibrate` measures the store's capacity |
| `cmd/sim` | offline experiments: `e1` balance, `remap` remapped keys, `e4` router cost |
| `cmd/tracetool` | analyses Twitter trace samples, writes the value-size distribution |
| `deploy/` | Dockerfile entrypoint with `tc netem`, compose generator |
| `scripts/` | `run_experiments.sh`, `run_local.sh`, `run_multihost.sh`, `analyze.py` |
| `data/` | Twitter trace samples (first ~6 MB of clusters 12, 34, 52) and derived value sizes |
| `results/` | raw CSVs and aggregated tables |

## Schemes (`router.New` specs)

| Spec | Scheme |
|------|--------|
| `modulo` | A1 modulo hashing |
| `ring-v100` | A2 ring with v virtual nodes (`ring-v10`, `ring-v500`, ...) |
| `hrw` | A3 rendezvous / highest random weight |
| `maglev` | A4 Maglev (table size: next prime ≥ max(65537, 100N), fixed at build) |
| `anchor-a64` | A5 AnchorHash with capacity a (default 2N) |
| `dx-a64` | A6 DxHash, native version with FIFO IQueue and 8a search limit |
| `memento`, `memento-binomial`, `memento-jumpback` | A7 MementoHash with Jump, BinomialHash or JumpBackHash inside |
| `jump`, `binomial`, `jumpback` | LIFO-only engines (E4 only) |
| `chbl-e0.25` | A8 consistent hashing with bounded loads (ring v=100, ε, window w=2000 requests) |
| `rjch-e0.25` | A9 random-jump consistent hashing (same parameters) |
| `lrh-c4` | Local Rendezvous Hashing, C candidates, fixed-candidate failure filtering |

Load-aware schemes (A8, A9) implement `Balancer.Route`; a server's load is its
count in a sliding window of the last `w` routed requests, and capacity is
`ceil((1+ε)·m/n)`.

## Running

```sh
go test ./...                         # property tests (balance, minimal disruption, monotonicity, ...)
scripts/run_experiments.sh offline    # E1, remap, E4  -> results/*.csv
scripts/run_experiments.sh live       # Docker + netem testbed, E3 then E2 -> results/live/*.csv
scripts/run_experiments.sh extra      # E5 tight store, E6 capacity-limited caches, E7 no netem -> results/live, results/live_nonetem
python3 scripts/analyze.py            # figures and LaTeX tables -> report/figs, report/tables
```

`scripts/run_multihost.sh` runs E2 (alpha 0.99) and the E3 crash on physical
machines without Docker (front-end node plus cache-server nodes that share a
home directory); copy its `results/` into `results/multihost/`.

`deploy/gen_compose.sh 33` regenerates `deploy/docker-compose.yml` (33 cache
servers: the largest tier of 32 plus a spare that joins); `NETEM_DELAY=` (empty)
disables netem. The live runner can
also be pointed at a local, non-Docker testbed started with
`scripts/run_local.sh`.

Default ports: proxy 9000/9001 (client/admin), membership 9100, backend 9200,
cache servers 9300/9301 (local mode: 9300+2i / 9301+2i).

## Run validity

The membership service removes a server after 1.5 s without heartbeats and
ignores its own pauses. The runner repeats a live run (up to 5 attempts) if
the load generator stalled for more than `-max-stall` (default 1 s), if the
membership log shows a failure that the experiment did not inject, if healthy
cache servers timed out on more than `-max-cache-err` (default 1%) of the
requests before the event, if more than 1,000 requests were queued at the store
before the event, or if the median per-second p50 before the event exceeded
50 ms. Every run's longest generator stall is logged to
`results/live/stalls.csv`.

## Research prototype: coherent load-aware routing (CoLA)

The paper work studies load-aware routing (CH-BL, D-Choices, PKG, hot-key
replication) in front of a **mutable** look-aside cache. When the application
invalidates through the same router (primary-only invalidation), these routers
serve stale data, because reads fill copies on servers that a write's
invalidation never reaches. CoLA spreads only a hot set that all proxies agree
on (controller plans) and keeps those copies coherent with version-guarded
in-place updates; every other key has one copy. The proxy and runner used for the
comparison are unchanged.

| Path | Purpose |
|---|---|
| `cmd/sproxy` | router speaking the memcached meta protocol: leases (vivify + CAS fill), version-guarded in-place updates, plan-based hot-key replicas (CoLA), CH-BL / D-Choices / PKG with three invalidation modes: primary-only (`naive=1`), local tracking (default), whole candidate set (`coh=<c>`) |
| `cmd/sproxy/check_test.go` | interleaving checker running the real proxy and cache code (`CHECK_FULL=1 go test -run ProtocolChecker ./cmd/sproxy`) |
| `router` | `CHBL.RouteBounded` / `Candidates`: CH-BL restricted to a shared candidate set |
| `cmd/controller` | merges proxy sketches and publishes the hot set, replica lists and weights |
| `cmd/bench` | experiment driver: multi-proxy open-loop load, stale-read checker (versioned values), events, CSVs; spec suffixes `+naive`, `+coh[c]` |
| `cmd/cacheserver` | meta commands (`mg`/`ms`/`md`), leases, bounded queue (`MAXQ`) |
| `cmd/backend` | versioned store; PostgreSQL mode (`-pg`) |
| `internal/sketch`, `internal/mc`, `internal/policy`, `internal/lru` | sketches, meta-protocol client, planners, LRU storage shared by the cache server and the checker |

Quick start:
- `bash scripts/smoke.sh`: builds everything and reproduces the main finding on one machine in about 3 minutes (CH-BL with primary-only invalidation is stale; CoLA is coherent with the fewest database reads).
- `bash scripts/make_paper.sh` (`SYNC=1` to fetch fresh cluster results): runs the analysis tests, regenerates every number (`../paper/eval/numbers.tex`), table and figure, and builds the paper and the supplementary tables.
- `bin/bench -plan ...`: prints the exact run schedule of an experiment (runs already recorded are marked) without touching the cluster.
- Every run appends its configuration, seed, outcome and binary SHA-256 to `<exp>_manifest.jsonl`.
- `../paper/REPRODUCE.md` (smoke, correctness checks, full campaign) and `../paper/CLAIMS.md` (each paper claim and its evidence).

Scripts:
- `scripts/paper_cluster.sh`, `scripts/paper_local.sh`: start the testbed (cluster or local).
- `scripts/paper_queue_coh.sh`, `paper_queue_cola.sh`, `paper_queue_shed.sh`: coherence experiments (exp `stale`), CoLA with shedding, and shedding baselines.
- `scripts/paper_queue_ttl.sh`, `merge_ttl_rerun.py`: rerun of every CoLA run with the replica-TTL fix and the merge that replaces the old rows (kept in `results/paper/pre_ttl_fix/`).
- `scripts/coh_analyze.py`, `coh_figs.py`, `coh_numbers.py` (tested by `test_coh_analyze.py`): tables, figures (one shared style, fixed colour per scheme) and LaTeX number macros.
- `scripts/paper_queue*.sh`, `scripts/paper_analyze.py`: earlier hot-key experiments (supporting results).

The paper is `../paper/vldb.tex` and the TLA+ specification `../paper/spec/LookAside.tla`.
