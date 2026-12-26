# Data dictionary

Every experiment run of `cmd/bench` appends one row to each of the files below in its output
directory (`-out`), named `<exp>_<kind>.csv`. The paper's results are in `chash/results/paper_final/`, merged by `scripts/merge_results.py` from
campaign v2 (`paper_v2`, `paper_mc`), the rerun with the protocol fixes (`paper_v3`), its 8-proxy rows
again (`paper_v3p8`) and the lease-waiting baselines (`paper_wait`). The update-or-delete runs are in
`paper_ud`. Experiments: `stale` and `main` (emulated tier), `mc` (real memcached), `dbver`
(store-assigned versions), `trace` (selected clusters on one memcached server, refills removed),
`udz` (update-all on the emulated tier), `smoke` (real memcached on one machine, `memcached_local`). Rates are per second over the 30 s measurement window.

## Key columns (all files)

| Column | Meaning |
|---|---|
| `exp` | Experiment label |
| `spec` | Scheme (see below) |
| `workload` | `zipf` or `trace:<cluster>` |
| `alpha` | Zipf exponent (0 for traces) |
| `rate` | Offered load, requests/s |
| `read` | Read fraction (0.9 = 10% writes) |
| `n` | Cache servers in use |
| `proxies` | Proxies the load generator uses |
| `event` | Membership event (`none` in the coherence experiments) |
| `rep` | Run index; runs with the same index share the workload seed (1000 + rep) and key layout |

## Schemes (`spec`)

