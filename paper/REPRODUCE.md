# Reproducing the paper

Sections A to D cover the paper (`vldb.tex`), and sections 1 to 5 the supplement (`appendix.tex`). Every experimental number in the
text is a macro generated from archived results, and `CLAIMS.md` maps each claim to its data and script. Each cluster run
appends one line to `<exp>_manifest.jsonl` with its configuration, arrival seed, outcome, timing, host, command line, and the
SHA-256 of every binary involved.

## A. Quick check (one machine, under a minute)

Requirements: Go 1.24. The repository contains samples of three Twitter clusters, so nothing is downloaded.

    cd chash
    go build -o /tmp/tracetool ./cmd/tracetool
    bash scripts/quick_check.sh /tmp/tracetool

Expected output (database reads under delete, update, install and the online policy are columns 6 to 9):

    cluster,cache_frac,start,reads,writes,db_delete,db_update,db_allocate,db_adaptive,w_delete,w_update,w_allocate
    cluster12,0.25,empty,10320,39680,7602,7600,1751,3262,0,0,39680
    cluster34,0.25,empty,49638,362,31320,31314,31313,31320,362,0,0
    cluster52,0.25,empty,46721,3279,18643,17133,17089,17123,0,0,3279

On cluster 12 installing makes 77% fewer database reads than deleting while updating saves nothing, and on the read-heavy cluster 34
the action makes no difference. These samples are much shorter than the traces in the paper, so the values differ from it.

## B. Rebuild every number, table, figure and PDF from the archived results (2 minutes)

Requirements: Python 3.12 with `chash/requirements.txt`, and LaTeX.

    cd chash && bash scripts/make_paper.sh

`scripts/write_numbers.py` computes all numbers of the paper and prints which registered hypotheses held.

## C. Simulations (sections 3 to 5 and 8 of the paper)

The traces are streamed from the cacheMon mirror and checked against the archived checksums. Each script takes the
`tracetool` binary, `data/value_sizes_cluster34.txt`, an output directory and the number of parallel jobs. Reaching the held-out part
means streaming past the first 50 million rows of 54 traces, so the network decides how long it takes.

| Command | Produces in `results/paper_survey/` | Used for |
|---|---|---|
| `scripts/holdout_traces.sh` | `holdout.csv`, `holdout_sha256.txt` | Tables 3, 5 and 11, Figure 2 |
| `scripts/causes_traces.sh` | `causes.csv` | Figure 3, Tables 5, 8 and 11 |
| `scripts/holdout_robust.sh` | `robust.csv` | sizes and TTLs, section 5.5 |
| `tracetool -survey <cluster> -windows 1 -explore 0.1,0.25,0.5` on the first 5M rows of each trace | `explore.csv` | the offline choice, section 5.1; preloading, section 3.2 |
| the same with `-windows -1 -explore 0.25` | `norefill.csv` | refills counted as writes, section 3.2 |
| `scripts/margin_traces.sh` | `margin_design.csv` | the rejected margin, section 5.5 |
| `scripts/policies_traces.sh` | `policies.csv`, `switch.csv` | choosing for each object, section 5.3; a workload that changes, section 5.4 |
| `scripts/meta_traces.sh` | `meta.csv`, `meta_variants.csv`, `meta_parts.csv`, `meta_split.txt` | Meta: Tables 3, 4, 6 and 11, Figure 2 |

Meta's trace (7.5 GB compressed) comes from the same mirror and is split once into one file per application and half, which takes about 10 minutes and 6 GB of disk; its 80 simulations take about as long again. `policies_traces.sh`
took 25 minutes with four parallel jobs on a 16-core host

The cost of the shadow caches (`results/paper_cost/shadow_bench.txt`):

    go test -run NONE -bench Access -count 5 -cpu 1 ./internal/shadow

The interleaving checker (section 6.3). The first command takes a minute, the second about 15:

    go test ./...
    CHECK_FULL=1 go test -run ProtocolChecker -v ./cmd/sproxy

## D. Runs on memcached (section 7)

Three hosts are needed: a front end (load generator, database, controller), a proxy host and a cache host with
memcached 1.6.46. Their addresses are the environment variables listed in `ARTIFACT.md`.

    bash scripts/write_runs_prep.sh <tracetool> data/value_sizes_cluster34.txt results/paper_survey/sha256.txt \
         <trace dir> results/paper_wr/prediction.csv cluster43 cluster48 ...   # traces and predictions
    bash scripts/paper_queue_wr.sh cluster48 cluster54 cluster19 cluster45 cluster52 cluster25 cluster32 cluster7 cluster12

