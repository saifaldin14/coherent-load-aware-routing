# Reproducing the paper

Sections A to E cover the paper (`vldb.tex`), and sections 1 to 5 the supplement (`appendix.tex`). `CLAIMS.md` maps the paper's
results to their data and scripts. Each cluster run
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

On cluster 12 installing makes about 77% fewer database reads than deleting while updating saves almost nothing. The differences on
cluster 34 are small. These samples illustrate the actions; they do not test temporal transfer.

## B. Rebuild every number, table, figure and PDF from the archived results (2 minutes)

Requirements: Python 3.12 with `chash/requirements.txt`, and LaTeX.

    cd chash && bash scripts/make_paper.sh

For the write-action study alone, run `python3 scripts/merge_results.py` followed by
`python3 scripts/write_numbers.py ../paper` from `chash/`. The first command creates
`results/paper_final/` from the archived campaigns; the full build also runs it.
It prints each prediction and its outcome. A failed prediction is a result. Invalid or missing paired input is an error.
Run `python3 scripts/tla_table.py ../paper` to rebuild checker counts.
The archived inputs include a partial last round for forward replay and for live transitions.
Only complete matched rounds contribute to the policy comparisons: forward `rep` 0 and 1,
transition `rep` 0 and networked `rep` 0 through 4. The manifest and raw files retain all attempts.

## C. Simulations (sections 3 to 5 and 8 of the paper)

The traces are streamed from the cacheMon mirror. Compare the output hashes with the archived checksums.
Each script takes the
`tracetool` binary, `data/value_sizes_cluster34.txt`, an output directory and the number of parallel jobs. Reaching the held-out part
means streaming past the first 50 million rows of 54 traces, so the network decides how long it takes.

| Command | Produces in `results/paper_survey/` | Used for |
|---|---|---|
| `scripts/holdout_traces.sh` | `holdout.csv`, `holdout_sha256.txt` | later simulated read counts and decision gaps |
| `scripts/causes_traces.sh` | `causes.csv` | post-write miss groups, sampling and interval sensitivity |
| `scripts/holdout_robust.sh` | `robust.csv` | sizes and TTLs, section 5.5 |
| `tracetool -survey <cluster> -windows 1 -explore 0.1,0.25,0.5` on the first 5M rows of each trace | `explore.csv` | the offline choice, section 5.1; preloading, section 3.2 |
| the same with `-windows -1 -explore 0.25` | `norefill.csv` | refills counted as writes, section 3.2 |
| `scripts/margin_traces.sh` | `margin_design.csv` | the rejected margin, section 5.5 |
| `scripts/policies_traces.sh` | `policies.csv`, `switch.csv` | choosing for each object, section 5.3; a workload that changes, section 5.4 |
| `scripts/meta_traces.sh` | `meta.csv`, `meta_variants.csv`, `meta_timing.csv`, `parts.csv` and `split.log` (archived as `meta_parts.csv` and `meta_split.txt`) | Meta action comparisons, timing checks and reconstruction stress tests |

Meta's trace (7.5 GB compressed) comes from the same mirror and is split once into one file per application and half, which takes about 10 minutes and 6 GB of disk; its 80 simulations take about as long again. `policies_traces.sh`
took 25 minutes with four parallel jobs on a 16-core host. Use a fresh output directory for each simulation.
For Meta the `Fit` column chooses from the first half under the indicated variant. `Frozen` reuses
the first-half choices from `meta.csv` for the applications eligible under the variant.
The exploratory prefix check uses the header and first 1,000,000 data rows of the first January 2024
Meta CSV from `https://cachelib-workload-sharing.s3.amazonaws.com/pub/kvcache/202401/kvcache_traces_1.csv`.
The SHA-256 of that prefix including the header is `95ee879a11bde7bf227f22625cba970bb964b9d4e656584e8b7d5adb0f59b9f5`.
To reproduce `meta_prefix.txt`, pipe `head -n 1000001 kvcache_traces_1.csv` to
`/tmp/tracetool -meta-split "$(mktemp -d)" -meta-mid 604254471` and compare the counts on stderr, ignoring timestamps.
The prefix diagnostic is separate from the policy comparisons.

