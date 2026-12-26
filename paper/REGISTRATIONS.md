# Experiment registrations

Each entry was written before the runs it covers. The entries dated up to 15 December 2026 were
kept in a working file outside the repository while the campaigns ran and were copied here on
24 December, so git does not timestamp them. Later entries are committed before their runs.

## Campaign v2 (written 10 December 2026, before any run)

**Why.** An external review found that the load generator checked only values of at least 8 bytes (60–77% of reads; 24–25 of CoLA's 64 hot keys unchecked), that most configurations had 2 runs, and that overhead was not measured. The code now checks every read (values padded to 8 bytes), reports a write as failed when its cache maintenance fails, orders plans, and records CPU, memory and network per run (commit e75bf4c and the restart fix).

**What changes against the archived runs.**
- Minimum value size 8 bytes.
- Failed writes are counted.
- Plans with older versions are rejected.
- The controller reset sends `cold=1` (caches are emptied by `CAP` before every run).
- New `<exp>_overhead.csv`.

Everything else is unchanged: hosts, 16 cache servers at 0.5 ms per operation, the 60 s warm-up and 30 s window, the workloads, and the scheme parameters.

**Configurations** (`scripts/paper_queue_v2.sh`, results in `/tmp/chash-paper/res_v2`). Phase 1 runs 5 repeats of everything; phase 2 adds repeats 6–10 to the headline configurations.

Headline configurations (10 repeats):
- **Core:** α = 0.99, 10% writes, 20k req/s, 4 proxies. Schemes: cola, pegasus+upd, pegasus, CH-BL (primary-only, tracking, whole set, +shed), D-Choices (primary-only, tracking, whole set), PKG (primary-only, tracking), memento, memento+shed.
- **Write ratios 20/5/1%:** cola, pegasus+upd, memento, memento+shed, CH-BL (primary-only, tracking, whole set, +shed), D-Choices primary-only.
- **α = 1.2 and 24k req/s:** cola, pegasus+upd, memento, memento+shed, CH-BL (primary-only, tracking, +shed), D-Choices primary-only.

Other configurations (5 repeats):
- **1 and 8 proxies:** the core schemes without the shedding baselines.
- **Traces c34 (20k) and c7 (12k):** the write-ratio schemes without whole-set.
- **Candidate-set size 2 and 4.**
- **Load sweep 16k/20k/24k** (`main`, 6% writes): cola, pegasus+upd, pegasus, memento, memento+shed, dchoices, CH-BL (tracking, +shed).

**Hypotheses.**
- **H1:** CoLA, plain CH, CH + shedding, whole-set invalidation and PKG with tracking serve 0 stale reads among all checked reads. Primary-only invalidation is stale in every configuration. CH-BL with tracking is stale with 4 and 8 proxies.
- **H2:** In the core configuration CoLA makes fewer database reads than every coherent baseline. The 95% paired interval of the difference to the best coherent baseline excludes 0; expected size 20–35%.
- **H3:** At 5–20% writes CoLA reads least among coherent schemes. At 1% writes CoLA and CoLA without shedding tie (interval includes 0).
- **H4:** At α = 1.2 and 24k req/s CoLA's timeout share is below CH's and below CoLA without shedding.
- **H5:** On both traces CoLA's database reads are within 5% of plain CH's.
- **H6:** Every read is checked (unchecked = 0, malformed = 0) and no write fails (write_errors = 0) when no server fails.

**Analysis.**
- Runs are paired by repeat (same workload seed and key salt); 95% t intervals on per-repeat differences.
- Baselines are classed as coherent by design (CH, CH + shed, whole set, PKG, CoLA), measured-only (CH-BL and D-Choices with tracking), or stale (primary-only).
- The paper reports both a fixed baseline (CH + shedding) and the best coherent-by-design baseline per configuration.

**Exclusions.**
- A run whose generator stalls is retried (bench, up to 3 attempts); a run that collapses (backlog over 1 s of load) is kept and flagged.
- Retries and collapses per scheme come from the manifests and are reported.
- No run is dropped for its result.
- The archived v1 data stays in `results/archive`.

**Timing assumption (from the TLA+ check).** New replicas are readable only after the controller's grace (4 s). Proxies trust a plan for 2 s, and plans must arrive in strictly less than 4 s − 2 s; cluster delivery takes milliseconds.

## Real-memcached costs and database-assigned versions (written 12 December 2026, before any run)

**Why.** Campaign v2 measures costs on emulated cache servers only (0.5 ms per operation). Reviewers will ask whether CoLA's database-read advantage survives on real memcached, and whether it depends on the load generator numbering writes.

**Setup.** Same hosts, proxies, load generator, store and binaries as campaign v2 (bin11 = bin10 with an `mcshim` that accepts `OPCOST`; `sproxy`, `controller`, `bench`, `backend` byte-identical). The cache host runs 33 memcached 1.6.46 instances (`-t 1`, each pinned to one core, `-m 64`) behind `mcshim`. The `-cache-svc` passed to the controller and the shedding baselines is the get-hit service time `mccal` measures on the cache host just before the runs. At 20k requests/s no memcached instance comes near saturation, so this campaign tests the regime without server overload.

**Configurations** (`scripts/paper_queue_mc.sh`, 5 runs each, results in `/tmp/chash-paper/res_mc`):
- **mc:** α = 0.99, 20k req/s, 4 proxies, writes 1/5/10/20%; α = 1.2 at 10% writes. Schemes: cola, pegasus+upd, memento, memento+shed, chbl-e0.25+coh, chbl-e0.25+naive, chbl-e0.25.
- **dbver** (emulated servers): core configuration with `-db-versions assign`. Schemes: cola, memento+shed, chbl-e0.25+coh.

**Hypotheses.**
- **M1:** On real memcached, CoLA, CH, CH + shedding and whole-set invalidation serve 0 stale reads; CH-BL primary-only and with tracking are stale.
- **M2:** CoLA makes fewer database reads than every coherent-by-design baseline at 5–20% writes (paired 95% interval excludes 0). Because no server overloads, the gain comes from in-place updates and is expected to be smaller than on the emulated tier; no size is predicted.
- **D1:** With database-assigned versions, CoLA serves 0 stale reads and its database reads are within the 95% interval of the client-versioned core runs.

**Reporting.** All results are reported, including a loss. No run is dropped; runs below 95% of offered load are flagged.

## CH with in-place updates (written 12 December 2026, 21:10, before any run)

**Why.** In the real-memcached runs no server came near capacity, so CoLA's controller replicated no key and shed nothing; CoLA's 10–90% fewer database reads came entirely from updating its update set in place instead of deleting (CH's readers gave up on leases 1,000–4,500 times/s after deletes of hot keys). The obvious question is whether plain consistent hashing with the same in-place updates, and no replication, gets the same gain. Spec `memento+upd` (controller mode `updonly`) is exactly that: CoLA's update set, single copies, no replication, no shedding.

**Configurations** (5 runs, repeat indices 0–4 so runs pair with the existing rows): emulated tier: core, writes 1/5/20%, α = 1.2, 24k req/s (into `res_v2`, exp `stale`); real memcached: the five `mc` configurations (into `res_mc`, exp `mc`). Same binaries (bin11).

**Hypotheses.**
- **U1:** `memento+upd` serves 0 stale reads (coherent by design: single copy, version-guarded updates).
- **U2:** On real memcached (no overload), `memento+upd` makes as many database reads as CoLA (paired interval includes 0).
- **U3:** On the emulated tier, where servers overload, CoLA makes fewer database reads than `memento+upd` at 10–20% writes and at α = 1.2; this is the part of CoLA's gain that replication and shedding add.

**Reporting.** CH with in-place updates is added to the coherent-by-design class, so it can become the best coherent baseline, and the paper reports CoLA's gain against it whatever it is.

## Campaign v3, rerun with the protocol fixes (written 14 December 2026, before any run)

**Why.** An independent review found three protocol gaps that the experiments never exercised: (1) a proxy process that starts trusts an empty plan; (2) a fill can land up to one lease lifetime after its read was routed, which the retirement and quiet windows did not cover (with real memcached's whole-second clock the margin vanished); (3) a restarted cache server reissues CAS tokens. Fixes: no trusted plan at process start; retirement and quiet windows of T_r + G + L with L = 3 s; CAS tokens seeded from the clock. Also the review asked for the combined baseline CH with in-place updates and shedding (`memento+upd+shed`, controller mode `updshed`) and for 10 matched runs of the in-place-update baseline.

**Binaries.** bin12 = current source. Only `sproxy`, `controller`, `cacheserver` and `bench` change. For schemes without controller plans (CH, CH-BL, D-Choices, PKG, CH with shedding) the changes are inert: fills and placeholders behave identically, the startup path is not used (the harness reconfigures before every run), and no cache server restarts. Their campaign v2 rows are kept.

**Rerun** (`scripts/paper_queue_v3.sh`, results in `/tmp/chash-paper/res_v3`, same configurations, seeds-by-repeat and run lengths as v2): every scheme whose behaviour the fixes can change or that is new — `cola`, `pegasus+upd`, `pegasus`, `memento+upd`, `memento+upd+shed` — wherever the paper uses it:
- headline configurations (core, writes 1/5/20%, α = 1.2, 24k req/s): 10 runs each of cola, pegasus+upd, memento+upd, memento+upd+shed; pegasus in the core configuration;
- 1 and 8 proxies: cola, pegasus+upd, pegasus, 5 runs;
- traces c34 and c7: cola, pegasus+upd, memento+upd, 5 runs;
- load sweep 16k/20k/24k (`main`): cola, pegasus+upd, pegasus, memento+upd, memento+upd+shed, 5 runs;
- real memcached (the five `mc` configurations): cola, pegasus+upd, memento+upd, memento+upd+shed, 5 runs.

**Hypotheses.**
- **V1:** 0 stale reads for every rerun scheme, 0 unchecked reads.
- **V2:** CoLA's database reads in each headline configuration lie within the 95% interval of its v2 runs (the fixes change only rare paths).
- **V3:** CH with in-place updates and shedding makes fewer database reads than CH with in-place updates on the overloaded tier at 10–20% writes; CoLA's gain over it is smaller than over CH with in-place updates. No size predicted.

**Analysis.** The paper uses v3 rows for the rerun schemes and v2 rows for all others (`scripts/merge_results.py` builds `results/paper_final`); v2 rows of the rerun schemes are kept in the archive and compared with v3 (V2). Comparisons are paired by repeat over the runs both schemes have; the paper states n.

## Lease waiting in the plain baselines (written 15 December 2026, before any run)

**Why.** In every campaign, a reader that finds another reader's fill lease reads the database at once (proxy option `zretries=0`). Facebook's memcache leases make such readers wait briefly and retry. Plain CH deletes hot keys, so its readers hit lease contention often (1,054 give-ups/s on memcached at 10% writes), and the immediate give-up inflates the measured benefit of in-place updates, the paper's main positive result.

**Change.** Spec suffix `+wait`: wait 2 ms and retry, up to 10 times (20 ms, the cache timeout), then read the database. Every other spec now sends `zretries=0` explicitly (the previous default, so their behaviour is unchanged). bin13 = bin12 with this bench; all other binaries identical.

**Runs** (`scripts/paper_queue_wait.sh`, results in `/tmp/chash-paper/res_wait`, repeat indices 0–4, pairing with existing rows):
- emulated tier: `memento+wait`, `memento+shed+wait`, `memento+upd+shed+wait`; core, writes 1/5/20%, α = 1.2, 24k req/s;
- real memcached: `memento+wait`, `memento+upd+wait`; writes 1/5/10/20%, α = 1.2.

**Hypotheses.**
- **L1:** Waiting lowers plain CH's database reads, most at high write ratios and α = 1.2.
- **L2:** In-place updates still read fewer database reads than plain CH with waiting on real memcached at 5–20% writes (paired 95% interval excludes 0). No size predicted.
- **L3:** Waiting raises p99.

**Reporting.** The paper's comparison for in-place updates becomes the stronger of the two plain-CH variants (with or without waiting) in each configuration, and the paper reports both. Whatever the result, the abstract states the gain against the waiting baseline.

## 8-proxy rerun (written 24 December 2026, before the rerun)

**Why.** Four `sproxy` processes of the `bin10` build, started on 11 December, were still holding the
proxy ports on the second proxy host on 24 December. `paper_cluster.sh stop` had
stopped only the first proxy host unless told otherwise. Proxies started there afterwards failed to bind,
so every later run with 8 proxies sent half of its requests to `bin10` proxies. The runs with 8
proxies before that date used `bin10` on purpose, and runs with 1 or 4 proxies never used that host.
The affected runs are the 15 of campaign v3 with 8 proxies (`cola`, `pegasus+upd`, `pegasus`).

**Rerun** (`scripts/paper_queue_v3p8.sh`): the same 15 runs with `bin12` and the same commands. They
replace the affected rows. `paper_cluster.sh` now refuses to start while any service port is in use.

**Hypothesis.** The staleness count (0) and the database reads stay within the 95% interval of the
rows they replace.

## Update or delete (written 24 December 2026, before any run)

**Why.** In the trace runs, in-place updates reached only keys among the 64 most read per server, so
they almost never ran (at most 0.006% of writes). The replay also treated every `set` as a database
write, although many are refills after a miss. Real memcached never overloaded. The questions are when
updating instead of deleting saves database reads, and whether the overload findings hold on real
memcached.

### Replay interpretation

- A `set` or `add` is a **refill** when the previous request for the key was a `get` or `gets` that
  returned size 0, from the same client, at most 1 s earlier. Refills are removed from the request
  stream, because the proxy fills on its own misses.
- Every other `set`, `add`, `replace`, `cas`, `append`, `prepend`, `incr`, `decr` and `delete` is a
  database write.
- TTLs are ignored.
- Sensitivities: a 10 s window; every `set` and `add` a write.

Seen before writing this: the share of `set`s and `add`s that follow a same-client `get`, and whether
that `get` returned size 0, for clusters 7, 26, 29, 34, 45 and 52. No saving was computed.

### Offline survey (`cmd/tracetool`)

The first 5,000,000 requests of each of the 54 Twitter clusters. One LRU holding 25% of the data bytes
of the keys in the sample (the load generator's rule), pre-loaded with the most requested keys. The
first 2,400,000 requests of the stream warm it and the rest are measured. A miss is one database read.
Policies: **delete**; **update-all** (a write updates a cached copy and moves it to the front);
**update-hot** (only keys among the 1,024 most read in the previous 500,000 requests are updated, the
others deleted). Saving = 1 − database reads(update) / database reads(delete). Concurrency is not
modelled, so the prediction is compared with readers that wait on leases.

A cluster is left out of the summary statistics, and listed, if reads are under 1% of its requests or
delete makes database reads for under 1% of its reads.

### Trace runs on real memcached

Clusters: among those in the summary whose mean value size times 20,000 requests/s is under 50 MB/s
(1 Gb/s links), sort by predicted update-all saving and take the 8 at evenly spaced ranks from lowest
to highest, plus clusters 34 and 7. Uncapped memcached, 20,000 requests/s, 4 proxies, 5 paired runs.
Schemes: `memento`, `memento+wait`, `memento+upd`, `memento+updall`, `cola`, `chbl-e0.25+naive`.

**Hypotheses.**
- **T1:** Update-all saves at least 10% of delete's database reads in at least 10 clusters, and under
  5% in at least half of the clusters in the summary.
- **T2:** In the median cluster among those where update-all saves at least 10%, update-hot gets less
  than half of update-all's saving.
- **T3:** On each replayed cluster, the measured saving of `memento+updall` over `memento+wait` is
  within 10 percentage points of the saving predicted on the same requests.
- **T4:** Update-all lowers the read hit ratio by more than 1 point in no replayed cluster.

### Update-all scheme

`memento+updall` (and `memento+updall+shed`): every committed write updates the home copy under a
version guard if there is one, leaves a missing copy missing, and deletes a lease placeholder.
Emulated tier: core, writes 1/5/20%, α = 1.2 and 24,000 requests/s, 10 paired runs.

**Hypotheses.**
- **A1:** 0 stale reads.
- **A2:** At 10% and 20% writes on Zipf, `memento+updall` makes fewer database reads than
  `memento+upd` (paired 95% interval excludes 0).
- **A3:** In the core configuration `memento+updall+shed` makes database reads within 5% of `cola`'s.

### Real memcached under overload

One memcached thread serves about 76,000 operations/s (13 µs each). At 20,000 requests/s the busiest
server ran at 0.035 of that, so overloading it would take about 34 times our request rate, more than
the 1 Gb/s links carry. Each instance is therefore capped with a cgroup CPU quota
(`systemd-run --user`, 10 ms period) chosen so that it serves about 2,000 operations/s, like the
emulated servers. Before use, the cap must hold every instance within 15% of that rate at saturation,
and keep p99 operation latency under 5 ms at half of it. If it fails either test, the campaign is not
run on capped memcached and the paper says why.

Schemes: `memento`, `memento+wait`, `memento+upd`, `memento+updall`, `memento+shed`,
`memento+upd+shed`, `memento+updall+shed`, `cola`. Configurations: core (10 runs), writes 1/5/20% and
α = 1.2 (5 runs).

**Hypotheses.**
- **O1:** Shedding keeps the busiest server under capacity; in-place updates without shedding do not.
- **O2:** Waiting raises plain CH's database reads in the core configuration.
- **O3:** `memento+updall+shed` makes database reads within 5% of `cola`'s in the core configuration.
- **O4:** 0 stale reads for every scheme.

### Analysis and reporting

Paired by repeat, 95% Student-t intervals. No run is dropped; runs below 95% of offered load are
flagged. Every hypothesis is reported as held or failed. If update-all saves under 5% in more than 80%
of the clusters in the summary, the paper leads with that.

## Trace runs on one server (written 24 December 2026, after 5 test runs of cluster48)

**Why.** In the first 5 runs (cluster48, 16 servers), delete, lease waiting and both update schemes
had the same hit ratio (0.37), where the predictor expects 0.67 for delete. Each memcached server had a
9 MB limit, memcached assigns memory in 1 MB pages to item-size classes, and with more than ten classes
in use each class was held to about one page. The runs did not test updating. They are not used.

**Change.** The trace runs use one memcached server holding 25% of the data, and at least 64 MB
(`bench -ns 1 -min-cache`), and the predictions are recomputed on the same requests with that capacity
(`scripts/trace_runs_prep.sh`). Replication needs more than one server, so `cola` is dropped;
`chbl-e0.25+naive` is dropped too, since one server leaves nothing to route. Schemes: `memento`,
`memento+wait`, `memento+upd`, `memento+updall`, 5 paired runs. Clusters and hypotheses T1–T4 are
unchanged. Seen before writing this: the database reads and hit ratios of those 5 runs.

**Also.** For the same reason the earlier Zipf runs on memcached (at least 8 MB per server) held 90 MB
of data where the emulated servers held 63 MB. The paper now says so.

## Update-all with lease waiting (written 24 December 2026, after 7 of the 10 trace clusters; added)

**Why.** The registered comparison is `memento+updall`, whose readers do not wait on leases, against
`memento+wait`, whose readers do. In the clusters measured so far, waiting alone changed delete's
database reads by up to 17%, so the comparison mixes the two effects. Seen before writing this:
database reads, hit ratios and lease give-ups of the finished runs of clusters 48, 11, 19, 45, 4, 16
and 51.

**Runs** (`scripts/paper_queue_udw.sh`, after the update-or-delete queue): `memento+updall+wait` on the
same 10 clusters, same settings and seeds, 5 runs each. memcached is restarted before each cluster,
because a lowered memory limit does not release memory at once: in the main queue the first run of
cluster16 (`memento`, run 0) kept memory from cluster4 and hit more often than its other runs. No
registered comparison uses that run.

**Reporting.** T3 and T4 are reported as registered. Added next to them: update-all against delete with
the same waiting policy (both waiting, and both not waiting), labelled as added after the fact.

## Trace runs with a fresh memcached per cluster (written 25 December 2026, after the trace runs)

**Why.** The trace runs of the update-or-delete queue restarted memcached only once, and memcached
kept its memory pages assigned to the item sizes of earlier clusters. From the third cluster on, the
server held far less data than in the follow-up runs, which restarted it before each cluster (cluster16:
29 MB against 44 MB; cluster51: 18 MB against 39 MB, with a 64 MB limit). Those runs are not used: they
test a cache smaller than the one the predictions assume, and comparing them with the follow-up
compares two memory layouts. They are kept in `chash/results/paper_ud_carryover/`. Seen before writing
this: all of their results.

**Rerun** (`scripts/paper_queue_ud2.sh`): all 10 clusters, 5 runs each of `memento`, `memento+wait`,
`memento+upd`, `memento+updall` and `memento+updall+wait`, interleaved, with memcached restarted before
each cluster. Settings, seeds and predictions are unchanged. The hypotheses T3 and T4 are judged on
these runs only; the comparisons with the same waiting policy stay labelled as added after the fact.

## Correction: the registered survey and trace runs start from future knowledge (25 December 2026)

The survey and the load generator pre-load the cache with the most requested keys of the whole trace,
which includes requests that come later. A key can therefore be cached before it is first written, so
update-all finds a copy that a real cache would not have (cluster32: 99.9% saving, 0.0% from an empty
cache), and written copies push out keys that were loaded because they will be read (cluster10: 66%
more database reads than delete, 0% from an empty cache). T1 and T2 were judged on that survey and
should not be used. The rerun with a fresh memcached per cluster has the same flaw and was stopped
after 13 runs, which are not used. The Zipf runs are not affected in this way, because their popularity
does not change over time.

**Exploratory, not registered** (`tracetool -explore`, `results/paper_survey/explore.csv`): starting from an empty
cache, three actions on a write (delete; update a copy if there is one; allocate, which also installs a
missing copy) and an adaptive cache that follows whichever action made the fewest misses in shadow
caches over 1/32 of the keys, at 10%, 25% and 50% of the data.

## Held-out test of the adaptive write policy (written 25 December 2026, before the run)

**Why.** The adaptive policy was designed after seeing the first 5,000,000 requests of every cluster.

**Data.** Requests 50,000,001 to 55,000,000 of each of the 54 clusters (`scripts/holdout_traces.sh`),
not looked at before. Clusters with fewer requests are listed and left out.

**Frozen policy** (`cmd/tracetool/explore.go`, commit 584c6ee): shadow caches over 1/32 of the keys for
delete, update and allocate; a decision every 50,000 requests; past misses weighted by 0.7. The cache
starts empty, 2,400,000 requests warm it, and the rest are measured. The summary rule is unchanged.

**Hypotheses**, for the empty start and a cache of 25% of the data:
- **P1:** the adaptive policy is within 2 points of the best fixed action in at least 90% of the clusters.
- **P2:** it makes at most 2% more database reads than delete in every cluster.
- **P3:** it saves at least 10% of delete's database reads in at least 15 clusters.
- **P4:** update alone and allocate alone each make over 1% more database reads than the better of the
  other two actions in at least 5 clusters, so no fixed action suits every workload.

**Decision.** If P1 or P2 fails, the paper is not built around this policy as it stands. The other cache
sizes are reported without a hypothesis.

## Held-out test: result (25 December 2026)

All four criteria are met (`results/paper_survey/holdout.csv`, 52 clusters in the summary, 25% cache): P1 51 of 52
clusters within 2 points; P2 at most 1.0% more than delete; P3 24 clusters; P4 update 15 and allocate 7
clusters. At 50% of the data, for which nothing was registered, the policy made up to 7.3% more
database reads than delete.

## Delete, update or install on real memcached (written 25 December 2026, before any run)

**Why.** The write-action results are simulated.

**Runs** (`scripts/paper_queue_wr.sh`): one memcached server with 25% of the data and at least 64 MB,
empty at the start and restarted before each cluster; 20,000 requests/s, 60 s of warm-up at twice that
rate, 30 s measured, 4 proxies, 5 paired runs; the store assigns versions in commit order; readers wait
on leases. Schemes: `memento+wait` (delete), `memento+updall+wait` (update), `memento+alloc+wait`
(install: a write takes a CAS token or a lease before it commits and stores its value under that token
afterwards). Clusters (`scripts/select_write_clusters.py`): 48, 54, 19, 45, 52, 43, 25, 32, and 7, 12.
Predictions on the same requests: `results/paper_wr/prediction.csv`.

**Hypotheses.**
- **W1:** install's measured saving against delete is within 10 points of the predicted one in at least
  8 of the 10 clusters.
- **W2:** the same for update.
- **W3:** in at least 8 clusters the action predicted best is the measured best or within 2 points of it.
- **W4:** 0 stale reads.

Order (changed 25 December, 09:20, after the first runs of cluster48): run 0 of every cluster, then
run 1, and so on, with memcached restarted before each cluster each time. Nothing else changes.

Restarted 25 December, 09:42, with `-o hashpower=21,no_lru_crawler` for every scheme. With memcached's
defaults the install runs of cluster48 had one to three stalls of about 100 ms each (p99 17 and 185 ms, 382 and
5,056 failed writes), and cluster19 had timeouts under delete and update too. On a separate host the
stalls began when memcached grew its hash table or started its LRU crawler, and one run with the table
pre-sized and the crawler off had none. The runs made before the restart (clusters 48, 54, 19, 45 and 52) are
kept in `results/paper_wr_defaults`, are not used for W1 to W4, and are reported as the behaviour of the
defaults. Seen before the restart: their database reads and latencies.

Restarted again 25 December, 10:05, with two changes. (1) `-c 8192` for every scheme. The first install
run of cluster48 after the previous restart still stalled (476 failed writes), so the hash table and the crawler were
not the whole cause. A monitor on the cache host then recorded a stall while memcached was moving
memory pages between item sizes; the proxies closed the connections that timed out and reconnected, and memcached
refused about 3,300 connections because it was at its limit of 1,024. This was during the install run of
cluster19. (An earlier version of this entry said it was an update run, which the run times show to be wrong.) Delete and
update runs of cluster19 also had timeouts, but no recording shows why. (2) A fourth scheme, `memento+adapt+wait`: the proxies
report the requests of 1/32 of the keys, the controller runs the shadow caches of the frozen policy
(the same code as the simulation, `internal/shadow`) and tells the proxies which action to use. The 10 runs before this restart
are kept in `results/paper_wr_conns` and not used for W1 to W4.

**Hypotheses for the adaptive scheme** (written before its first cluster run):
- **W5:** it makes at most 5% more database reads than the best measured fixed action in at least 8 of the 10 clusters.
- **W6:** it makes at most 2% more database reads than delete in every cluster.

No run is dropped. If W1 or W3 fails, the simulated results are not used as evidence about memcached.

**Predictions recomputed (25 December, 10:18, seen: all four schemes of cluster48).** A review found that
the load generator warms up at 20,000 requests/s and not at 40,000 as stated above, so the runs measure
about requests 1.2M to 1.8M of each trace, while the predictions were for 2.4M to 3.0M. The runs are
unchanged. `prediction.csv` now covers requests 1,200,001 to 1,800,000; the first version is kept as
`prediction_wrong_window.csv`. Arrival times are drawn anew in each run, so the measured window shifts by
a few hundred requests between runs. W1 to W6 are judged with the new predictions.

## Robustness of the held-out comparison (written 25 December 2026, before the run)

**Why.** The same review noted that the replay gives every request the key's last value size in the
window, which uses later requests, and the simulation ignores the TTLs in the traces.

**Runs** (`scripts/holdout_robust.sh`): the held-out part again, empty start, frozen policy, in two
variants: value sizes known only from the past; the same with each item expiring after the TTL of the
operation that wrote or refilled it.

**Expectation.** P1 to P3 hold in both variants at a 25% cache. The paper reports both whatever the outcome.

**Result (25 December, 10:29).** The expectation holds in both variants. With causal sizes and with TTLs the policy is
within 2 points of the best action in 51 of 52 clusters and at most 1.0% worse than delete, and it saves at least 10% in 24 and 23
clusters (24 before).

## Write-action runs restarted with two cores per memcached (written 25 December 2026, before the restart)

**Seen before writing this:** all results of the first round (43 runs, all 10 clusters; W1 and W6 failing, W2 to W5
holding) and that more runs had finished, whose results were not looked at.

**Why.** Installing had p99 spikes of about 100 ms. `paper_cluster.sh` confines every thread of a memcached process,
its worker and its background threads, to one core. On a separate host with everything on one machine
(`scripts/spike_diag.sh`, cluster43, installing, `results/paper_wr_diag/spike_*.txt`) all 6 runs with memcached on one core
collapsed (over 90% timeouts), whether that was core 0 or core 1, and all 4 runs with two cores had no
timeout and a p99 of 7.6 ms. Keeping 1,024 instead of 64 idle connections per proxy made no difference. The spikes are therefore attributed to
our pinning. This has not yet been shown on the cluster host, where the first cluster of the rerun is cluster43 for that reason.

**Change.** Each memcached may use two cores. It still has one worker thread. Nothing else changes, including clusters, schemes, seeds,
predictions and W1 to W6, which are judged on the new runs. The runs so far are kept in
`results/paper_wr_onecore`, and the paper reports the outcome of W1 to W6 on both sets.

**Result of the first two-core round (25 December, 13:04, 40 runs, one per cluster and scheme).** W1 fails (7 of 10 clusters within ten
points) and W6 fails (4.1% more database reads than delete on cluster48). W2 (8 of 10), W3 (9 of 10), W4 (no stale read) and W5 (9 of 10)
hold. These are the outcomes of the one-core round as well. No operation timed out, and installing raises p99 by at most 0.9 ms over deleting.
Four more rounds are running, and the verdicts are final only when they have finished.

## Exploratory analyses added after the held-out results were known (25 December 2026)

Not registered. They use only archived data (`write_numbers.py`).

- **Offline choice.** The action with the fewest database reads on the design part, applied to the held-out part, is within two points of
  the best action in every cluster at 10, 25 and 50% caches. It is at least as good as the adaptive policy at every cache size. The rule has no parameter.
- **Limited choices.** What is lost if only two of the three actions are available.
- **All database requests.** Savings of reads and writes together, since writes reach the database under every action.
- **Advice table.** Clusters grouped by the share of delete's misses that follow a write, with limits (10% and 50%) chosen after seeing the data.

The paper now calls the adaptive policy the online policy.

## A margin for the adaptive policy, rejected on design data (25 December 2026)

After W6 failed we tried to let the policy leave deleting only if another action's shadow cache misses at least 2, 5 or 10% less
(`scripts/margin_traces.sh`, `results/paper_survey/margin_design.csv`, design part). At a 25% cache the clusters within two points of the best
action fall from 50 (no margin) to 50, 43 and 39 of 52, and at 50% from 45 to 45, 41 and 36 of 51. The policy keeps no margin, and no held-out test was run.

## A second company, an object-level policy, and a workload that changes (written 25 December 2026, 14:33, before any of these simulations)

**Why.** All workloads so far come from Twitter, the policy of Mao et al. (HotNets'24) was argued about and not run, and no test has a workload that changes.

**Seen before writing this.** The operation mix of the first 9M rows of Meta's 2024 trace (rows per operation, hit counts and the largest applications), and the order of rows
within a second. No simulation of any action on Meta's data. On Twitter all earlier results.

### M: Meta's key-value cache

**Data.** `kvcache/202401` of Meta's public CacheLib traces, five days of a sample of keys from an 8,000-host cluster, with time, key, hits, size, TTL and an application identifier
(use case) per row. Each application is one workload, as each Twitter cluster is. Rows carry a repeat count, which we expand into requests.

**Interpretation.** GET and GET_LEASE are reads. SET_LEASE is a refill by definition. A SET is a refill if a read of the same key and application missed in the same second or the one before, and otherwise a
write. DELETE is a write. Rows of the same second are not in causal order (a refill is listed before the read that missed), so the rule looks at the whole second. On the rows
already inspected the rule marks 98.4% of the SET_LEASE rows as refills, which it does not use.

**Workloads.** The trace is halved by time. The design part is the first 5M requests of an application in the first half, the held-out part its first 5M in the second half. Applications with
at least 1M requests in both parts enter. Warm-up is the first 48% of a part. Cache sizes (10, 25, 50%) and the summary's exclusions are those of the Twitter study.

**Hypotheses** (25% cache, held-out part, over the applications in the summary):
- **M1:** the action best on the design part is within 2 points of the best action in at least 90% of the applications.
- **M2:** the online policy, unchanged, is within 2 points of the best in at least 90%, and never more than 2% worse than delete.
- **M3:** the advice table holds. Where under 10% of delete's misses follow a write in the design part, no action saves more than 10%. Where 50% or more do, installing saves at least 5%.
- **M4** (expectation about the workload): the share of misses that follow a write is under 10% in most applications, because few of the inspected requests are writes. The choice of action would then matter less at Meta than at Twitter.

### O: choosing for each object

**Policy.** For every object the average number of writes between reads, E[W], is tracked exactly. A write updates the object if E[W] times the cost of an update is below the cost of a
miss, and deletes it otherwise. This is Mao et al.'s practical rule (their section 3.3, with the cost of an invalidation set to 0). An object without history is updated. The ratio r of the cost of an update to the
cost of a miss is 0.1, 0.5 and 1. A second version of the rule installs where the first updates.

**Runs.** Twitter, held-out part, three cache sizes, and the Meta applications.

**Hypotheses** (Twitter, 25% cache):
- **O1:** the object-level choice between updating and deleting is more than 2 points below the best whole-cache action in at least 8 of 52 clusters at every r, because it cannot install.
- **O2:** the object-level choice between installing and deleting, at its best r in each cluster, is within 2 points of the best whole-cache action in at least 90% of the clusters. We do not know whether it is better.

### C: a workload that changes

**Runs.** The held-out parts of two Twitter clusters one after the other through one cache, which holds 25% of the mean of their data. Pairs are the three clusters where installing loses most against deleting on the held-out part with
the three where it saves most, in both orders, 18 sequences. The whole second part is measured. The frozen choice is the action that is best on the first cluster.

**Hypotheses:**
- **C1:** the online policy makes fewer database reads than the frozen choice in at least 15 of 18 sequences.
- **C2:** it makes at most 5% more database reads than the best fixed action for the second part in at least 15 of 18.

This change is artificial and abrupt. It shows whether the policy can follow a change and not how often real workloads change.

### The change on memcached (written 25 December 2026, 14:50, before the simulated sequences were looked at)

**Runs** (`scripts/paper_queue_sw.sh`, after the write-action campaign, same testbed and settings). One trace holds the first 1.8M rows of cluster 48, where installing loses, and then the first 1.8M of cluster 12,
where it wins, and another holds them in the other order. At 20,000 requests/s the change comes about 30 s into a measurement of 90 s (refills are dropped from the rows, so slightly earlier). The cache holds 25% of the data of both parts. Three fixed actions and the
online policy, five runs each.

**Hypotheses:**
- **L1:** over the measured 90 s the online policy makes fewer database reads than the frozen choice, the fixed action with the fewest database reads in the first 25 s, in both orders.
- **L2:** in the last 30 s it makes at most 5% more database reads than the best fixed action in the same seconds, in both orders.
- **L3:** no stale read.

### Results of M, O and C (25 December 2026, 15:05)

- **M1 to M4 hold.** Offline choice near the best in 29 of 29 applications, online policy in 29 of 29 and at most 1.8% worse than delete. Under a share of 10% no action saves more than 4.0%, and in the two applications
  with a share of at least 50% installing saves at least 51%. The share is under 10% in 23 of 29.
- **O1 holds:** 13, 15 and 33 clusters at r = 0.1, 0.5 and 1. **O2 fails:** 46 of 52 clusters, 47 were needed.
- **C1 fails:** 6 of 18. **C2 fails:** 14 of 18. In 12 sequences the action that was best on the first cluster was also the best on the second, which we had not checked when we chose the pairs. In the other 6 the
  online policy made fewer reads than the frozen choice.

The rows of the held-out part have the checksums of the earlier run, and the fixed actions and the online policy reproduce `holdout.csv` exactly.

### Correction and sensitivity for Meta (written 25 December 2026, 15:14, before the rerun produced any result)

**Error.** A review found that the first run dropped refills together with the value sizes they carry, so a key whose size appears only in refills got a size drawn from Twitter's cluster 34. The results above
used these sizes. The rerun takes a key's size from any row that shows one. M1 to M4, O1 and O2 are judged again on the corrected data, and the paper uses only the corrected data.

**What the trace does not say.** The order of requests within a second is unknown, and a row stands for several requests. The main run replays rows in the order of the file and the requests of a row one after the other. Whether an unlabelled SET is
a write or a refill is decided by our rule. Three variants at a 25% cache test both:
- **shuffled:** the requests of each second are replayed in random order (fixed seed);
- **all sets:** every SET without a lease is a write;
- **no sets:** every SET is a refill, and only DELETE is a write.

**Expectation:** in every variant the offline choice stays within 2 points of the best action in at least 90% of the applications, and in **shuffled** and **no sets** deleting stays near the best in more applications than installing. In **all sets**
we expect installing to look better, since that variant turns refills into writes.

**Results of the rerun (25 December, 15:38).** The verdicts on M1 to M4, O1 and O2 are the same on the corrected data. M1: 29 of 29. M2: 29 of 29, at most 1.6% worse than delete. M3: at most 4.4% under a share of 10%, at least 53% from a share of 50%. M4: 23 of 29.
The ranking of the fixed actions at Meta changed. Deleting is near the best in 20 applications (23 with the wrong sizes), updating in 27 and installing in 14, so the best fixed action at Meta is updating.

**Expectation for the variants: failed in part.** The offline choice is near the best in every application in all of them (29 of 29, 29 of 29, 28 of 28, 29 of 29). Shuffled seconds change little (deleting 20, installing 14). With no SET as a write, installing is near the
best in 28 applications and deleting in 27, where we had expected deleting to stay ahead. With every SET as a write installing is near the best in all 29 and deleting in 4.

## Forward transfer to memcached (25 December 2026, before the new replay)

W3 compared a simulation to measurements of approximately the same requests. Always installing also
met its two-point criterion in nine of ten clusters in the first round. This motivates a separate
test. We have seen the Twitter design and held-out simulations, the first memcached round and
the sensitivity analyses of the advice table. We have not examined the new replay window.
The new test does not replace W1--W6 or change their decision rule.

Use the same ten Twitter clusters (7, 12, 19, 25, 32, 43, 45, 48, 52, 54). Fix the byte budget at
256 MiB for both windows, independent of the later working set. On the first 5M raw rows, separate
refills as before and warm for 2.4M retained requests. Choose the fixed action with fewest simulated
database reads, breaking exact ties in order delete, update, install. Save these choices before
measuring anything. Replay only rows 55,000,001 through 60,000,000, starting with no state from
the earlier window. Rows 50,000,001 through 55,000,000 were used for the simulation study.

On one Linux host use loopback, four proxies, the 5 ms versioned backend and a fresh memcached
process per action with one worker on two cores. Run each fixed action three times, rotating the
order by one position each round. Within a cluster and round use the same Poisson arrival seed
and trace for all three actions. Offer 20,000 requests/s, warm 60 s, measure 30 s. Use the existing
benchmark's stall rule and retain the manifests. No substitution for missing clusters, no fitting
to the later window, no exclusion based on measured hits. Report failures and incomplete runs.

For each cluster average the three paired percentage savings against delete. The gap is the best
of the three means minus the chosen action's mean, in points of delete's reads. Compare to all
fixed actions on the same clusters, including the strongest constant in hindsight. Give the
individual gaps and the mean over clusters, without a population-level significance claim.

- **F1:** the frozen choice is within two points in at least eight of the ten clusters.
- **F2:** its mean gap is strictly smaller than that of each constant action. A tie fails.
- **F3:** there are no stale reads, failed writes or unchecked or malformed reads.

F1 alone does not establish a benefit over a fixed action. If F2 fails, do not recommend the
selector as superior on memcached. The two-point cutoff and counts do not imply a latency gain.

## Exploratory checks of the logged order and refill window (25 December 2026)

These follow the original Meta comparisons. We have already seen those results and inspected
the operation order in a prefix of the first day. These checks are not preregistered. They do
not change M1--M4 or V1--V2.

Hold the application, anonymized key, and evidence of a miss fixed. Test two variations of
the matching rule. `prior` considers only misses already encountered in the file, within
the current or preceding second. `same` considers every miss in the store's second but
does not match across a second boundary. Check recall on SET_LEASE rows with the label
hidden from the matching rule, then honor the labels in every replay. Only ordinary SETs
change interpretation. Evaluate both rules at 25% capacity over the original split files'
row boundaries, expanding counts, warming on 48% of each reconstructed stream and applying
the original eligibility rule. Compare identical application IDs across interpretations.
There is no write ground truth for ordinary SETs; these are sensitivity checks, not estimates
of the error rate of an operational system.

## Anchored reconstructions (25 December 2026, before any anchored run)

A review of the Meta variants found that they change more than the meaning of a store. The cap of
5M requests is applied under the main rule, so a variant that restores stores replays a longer stream
(up to 14.2M requests under `allsets`), warms on 48% of that longer stream and measures other reads.
The `-meta-anchored` replay fixes this: every variant starts measuring at the trace position where the
main rule's warm-up ends and uses the main rule's byte budget, so all of them measure the same reads
and differ only in the stores they keep. Run `same`, `prior`, `allsets` and `nosets` at a 25% cache on
the same split files. The main rule run this way must reproduce `meta.csv` exactly.

Exploratory. We have seen the unanchored results for `allsets` (no common near-best action in 15 of 29
applications) and expect a similar count. Report the anchored counts beside the unanchored ones,
whichever way they fall.

## Results of the timing rules (25 December 2026, 19:18)

All five days, same split and checksums as before; the main rule's counts are unchanged. With labels hidden,
`prior` finds 9.0% of the 48.1M lease-fill rows, `same` 92.1% and the main rule 98.3%. `prior` has no common
near-best action with the main rule in 15 of 29 applications, the same count as `allsets`; `same` has none in 0 of 29.

**Result (19:25).** The main rule reproduces `meta.csv` exactly and every variant measures the same reads. No common
near-best action: `prior` 15 of 29, `allsets` 15 of 29, `same` 0 of 29, `nosets` 0 of 28. The unanchored counts are the same.

## Reported sample and deviations, 25 December 2026

`paper_wr`: all five rounds (200 runs). `paper_forward`: all three rounds (90 runs). `paper_sw`: rounds 0 to 2
(24 of the 28 runs recorded at 19:21 Eastern; five rounds were planned). The cutoff for `paper_sw` was chosen after
seeing earlier rounds, so L1 to L3 are descriptive. An earlier public revision of the artifact used two forward
rounds and one transition round. No verdict changed.

W1 and W6 failed; W2 through W5 held. W1 rules out using the simulations as evidence about deployment. F1 and F3
hold and F2 fails: always installing has the smaller mean gap. Neither transition order meets L1, only one meets L2,
and L3 holds. The paired disagreement measure, reversal counts, frozen reinterpretation checks and timing rules are
exploratory.
