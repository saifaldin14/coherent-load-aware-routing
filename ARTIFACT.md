# Artifact guide

This repository contains everything behind the paper: the testbed code, the raw results of every
run the paper uses, the scripts that turn them into the paper's numbers, tables and figures, and
the TLA+ models with their TLC outputs. `paper/REPRODUCE.md` gives the commands;
`paper/CLAIMS.md` maps each claim to its evidence.

For the reported comparison, `write_numbers.py` takes the largest prefix of complete
rounds shared by every workload and action. The three archives contain 200 networked,
79 forward and 13 transition runs. The analyses use 200, 60 and 8 runs respectively;
the remaining records are kept for audit. Script schedules below describe the planned
experiments. Running a longer schedule is an extension of this analysis.

## Environment

| Tool | Version used |
|---|---|
| Go | 1.24.2 (`chash/go.mod`) |
| Python | 3.12.4 with `chash/requirements.txt` (pandas 2.2.2, numpy 1.26.4, scipy 1.13.1, matplotlib 3.8.4, tabulate 0.9.0) |
| LaTeX | TeX Live 2026 with `latexmk`; PVLDB template files are in `paper/` |
| TLC | `paper/spec/tools/tla2tools.jar` (TLA+ tools v1.8.0 as first released, rev 308bdb6, SHA-256 f2f243b0…; MIT licence), OpenJDK 21; the earlier fixed-set outputs were made with rev ee917f6 and give the same results |
| memcached | 1.6.46, one worker thread per server (`-t 1`) |
| Cluster | 4 hosts, Ubuntu 24.04: front end (32 cores; load generator, store, controller), cache host (32 cores; 16 servers used), two proxy hosts (16 cores each) |

Host addresses and paths are environment variables with the cluster's values as defaults:
`PROXY_HOST1`, `PROXY_HOST2`, `CACHE_HOST`, `TRACES`, `BIN`, `OUT` in the queue scripts, and
`CACHE`, `PROXY_HOSTS`, `MC_BIN` in `scripts/paper_cluster.sh`.

## What regenerates what

| Command | Time | Produces |
|---|---|---|
| `bash scripts/quick_check.sh <tracetool>` | under 1 min, one machine | a trace interpretation and action comparison example |
| `bash scripts/smoke.sh` | 3 min, one machine | the staleness finding on a local testbed |
| `bash scripts/make_paper.sh` | 2 min | `paper/eval/numbers*.tex`, tables, figures, `vldb.pdf`, `appendix.pdf` from `results/paper_v2` and `paper/spec/*.out` |
| `go test ./...` | 1 min | unit tests and the short interleaving check |
| `CHECK_FULL=1 go test -run ProtocolChecker -v ./cmd/sproxy` | 15 min | `paper/spec/go_checker_full.txt` |
| `java ... tlc2.TLC -config <cfg> LookAside.tla`; `BFS=1 bash paper/spec/run_dyn.sh` | minutes to hours per configuration | `paper/spec/*.out` |
| `scripts/holdout_traces.sh`, `causes_traces.sh`, `holdout_robust.sh`, `policies_traces.sh`, `meta_traces.sh` | limited by the download; about 25 min each for the last two | `results/paper_survey/` (simulations of both companies) |
| `bash scripts/paper_queue_wr.sh` | about 6 h on the cluster | `results/paper_wr/` (delete, update, install and the online policy on memcached) |
| `bash scripts/forward_replay.sh` with the arguments in `paper/REPRODUCE.md` | 90 runs plus setup and trace transfer | `results/paper_forward/` (matched schedules, no window overlap) |
| `bash scripts/paper_queue_sw.sh` on the front end | 40 runs plus setup | `results/paper_sw/` (two live transitions) |
| `bash scripts/prepare_traces.sh` | 5 min | the two Twitter trace inputs, checked by SHA-256 |
| `bash scripts/paper_queue_v2.sh` | about 24 h on the cluster | `results/paper_v2` (campaign v2) |
| `bash scripts/paper_queue_mc.sh` | about 6 h on the cluster | real-memcached and database-assigned-version runs |

`make_paper.sh` writes "??" for any number whose data is missing and removes figures and tables
whose data is incomplete, so a partial result set never shows an older value.

## Which numbers are generated

`chash/scripts/write_numbers.py` generates the policy results. `coh_numbers.py`, `comp_numbers.py` and
`tla_table.py` generate the coherence, mapping and verification results, including the installation
checker counts from `paper/spec/go_checker_full.txt`. Typed numbers include configuration parameters
(service time, timeouts, grace periods, TTLs, run lengths, host counts) and a few values of the mapping comparison listed in `paper/CLAIMS.md`
(P1, P12, P14).

## Results

| Directory | Contents |
|---|---|
| `chash/results/paper_v2/`, `paper_v3/`, `paper_v3p8/`, `paper_mc/`, `paper_wait/` | the coherence campaigns (hypotheses in `paper/REGISTRATIONS.md`; every read checked), merged into `paper_final/` |
| `chash/results/paper_survey/` | the paper's simulations of 54 clusters (`holdout.csv`, `explore.csv`, `causes.csv`, `robust.csv`, `norefill.csv`, `policies.csv`, `switch.csv`, `margin_design.csv`) and of 40 applications at Meta (`meta.csv`) |
| `chash/results/paper_wr/` | networked memcached runs and same-window predictions |
| `chash/results/paper_forward/` | fixed-byte early decisions, later input hashes, matched loopback memcached runs and manifests |
| `chash/results/paper_sw/` | live workload transitions, both orders, full-window and per-second measurements |
| `chash/results/paper_wr_onecore/`, `paper_wr_defaults/`, `paper_wr_conns/`, `paper_wr_diag/` | the first round with memcached on one core, runs with memcached's defaults, and diagnosis of the pauses |
| `chash/results/paper_cost/` | cost of the shadow caches |
| `chash/results/paper_ud/`, `paper_trace/` | update-all on the emulated tier (supplement); earlier trace runs, not used |
| `chash/results/paper_cap/` | the CPU-quota cap on memcached that failed validation |
| `chash/results/memcached_local/` | staleness on real memcached, one machine |
| `chash/results/calibration/` | per-operation server time of memcached (`cmd/mccal`) |
| `chash/results/` (top level, `live*/`, `multihost/`) | Part I: comparison of key-to-server mappings |
| `chash/results/paper/`, `chash/results/archive/` | earlier campaigns, kept for comparison and not used by the paper |

Column definitions are in `chash/DATA_DICTIONARY.md`. Each run's configuration, seed, outcome and
binary hashes are in the `*_manifest.jsonl` files.

## Traces

The paper uses two public sources: the Twitter cache clusters (Yang et al., OSDI 2020; CC BY 4.0) and Meta's
`kvcache/202401` trace, published with CacheLib under its licence. Checksums of the rows or files read are in `results/paper_survey/*sha256.txt`.
The cluster runs use the first 5 million requests of Twitter clusters. `scripts/prepare_traces.sh` downloads clusters 34 and 7 from CMU PDL and checks their
SHA-256. The survey and the trace runs stream all clusters from the cacheMon mirror
(`scripts/survey_traces.sh`, `scripts/trace_runs_prep.sh`), whose first 5 million rows of clusters 7,
29 and 34 are byte-identical to the CMU copies. The small samples in `chash/data/twitter/` are used by Part I and the tests.