The timing results reported in the manuscript use `meta_prefix.txt`. The additional five-day timing
replay is an exploratory extension and is not required to reproduce these results.
Rebuild the split files with the current `tracetool`
before running them. Both use the same trace row boundaries as the main rule, including the cap per
application and half. Compare `meta_sha256.txt` to the archived copy and check that the main and
three original variant CSVs reproduce exactly. The recall audit uses all five days, while the
policy comparisons use only the specified windows. For each pair of replays, `compare_replays`
aligns common eligible workloads by identifier, calculates each action's gap under each replay's
own delete baseline and takes the minimum across actions of the larger gap. A conflict means the
minimum is strictly greater than the tolerance. This check does not use an outcome to break a tie.

The cost of the shadow caches (`results/paper_cost/shadow_bench.txt`):

    go test -run NONE -bench Access -count 5 -cpu 1 ./internal/shadow

The interleaving checker (section 6.3). The first command takes a minute, the second about 15:

    go test ./...
    CHECK_FULL=1 go test -timeout 60m -count=1 -run '^TestProtocolChecker$' -v ./cmd/sproxy

## D. Runs on memcached (section 7)

The networked experiment needs three Linux hosts: a front end (load generator, database, controller), a proxy host and a cache host with
memcached 1.6.46. Use dedicated hosts; adapt `paper_cluster.sh` to the host addresses and paths in `ARTIFACT.md`.
On the front end, set `TRACES` and `OUT` to new absolute directories, create them, and provide the queue's
`~/chash-mh/paper_cluster.sh`, the executables and sizes under `BIN`. The loopback forward test in E
does not require these hosts.

    bash scripts/write_runs_prep.sh /tmp/tracetool data/value_sizes_cluster34.txt results/paper_survey/sha256.txt \
         "$TRACES" "$OUT/prediction.csv" cluster48 cluster54 cluster19 cluster45 cluster52 cluster43 cluster25 cluster32 cluster7 cluster12
    bash scripts/paper_queue_wr.sh cluster48 cluster54 cluster19 cluster45 cluster52 cluster25 cluster32 cluster7 cluster12

The queue always starts with cluster 43. One round of ten clusters and four schemes takes about 75 minutes, and the queue runs five.
Finished runs are skipped, so it can be restarted. `MC_CPUS=1` in `paper_queue_wr.sh` gives the one-core round
(`results/paper_wr_onecore/`), and `scripts/spike_diag.sh` repeats the comparison of one core and two on a single host.
`paper_queue_sw.sh` uses the same front end, with a separate `OUT` directory. It takes the first 1.8M
rows of clusters 48 and 12 in each order. Run it only after the networked queue finishes. For each
order choose the lowest average fixed read rate over the first 25 s, compare against the online
rate over the whole measurement, then repeat the comparison against the best fixed rate in the
last 30 s. See `chash/DATA_DICTIONARY.md` for units and column names.

## E. Choosing before a disjoint replay

Use an isolated 16-core Linux host with `memcached` 1.6.46 on PATH, Go 1.24.2, Bash, GNU coreutils,
`taskset`, `curl`, `awk` and `zstd`. The script starts its own processes on loopback ports
28000 through 28400. It needs a soft file descriptor limit of 16,384 and several GB of scratch
space. It streams up to 60M rows per cluster. The scratch directory must not already exist.

    cd chash
    root=$(mktemp -d)
    go build -o "$root/bin/" ./cmd/...
    bash scripts/forward_replay.sh "$root/bin" data/value_sizes_cluster34.txt \
         results/paper_survey/sha256.txt "$root/trial"
    diff results/paper_forward/choices.csv "$root/trial/results/choices.csv"
    diff results/paper_forward/later_sha256.txt "$root/trial/results/later_sha256.txt"

The script stops the compressed stream after row 60,000,000. It requires both five-million-row
slices and checks the prefix hash. It writes the early counts and frozen choices before starting
any memcached measurement. Each action gets a fresh server, with a cyclic rotation of the order.
`-arrival-seed` fixes the generator schedule; omitting the flag retains wall-clock seeding.
The same requests are offered within a round, but concurrency can change completion order.
Copy the contents of `trial/results/` to `results/paper_forward/` **in a separate working copy**
to score a rerun without overwriting the archived study. Times and observed rates will vary.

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
    CHECK_FULL=1 go test -timeout 60m -count=1 -run '^TestProtocolChecker$' -v ./cmd/sproxy > ../paper/spec/go_checker_full.txt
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