| Spec | Paper name |
|---|---|
| `cola` | CoLA (hot set, in-place updates, shedding) |
| `pegasus+upd` | CoLA without shedding |
| `pegasus` | Hot set with deletes, no shedding |
| `memento` | CH (memento hashing, no load balancing) |
| `memento+shed` | CH with shedding |
| `memento+upd` | CH with in-place updates (CoLA's first part alone) |
| `memento+updall`, `memento+updall+shed` | CH whose writes update the home copy of every written key (with shedding) |
| `memento+upd+shed` | CH with in-place updates and shedding, no replication |
| `…+wait` | Same scheme, but a reader that finds another reader's fill lease waits 2 ms and retries, up to 10 times, before reading the store (every other scheme reads the store at once) |
| `chbl-e0.25+naive`, `dchoices+naive`, `pkg+naive` | CH-BL, D-Choices, PKG with primary-only invalidation |
| `chbl-e0.25`, `dchoices`, `pkg` | Per-proxy tracking (PKG always invalidates both candidates) |
| `chbl-e0.25+coh[c]`, `dchoices+coh[c]` | Whole-candidate-set invalidation, c candidates (3 if omitted) |
| `chbl-e0.25+shed` | CH-BL with tracking and shedding |

## `<exp>_summary.csv`

| Column | Meaning |
|---|---|
| `throughput` | Completed requests/s |
| `error_share` | Requests that returned an error, over requests sent |
| `hit` | Cache hits over reads, at the clients (a shed read is a miss) |
| `db_rate` | All backing-store requests/s (reads and writes) |
| `db_reads` | Backing-store reads/s (the paper's primary metric) |
| `p50_ms`, `p99_ms`, `p999_ms` | Latency quantiles of all completed requests, from intended send time |
| `timeout_share` | Cache operations that exceeded the proxy's deadline, per read |
| `bypass_share` | Reads shed to the store, per read |
| `failovers_per_s` | Reads retried on another server after a timeout |
| `invalidations_per_write` | Cache deletes per write |
| `lease_giveup_per_s` | Reads that gave up waiting for another reader's fill |
| `fills_rejected_per_s` | Fills the cache rejected (lease invalidated by a write) |
| `stale` | Reads that returned a version older than one acknowledged before the read began |
| `checked` | Reads checked for staleness (every read that returned a value) |
| `stale_per_million` | `stale / checked` × 10⁶ |
| `max_rho`, `mean_rho` | Busiest and mean cache server's operations/s over its capacity (1 / service time) |
| `replicated_keys`, `extra_replicas`, `shedding_servers` | Controller plan, averaged over the window |
| `max_lag_ms` | Largest lag of the open-loop generator behind its schedule |
| `unchecked` | Read values too short to carry a version (0 when values are at least 8 bytes) |
| `malformed` | Read values whose version could not be parsed |
| `write_errors` | Writes the proxy reported as failed (never counted as acknowledged) |

## `<exp>_extra.csv`

| Column | Meaning |
|---|---|
| `spread_share` | Reads served by a server other than the key's home (σ in the model) |
| `updates_per_write` | Version-guarded in-place updates per write |
| `key_bypass_share` | Reads shed because of the key's popularity threshold |
| `update_conflicts_per_s` | In-place updates retried after a compare-and-swap conflict |
| `coalesced_per_s` | Database reads merged within one proxy |
| `pk_N`, `pk_D`, `pk_U`, `pk_R` | Per-key policy mix of an earlier design (unused) |

## `<exp>_overhead.csv`

Resource use over the measurement window, summed over the processes of each component.

| Column | Meaning |
|---|---|
| `proxy_cpu`, `cache_cpu`, `ctl_cpu`, `db_cpu` | CPU, in cores |
| `*_net_mbps` | Network traffic in and out, MB/s |
| `*_rss_mb` | Resident memory at the end of the run, MB |
| `cache_data_mb` | Bytes stored in the cache servers at the end of the run, MB |
| `cache_ops_per_request` | Cache operations (all servers) per completed request |

## `<exp>_seconds.csv`

One row per second of the run (`t` from 0), with `sent`, `done`, `errors`, `hit`, latency
quantiles, `db_rate`, `db_writes`, `cache_errors`, `bypass`, `failover`, `max_load`,
`mean_load`, `stale`, and the controller's plan size.

## `<exp>_manifest.jsonl`

One JSON object per run: the key columns, `seed`, `outcome` (`ok`, or `collapse` when the backlog
shows the system under test fell behind), `backlog`, `dropped`, `max_lag_ms`, `started`, `ended`,
the proxy and controller options, and `env` (command line, host, Go version, and the SHA-256 of
every binary).

## Offline survey (`results/paper_survey/survey.csv`)

One row per cluster and replay interpretation, written by `cmd/tracetool -survey`.

| Column | Meaning |
|---|---|
| `cluster` | Twitter cluster |
| `window` | Refill window in seconds (-1: every `set` and `add` is a write) |
| `rows` | Trace rows read |
| `requests` | Requests replayed (rows minus refills) |
| `refills` | Refills removed |
| `keys` | Distinct keys replayed |
| `mean_value_bytes` | Mean value size over the replayed requests |
| `reads`, `writes` | Measured reads and writes (after warm-up) |
| `db_delete`, `db_updall`, `db_updhot`, `db_updread` | Database reads under delete, update-all, update-hot and (exploratory) update-if-read-since-stored |

`sha256.txt` holds the checksum of the trace rows read per cluster.
`results/paper_trace/prediction.csv` has the same columns for the requests of the cluster runs.
`results/paper_cap/validation.jsonl` records the CPU-quota cap test on memcached
(`scripts/cap_validate.sh`).

## Simulations of the write actions (`results/paper_survey/`)

`explore.csv` (first 5M rows, the design part), `holdout.csv` (rows 50M to 55M, the held-out part), `norefill.csv` (every `set` and
`add` counted as a write) and `robust.csv` (held-out part again) have one row per cluster and cache size.

| Column | Meaning |
|---|---|
| `cache_frac` | Cache size as a share of the bytes of all keys in the window |
| `start` | `empty`, or `oracle` for a cache preloaded with the most popular keys of the whole window (used only to show the error it causes) |
| `variant` | `robust.csv` only: `sizes` (value sizes known from the past), `ttl` (the same with TTLs) |
| `reads`, `writes` | Measured reads and writes, after warm-up |
| `db_delete`, `db_update`, `db_allocate`, `db_adaptive` | Database reads under delete, update, install and the online policy |
| `w_delete`, `w_update`, `w_allocate` | Writes on which the online policy used each action |

`causes.csv` (design part) adds `miss_write_cached`, `miss_write_absent` and `miss_other`, the misses under delete by what came before
them (a write that removed a copy, a write that found none, anything else), and `ad_r8`, `ad_r32`, `ad_r128`, `ad_e10k`, `ad_e200k`,
the database reads of the online policy with other sampling rates and decision intervals.

`policies.csv` (Twitter, held-out part) and `meta.csv` (Meta's `kvcache/202401`; `cluster` is `<application>.<0|1>`, 0 for the design part and 1 for the held-out part) come from `tracetool -policies`. They
have the columns above, `keys` (distinct keys) and `obj_{upd,ins}_{01,05,1}`, the database reads when each object chooses between delete and update (`upd`) or install (`ins`) with an update costing
0.1, 0.5 or 1 times a miss. `meta_parts.csv` lists the requests of each part, and `meta_split.txt` the counts of the interpretation (`leaseRows`: SET_LEASE rows; `leaseByRule`: those the rule for SET would also call refills).

`meta_variants.csv` repeats `meta.csv` at a 25% cache for other readings of the trace, named in `variant`: `shuffled` (the requests of each second in random order), `nosets` (only DELETE is a write), `allsets` (every SET without a lease is a write).

`meta_timing.csv` uses the same schema for two matching rules at 25% capacity. `same` matches a miss anywhere in the same second;
`prior` matches a miss in the preceding second or earlier in file order in this second. In `meta_split.txt`, `leasePrevOnly`
and `leaseLaterOnly` are the numbers of lease rows matched by the main rule but missed by `same` and `prior`, respectively.
`setPrevOnly` and `setLaterOnly` are the corresponding counts for ordinary stores. These are row counts, before expanding
`op_count`. Every replay removes `SET_LEASE`; the timing rules change only the interpretation of ordinary stores.

`meta_anchored.csv` repeats the variants with `-meta-anchored`: measurement starts where the main rule's warm-up ends and the cache has the main rule's
byte budget, so `reads` is equal across variants. `main` must reproduce `meta.csv`.

`switch.csv` has one row per block of 100,000 requests of two clusters sent through one cache: the clusters, `block` (negative before the change), the database reads of each fixed action and of the online policy, and
the online policy's action at the end of the block (0 delete, 1 update, 2 install). `margin_design.csv` (design part) has the database reads of the online policy with margins of 0, 2, 5 and 10%.

## Write actions on memcached (`results/paper_wr/`, `paper_wr_onecore/`)

Files and columns are those of the other runs, with experiment `write`. Schemes: `memento+wait` (delete), `memento+updall+wait` (update),
`memento+alloc+wait` (install), `memento+adapt+wait` (online policy). `db_reads` is the rate of database reads per second and `db_rate`
the rate of all database requests, reads and writes. The `cache_cpu`, `cache_net_mbps` and `cache_rss_mb` columns of `write_overhead.csv` are 0 because
memcached's host was not sampled, and the `ctl_*` columns are empty. `prediction.csv` simulates the same nominal window (arrival seeds vary), with the columns of `explore.csv`;
`prediction_wrong_window.csv` is the superseded first version (`paper/REGISTRATIONS.md`).

## Forward comparison (`results/paper_forward/`)

`early.csv` uses the `explore.csv` schema. A fraction of zero selects the explicit 256 MiB floor, not a zero-byte cache.
`choices.csv` records `cluster,choice` before the first measurement, with ties resolved in delete, update, install order.
`later_sha256.txt` contains the hashes of raw Twitter rows 55,000,001 through 60,000,000 per cluster. The
`forward_*` files use the bench schema above. `rep` is a matched arrival schedule here; within a cluster and round
all three `seed` fields must match. The scheduled arrival seed is `1000 + 10 * cluster_number + rep`.
Relative savings are computed per round, then averaged. A gap in points is the highest mean saving minus the selected mean saving.

## Live transitions (`results/paper_sw/`)

`switch_*` uses the bench schema above; `trace:c48to12` and `trace:c12to48` denote the two concatenations.
In `switch_seconds.csv`, `db_rate - db_writes` is the backend read rate for that second. Compare seconds
0 through 24 and 60 through 89 by averaging within each run, then over runs of the same action and order.
Use `switch_summary.csv` for the complete 90-second window. These live transitions are distinct from
the 18 simulated sequences in `paper_survey/switch.csv`.