The queue always starts with cluster 43. One round of ten clusters and four schemes takes about 75 minutes, and the queue runs five.
Finished runs are skipped, so it can be restarted. `MC_CPUS=1` in `paper_queue_wr.sh` gives the one-core round
(`results/paper_wr_onecore/`), and `scripts/spike_diag.sh` repeats the comparison of one core and two on a single host.
`SYNC=1 bash scripts/make_paper.sh` copies new results and rebuilds.

# The supplement

A few numbers of the mapping comparison (the RJ-CH reproduction percentages and the count of repeated runs) and the
configuration parameters (service time, grace periods, TTLs) are typed; `CLAIMS.md` gives their source.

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

CH-BL with primary-only invalidation serves stale reads, local tracking still does with two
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
    CHECK_FULL=1 go test -run ProtocolChecker -v ./cmd/sproxy > ../paper/spec/go_checker_full.txt
    cd ../paper/spec
    java -cp tools/tla2tools.jar tlc2.TLC -deadlock -config ok_lb_coherent.cfg LookAside.tla
    BFS=1 bash run_dyn.sh               # plan changes and failures (LookAsideDynamic.tla), all dyn_*.cfg

Every `ok_*.cfg` and `dyn_ok_*.cfg` must pass; every `bug_*.cfg` and `dyn_bug_*.cfg` is expected to
report a FreshRead violation, except `dyn_bug_acceptOld`, which the delivery bound makes harmless
(supplement). The largest configuration (`dyn_ok_fail_delete`) needs about 1 billion states, several hours
and about 100 GB of disk for TLC's queue. `scripts/tla_table.py` turns the `.out` files into the paper's TLC table.

## 3. Full evaluation (cluster)

Testbed: 4 hosts (front end with the load generator, backing store, controller;
33 cache-server processes on one host, of which the experiments use 16; up to 8
proxies on two hosts). `paper_cluster.sh`
starts and stops all services; host addresses are at the top of each queue
script.

    bash scripts/paper_queue_v2.sh      # campaign v2 (registered in advance): every scheme and configuration,
                                        # 5 runs each, then the headline configurations to 10
    bash scripts/paper_queue_mc.sh      # real memcached (then paper_queue_upd.sh: CH with in-place updates)
    bash scripts/paper_queue_v3.sh      # rerun after the protocol fixes, and CH + updates + shedding
    bash scripts/paper_queue_wait.sh    # plain baselines whose readers wait for held fill leases

The earlier queues (`paper_queue_coh.sh`, `_cola`, `_shed`, `_ttl`) produced the archived v1 results
in `results/paper/`, which the paper no longer uses.

Before a campaign, print and review its exact schedule (no cluster contact):

    bin/bench -plan -exp stale -specs cola,memento -reads 0.9,0.8 -reps 2 -nproxies 4 ...

Runs already in `<exp>_summary.csv` are skipped, so a queue can be stopped and
restarted. Each run warms up for 60 s and measures for 30 s; runs whose load
generator stalls for more than 1 s are retried (up to 3 attempts) unless the
backlog shows the system itself collapsed, in which case the run is recorded
and marked in the manifest.

## 3a. Update or delete

    cd chash
    go build -o /tmp/tracetool ./cmd/tracetool
    bash scripts/survey_traces.sh /tmp/tracetool data/value_sizes_cluster34.txt /tmp/survey   # all 54 clusters
    python3 scripts/select_clusters.py results/paper_survey/survey.csv                          # clusters to replay
    bash scripts/trace_runs_prep.sh <tracetool> <value sizes> results/paper_survey/sha256.txt <dir> <csv> cluster...
    bash scripts/paper_queue_ud.sh cluster...                                                  # on the cluster

The traces are streamed from the cacheMon mirror of the Twitter traces and not stored by the survey.
On macOS, define `sha256sum() { shasum -a 256 "$@"; }; export -f sha256sum` first.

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
    bash scripts/make_paper.sh          # from the archived results
    SYNC=1 bash scripts/make_paper.sh   # copy fresh results from the cluster first

This runs the analysis regression tests, then writes
`paper/eval/numbers.tex` (every number quoted in the text, as LaTeX macros),
`paper/eval/tex/*.tex` (tables), `paper/eval/figs/fig_*.pdf` (figures), and
builds `vldb.pdf` (the paper) and `appendix.pdf` (the per-configuration result tables).

## 5. Where each claim comes from

See `CLAIMS.md`.
