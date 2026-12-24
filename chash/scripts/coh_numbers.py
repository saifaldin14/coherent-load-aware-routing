#!/usr/bin/env python3
"""Generate LaTeX macros for every number the paper quotes from experiments.

Usage: python3 scripts/coh_numbers.py <results dir> <paper dir>
Writes <paper>/eval/numbers.tex (\\newcommand definitions) and
<paper>/eval/numbers.md (the same values, for the claims map).
A value that cannot be computed is written as "??" so it is visible in the PDF.
"""
import os
import sys
import warnings

import numpy as np
import pandas as pd

warnings.filterwarnings("ignore", category=RuntimeWarning)
RES = sys.argv[1] if len(sys.argv) > 1 else "results/paper_final"
OUT = sys.argv[2] if len(sys.argv) > 2 else "../paper"


def load():
    d = pd.read_csv(os.path.join(RES, "stale_summary.csv"))
    e = os.path.join(RES, "stale_extra.csv")
    if os.path.exists(e):
        x = pd.read_csv(e)
        keys = ["spec", "workload", "alpha", "rate", "read", "n", "proxies", "event", "rep"]
        d = d.merge(x[keys + ["spread_share"]], on=keys, how="left")
    o = os.path.join(RES, "stale_overhead.csv")
    if os.path.exists(o):
        x = pd.read_csv(o)
        keys = ["spec", "workload", "alpha", "rate", "read", "n", "proxies", "event", "rep"]
        d = d.merge(x[keys + ["proxy_cpu", "proxy_net_mbps", "proxy_rss_mb", "cache_cpu", "ctl_cpu", "ctl_net_mbps",
                              "cache_ops_per_request"]],
                    on=keys, how="left")
    d["stale_pct"] = 100 * d.stale / d.checked.clip(lower=1)
    # Registered exclusion rule: runs are never dropped, but a run that served
    # under 95% of its offered load is flagged and counted.
    d["low"] = d.throughput < 0.95 * d.rate
    return d


d = load()
z = d[(d.workload == "zipf") & (d.alpha == 0.99) & (d.rate == 20000)]
core = z[(z.read == 0.9) & (z.proxies == 4)]
macros = {}
notes = {}


BASELINES = r"^(memento|memento\+shed|chbl-e0\.25|chbl-e0\.25\+coh\d*|dchoices|dchoices\+coh\d*|pkg|pkg\+coh\d*)$"
# Registered classes: coherent by design (CH, CH + shedding, CH + in-place updates, whole set, PKG with
# tracking, which invalidates both of its candidates); measured only (CH-BL and
# D-Choices with tracking); stale (primary-only invalidation).
BY_DESIGN = r"^(memento|memento\+shed|memento\+upd|memento\+upd\+shed|memento\+updall|memento\+updall\+shed|memento\+wait|memento\+shed\+wait|memento\+upd\+wait|memento\+upd\+shed\+wait|chbl-e0\.25\+coh\d*|dchoices\+coh\d*|pkg|pkg\+coh\d*)$"


def mean(frame, spec, col):
    if col not in frame:
        return np.nan
    v = frame[frame.spec == spec][col]
    return float(v.mean()) if len(v) else np.nan


def put(name, value, fmt, note):
    if isinstance(value, float) and not np.isnan(value):
        value += 0.0  # no "-0" for values that round to zero
        if fmt.format(value).lstrip("-").strip("0.,%\\") == "":
            value = abs(value)
    macros[name] = "??" if value is None or (isinstance(value, float) and np.isnan(value)) else fmt.format(value)
    notes[name] = note


def gain(frame, a, b, col="db_reads"):
    """Percent by which scheme a's col is below scheme b's: the mean over repeats
    both schemes ran of the per-repeat reduction (runs with the same repeat
    index share the workload seed and key layout)."""
    x = frame[frame.spec == a].groupby("rep")[col].mean()
    y = frame[frame.spec == b].groupby("rep")[col].mean()
    r = x.index.intersection(y.index)
    if len(r) == 0:
        return np.nan
    return float((100 * (1 - x[r] / y[r])).mean())


def lower(a, b):
    """Percent by which a is below b."""
    return 100 * (1 - a / b) if b and not np.isnan(a) and not np.isnan(b) else np.nan


# Staleness under primary-only invalidation (core: 4 proxies, 10% writes).
put("staleCHBL", mean(core, "chbl-e0.25+naive", "stale_pct"), "{:.1f}\\%", "CH-BL primary-only, stale % of reads, core")
put("staleDC", mean(core, "dchoices+naive", "stale_pct"), "{:.0f}\\%", "D-Choices primary-only, stale %, core")
put("stalePKG", mean(core, "pkg+naive", "stale_pct"), "{:.0f}\\%", "PKG primary-only, stale %, core")
one = z[(z.read == 0.9) & (z.proxies == 1)]
put("staleCHBLone", mean(one, "chbl-e0.25+naive", "stale_pct"), "{:.0f}\\%", "CH-BL primary-only, 1 proxy")
put("staleDCone", mean(one, "dchoices+naive", "stale_pct"), "{:.0f}\\%", "D-Choices primary-only, 1 proxy")
for n, nm in ((4, "Four"), (8, "Eight")):
    g = z[(z.read == 0.9) & (z.proxies == n)]
    put(f"staleLocal{nm}", mean(g, "chbl-e0.25", "stale_per_million"), "{:,.0f}",
        f"CH-BL local tracking, stale per million, {n} proxies")
sat = d[(d.workload == "zipf") & (d.alpha == 1.2) & (d.proxies == 4) & (d.read == 0.9)]
put("staleCHBLsat", mean(sat, "chbl-e0.25+naive", "stale_pct"), "{:.0f}\\%", "CH-BL primary-only, alpha 1.2")
put("staleDCsat", mean(sat, "dchoices+naive", "stale_pct"), "{:.0f}\\%", "D-Choices primary-only, alpha 1.2")

# Database reads, core.
for sp, nm in (("cola", "Cola"), ("memento", "CH"), ("chbl-e0.25", "CHBL"), ("chbl-e0.25+naive", "CHBLdep"),
               ("chbl-e0.25+coh", "CHBLwhole"), ("memento+shed", "CHshed"), ("chbl-e0.25+shed", "CHBLshed")):
    put(f"db{nm}", mean(core, sp, "db_reads"), "{:,.0f}", f"DB reads/s, core, {sp}")
    put(f"pnn{nm}", mean(core, sp, "p99_ms"), "{:.0f}", f"p99 ms, core, {sp}")
put("colaVsCH", gain(core, "cola", "memento"), "{:.0f}\\%",
    "CoLA DB reads below CH, core")
put("colaVsCHBL", gain(core, "cola", "chbl-e0.25"), "{:.0f}\\%",
    "CoLA DB reads below CH-BL local tracking, core")


def coherent(frame):
    """Baselines that are coherent by design (registered class)."""
    return frame[frame.spec.str.match(BY_DESIGN)]


def paired(frame, a, b, col="db_reads"):
    """Mean and 95% t half-width of the per-repeat percentage by which a is below b.
    Runs with the same repeat index share the workload seed and key layout."""
    x = frame[frame.spec == a].groupby("rep")[col].mean()
    y = frame[frame.spec == b].groupby("rep")[col].mean()
    r = x.index.intersection(y.index)
    if len(r) < 2:
        return np.nan, np.nan
    v = 100 * (1 - x[r] / y[r])
    from scipy import stats
    return float(v.mean()), float(stats.t.ppf(0.975, len(v) - 1) * v.std(ddof=1) / np.sqrt(len(v)))


def best_coherent(frame, col="db_reads"):
    c = coherent(frame)
    if not len(c):
        return np.nan, ""
    m = c.groupby("spec")[col].mean()
    return float(m.min()), m.idxmin()


bc, bcn = best_coherent(core)
put("dbBestCoh", bc, "{:,.0f}", f"DB reads/s of the best coherent baseline, core ({bcn})")
put("colaVsBestCoh", gain(core, "cola", bcn) if bcn else np.nan, "{:.0f}\\%",
    "CoLA DB reads below the best coherent baseline, core")
NAMES = {"memento": "CH", "memento+shed": "CH with shedding", "memento+upd": "CH with in-place updates", "memento+upd+shed": "CH with in-place updates and shedding", "memento+updall": "CH with update-all", "memento+updall+shed": "CH with update-all and shedding", "chbl-e0.25+coh": "CH-BL with whole-set invalidation",
         "chbl-e0.25+coh2": "CH-BL with whole-set invalidation ($c=2$)", "dchoices+coh": "D-Choices with whole-set invalidation",
         "dchoices+coh2": "D-Choices with whole-set invalidation ($c=2$)", "pkg": "PKG with tracking"}
macros["nameBestCoh"] = NAMES.get(bcn, "??")
notes["nameBestCoh"] = "name of the best coherent-by-design baseline, core"
pm_, ph_ = paired(core, "cola", bcn) if bcn else (np.nan, np.nan)
put("colaVsBestCohCI", ph_, "{:.0f}", "95% half-width (points) of the paired per-repeat difference, CoLA vs best coherent baseline, core")
put("colaVsCHshed", gain(core, "cola", "memento+shed"), "{:.0f}\\%",
    "CoLA DB reads below CH with shedding (fixed baseline), core")
pm2, ph2 = paired(core, "cola", "memento+shed")
put("colaVsCHshedCI", ph2, "{:.0f}", "95% half-width of the paired difference to CH with shedding, core")
pm = coherent(core).groupby("spec").p99_ms.mean()
put("pnnMinCoh", pm.min() if len(pm) else np.nan, "{:.0f}", f"lowest p99 ms among coherent baselines, core ({pm.idxmin() if len(pm) else ''})")
macros["nameMinCoh"] = NAMES.get(pm.idxmin(), "??") if len(pm) else "??"
notes["nameMinCoh"] = "coherent-by-design baseline with the lowest p99, core"
put("pnnGapCHshed", mean(core, "cola", "p99_ms") - mean(core, "memento+shed", "p99_ms"), "{:.0f}",
    "p99 ms CoLA pays over CH with shedding, core")
put("pnnGapCHshedPct", 100 * (mean(core, "cola", "p99_ms") / mean(core, "memento+shed", "p99_ms") - 1), "{:.0f}\\%",
    "relative p99 increase of CoLA over CH with shedding, core")
for sp, nm in (("cola", "Cola"), ("memento+shed", "CHshed"), ("memento", "CH")):
    put(f"pfifty{nm}", mean(core, sp, "p50_ms"), "{:.1f}", f"median latency ms, core, {sp}")
put("pnnCoreGap", mean(core, "cola", "p99_ms") - pm.min() if len(pm) else np.nan, "{:.0f}",
    "p99 ms CoLA pays over the fastest coherent baseline, core")
for sp, nm in (("pegasus", "Del"), ("pegasus+upd", "Upd")):
    put(f"dbAbl{nm}", mean(core, sp, "db_reads"), "{:,.0f}", f"DB reads/s, core, {sp} (no shedding)")
    put(f"pnnAbl{nm}", mean(core, sp, "p99_ms"), "{:.0f}", f"p99 ms, core, {sp} (no shedding)")
# Where CoLA's gain comes from: hot-set replication with deletes or in-place
# updates (no shedding) against the fixed baseline, and CoLA against both.
put("ablUpdVsCHshed", gain(core, "pegasus+upd", "memento+shed"), "{:.0f}\\%",
    "hot set with in-place updates, no shedding: DB reads below CH with shedding, core")
put("ablDelVsCHshed", gain(core, "pegasus", "memento+shed"), "{:.0f}\\%",
    "hot set with deletes, no shedding: DB reads below CH with shedding, core")
put("colaVsAblUpd", gain(core, "cola", "pegasus+upd"), "{:.0f}\\%",
    "CoLA DB reads below the same hot set without shedding, core")
pm3, ph3 = paired(core, "cola", "pegasus+upd")
put("colaVsAblUpdCI", ph3, "{:.0f}", "95% half-width of the paired difference, CoLA vs no shedding, core")
for sp, nm in (("cola", "Cola"), ("memento", "CH"), ("chbl-e0.25+coh", "CHBLwhole"), ("chbl-e0.25+naive", "CHBLdep"),
               ("chbl-e0.25", "CHBL")):
    put(f"rho{nm}", mean(core, sp, "max_rho"), "{:.2f}", f"max server load / capacity, core, {sp}")
    put(f"hit{nm}", mean(core, sp, "hit"), "{:.2f}", f"hit ratio, core, {sp}")
for sp, nm in (("chbl-e0.25+naive", "CHBLdep"), ("dchoices+naive", "DCdep"), ("pkg+naive", "PKGdep")):
    put(f"pm{nm}", mean(core, sp, "stale_per_million") / 1000, "{:,.0f}", f"stale reads per million, core, {sp}, thousands")
for sp, nm in (("dchoices+coh", "DCwhole"), ("pkg", "PKG"), ("dchoices", "DC")):
    put(f"db{nm}", mean(core, sp, "db_reads"), "{:,.0f}", f"DB reads/s, core, {sp}")

# Write-ratio sweep: CoLA vs CH and CH-BL (4 proxies, 20k).
w = z[z.proxies == 4]
vs_ch, vs_chbl, vs_coh, vs_shed, gap_shed, noshed = [], [], [], [], [], []
for rd in sorted(w.read.unique()):
    g = w[w.read == rd]
    c = mean(g, "cola", "db_reads")
    vs_ch.append(gain(g, "cola", "memento"))
    vs_chbl.append(gain(g, "cola", "chbl-e0.25"))
    bcn_g = best_coherent(g)[1]
    vs_coh.append(gain(g, "cola", bcn_g) if bcn_g else np.nan)
    vs_shed.append(gain(g, "cola", "memento+shed"))
    gap_shed.append(mean(g, "cola", "p99_ms") - mean(g, "memento+shed", "p99_ms"))
    noshed.append(gain(g, "cola", "pegasus+upd"))
    pc = round((1 - rd) * 100)
    word = {1: "One", 5: "Five", 10: "Ten", 20: "Twenty"}.get(pc)
    if word:
        put(f"writesVsCoh{word}", vs_coh[-1], "{:.0f}", f"% CoLA below the best coherent baseline at {pc}% writes")
for nm, vals in (("CH", vs_ch), ("CHBL", vs_chbl), ("Coh", vs_coh), ("CHshed", vs_shed), ("NoShed", noshed)):
    v = [x for x in vals if not np.isnan(x)]
    put(f"writesVs{nm}Lo", min(v) if v else np.nan, "{:.0f}", f"min % CoLA below {nm} across write ratios")
    put(f"writesVs{nm}Hi", max(v) if v else np.nan, "{:.0f}", f"max % CoLA below {nm} across write ratios")

v = [x for x in gap_shed if not np.isnan(x)]
put("writesGapShedLo", min(v) if v else np.nan, "{:.0f}", "min p99 ms CoLA above CH with shedding across write ratios")
put("writesGapShedHi", max(v) if v else np.nan, "{:.0f}", "max p99 ms CoLA above CH with shedding across write ratios")

# Saturation (alpha 1.2, 20k; and alpha 0.99, 24k).
z24 = d[(d.workload == "zipf") & (d.alpha == 0.99) & (d.rate == 24000) & (d.proxies == 4) & (d.read == 0.9)]
for frame, tag in ((sat, "Sat"), (z24, "Load")):
    for sp, nm in (("cola", "Cola"), ("memento", "CH"), ("chbl-e0.25", "CHBL"), ("pegasus+upd", "NoShed"),
                   ("memento+shed", "CHshed"), ("chbl-e0.25+shed", "CHBLshed")):
        put(f"to{tag}{nm}", 100 * mean(frame, sp, "timeout_share"), "{:.1f}\\%", f"timeouts, {tag}, {sp}")
        put(f"rho{tag}{nm}", mean(frame, sp, "max_rho"), "{:.2f}", f"max load, {tag}, {sp}")
        put(f"db{tag}{nm}", mean(frame, sp, "db_reads"), "{:,.0f}", f"DB reads/s, {tag}, {sp}")

# Model check (primary-only, Zipf).
if "spread_share" in d:
    m = d[d.spec.isin(["chbl-e0.25+naive", "dchoices+naive"]) & (d.workload == "zipf") & d.spread_share.notna()]
    r = (m.stale / m.checked.clip(lower=1)) / m.spread_share
    r = r.groupby([m.spec, m.alpha, m.rate, m.read, m.proxies]).mean()
    put("modelLo", r.min() if len(r) else np.nan, "{:.2f}", "min measured/predicted stale share, Zipf")
    put("modelHi", r.max() if len(r) else np.nan, "{:.2f}", "max measured/predicted stale share, Zipf")
    t = d[d.spec.isin(["chbl-e0.25+naive", "dchoices+naive"]) & d.workload.str.startswith("trace") & d.spread_share.notna()]
    rt = ((t.stale / t.checked.clip(lower=1)) / t.spread_share).groupby([t.spec, t.workload]).mean()
    put("modelTrLo", 100 * rt.min() if len(rt) else np.nan, "{:.0f}", "min measured stale share as % of sigma, traces")
    put("modelTrHi", 100 * rt.max() if len(rt) else np.nan, "{:.0f}", "max measured stale share as % of sigma, traces")

# Twitter traces (4 proxies).
for wl, nm in (("trace:c34", "Rd"), ("trace:c7", "Wr")):
    t = d[(d.workload == wl) & (d.proxies == 4)]
    put(f"tr{nm}CHBLdep", mean(t, "chbl-e0.25+naive", "stale_per_million"), "{:,.0f}", f"{wl}: CH-BL primary-only, stale/1e6")
    put(f"tr{nm}CHBL", mean(t, "chbl-e0.25", "stale_per_million"), "{:,.0f}", f"{wl}: CH-BL local tracking, stale/1e6")
    put(f"tr{nm}DCdep", mean(t, "dchoices+naive", "stale_per_million"), "{:,.0f}", f"{wl}: D-Choices primary-only, stale/1e6")
    put(f"tr{nm}ColaVsCH", abs(gain(t, "cola", "memento")), "{:.1f}\\%",
        f"{wl}: absolute difference between CoLA's and CH's DB reads")
    put(f"tr{nm}RhoCola", mean(t, "cola", "max_rho"), "{:.2f}", f"{wl}: CoLA max load")
    put(f"tr{nm}RhoCH", mean(t, "memento", "max_rho"), "{:.2f}", f"{wl}: CH max load")
    put(f"tr{nm}PnnCola", mean(t, "cola", "p99_ms"), "{:.1f}", f"{wl}: CoLA p99 ms")
    put(f"tr{nm}PnnCH", mean(t, "memento", "p99_ms"), "{:.1f}", f"{wl}: CH p99 ms")

xp = os.path.join(RES, "stale_extra.csv")
if os.path.exists(xp):
    x = pd.read_csv(xp)
    x = x[(x.spec == "memento+upd") & x.workload.str.startswith("trace")]
    put("trUpdShare", 100 * x.updates_per_write.max() if len(x) else np.nan, "{:.3f}\\%",
        "largest share of trace writes that updated a cached copy, CH + updates")

# Load sweep (main experiment: 6% writes, 4 proxies): CoLA vs the better of CH and CH-BL.
mp = os.path.join(RES, "main_summary.csv")
if os.path.exists(mp):
    m = pd.read_csv(mp)
    m = m[(m.alpha == 0.99) & (m.read == 0.94) & (m.workload == "zipf")]
    gains = []
    for rate in sorted(m.rate.unique()):
        g = m[m.rate == rate]
        bn = best_coherent(g, "db_rate")[1]
        gains.append(gain(g, "cola", bn, "db_rate") if bn else np.nan)
    v = [x for x in gains if not np.isnan(x)]
    put("loadVsLo", min(v) if v else np.nan, "{:.0f}", "min % CoLA DB requests below the best coherent baseline, 16k-24k")
    put("loadVsHi", max(v) if v else np.nan, "{:.0f}", "max % CoLA DB requests below the best coherent baseline, 16k-24k")
else:
    put("loadVsLo", np.nan, "{:.0f}", "min % CoLA DB requests below the best coherent baseline, 16k-24k")
    put("loadVsHi", np.nan, "{:.0f}", "max % CoLA DB requests below the best coherent baseline, 16k-24k")

# CoLA's cache operations per write (upper bound): one per delete invalidation and at most two per
# in-place update (read of the CAS token plus conditional store).
ex = os.path.join(RES, "stale_extra.csv")
if os.path.exists(ex):
    xx = pd.read_csv(ex)
    kk = ["spec", "workload", "alpha", "rate", "read", "n", "proxies", "event", "rep"]
    cc = core[core.spec == "cola"].merge(xx[kk + ["updates_per_write"]], on=kk)
    put("opsCola", float((cc.invalidations_per_write + 2 * cc.updates_per_write).mean()) if len(cc) else np.nan,
        "{:.1f}", "CoLA cache operations per write, upper bound (deletes + 2 x updates), core")

# Scope of CoLA's advantage over every Zipf configuration (both experiments).
adv, gap = [], []
for frame, col in ((d, "db_reads"), (pd.read_csv(os.path.join(RES, "main_summary.csv")) if os.path.exists(os.path.join(RES, "main_summary.csv")) else d.iloc[0:0], "db_rate")):
    fz = frame[frame.workload == "zipf"]
    for _, g in fz.groupby(["alpha", "rate", "read", "proxies"]):
        if "cola" not in set(g.spec):
            continue
        coh = coherent(g)
        if not len(coh):
            continue
        m = coh.groupby("spec")[[col, "p99_ms"]].mean()
        adv.append(gain(g, "cola", m[col].idxmin(), col))
        gap.append(mean(g, "cola", "p99_ms") - m.p99_ms.min())
put("zipfAdvLo", min(adv) if adv else np.nan, "{:.0f}", "min % CoLA DB reads below the best coherent baseline, all Zipf configurations")
put("zipfAdvHi", max(adv) if adv else np.nan, "{:.0f}", "max % CoLA DB reads below the best coherent baseline, all Zipf configurations")
put("pnnGapMax", max(gap) if gap else np.nan, "{:.0f}", "max p99 ms CoLA above the fastest coherent baseline, all Zipf configurations")

# Real memcached 1.6.46, local machine (8 servers, 2 proxies; coherence only:
# the host was swapping, so latency and DB reads from these runs are not used).
mcp = os.path.join(os.path.dirname(os.path.abspath(RES)), "memcached_local", "smoke_summary.csv")
if os.path.exists(mcp):
    mm = pd.read_csv(mcp)
    put("mcRuns", len(mm), "{:d}", "runs against real memcached")
    put("mcReps", int(mm.groupby(["spec", "rate"]).rep.nunique().min()), "{:d}", "repetitions per configuration, real memcached")
    for sp, nm in (("chbl-e0.25+naive", "Dep"), ("chbl-e0.25", "Local")):
        v = mm[mm.spec == sp].stale_per_million
        put(f"mc{nm}Lo", v.min(), "{:,.0f}", f"min stale/1e6, {sp}, real memcached")
        put(f"mc{nm}Hi", v.max(), "{:,.0f}", f"max stale/1e6, {sp}, real memcached")
    put("mcPerScheme", int(mm.groupby("spec").size().min()), "{:d}", "runs per scheme, real memcached")
    put("mcCohStale", mm[mm.spec.isin(["cola", "memento"])].stale.sum(), "{:,.0f}", "stale reads of CoLA and CH, all real-memcached runs")
    put("mcCohChecked", mm[mm.spec.isin(["cola", "memento"])].checked.sum() / 1e3, "{:,.0f}", "checked reads of CoLA and CH, real memcached, thousands")
    if "unchecked" in mm:
        put("mcUnchecked", mm.unchecked.sum() + mm.malformed.sum(), "{:,.0f}", "unchecked or malformed reads, real memcached")
        put("mcWriteErrors", mm.write_errors.sum(), "{:,.0f}", "failed writes, real memcached")
    put("mcRates", "/".join(f"{r/1000:g}k" for r in sorted(mm.rate.unique())), "{}", "offered loads, real memcached")

# Coverage of the freshness check and run validity, over every run of the campaign.
put("runsAll", len(d), "{:,d}", "runs in the coherence campaign")
put("checkedAll", d.checked.sum() / 1e6, "{:.0f}", "checked reads, all runs, millions")
put("uncheckedAll", d.unchecked.sum() + d.malformed.sum(), "{:,.0f}", "reads not checked or malformed, all runs")
put("writeErrorsAll", d.write_errors.sum(), "{:,.0f}", "writes reported failed, all runs")
put("lowRuns", int(d.low.sum()), "{:d}", "runs that served under 95% of the offered load")
coh_all = d[d.spec.str.match(BY_DESIGN) | d.spec.isin(["cola", "pegasus", "pegasus+upd"])]
put("checkedCoh", coh_all.checked.sum() / 1e6, "{:.0f}", "checked reads of CoLA, its ablations and coherent-by-design baselines, millions")
put("staleCoh", coh_all.stale.sum(), "{:,.0f}", "stale reads of CoLA, its ablations and coherent-by-design baselines")
put("checkedCola", d[d.spec == "cola"].checked.sum() / 1e6, "{:.1f}", "checked reads of CoLA, all runs, millions")
put("staleCola", d[d.spec == "cola"].stale.sum(), "{:,.0f}", "stale reads of CoLA, all runs")
cc = core[core.spec == "cola"].checked.sum()
put("checkedColaCore", cc / 1e6, "{:.1f}", "checked reads of CoLA in the core configuration, millions")
put("boundColaCore", 3e6 / cc if cc else np.nan, "{:.1f}", "rule-of-three 95% upper bound on CoLA's stale reads per million, core")
st = d[d.spec.isin(["dchoices", "chbl-e0.25"])].groupby(["spec", "alpha", "rate", "read", "proxies", "workload"]).stale.sum()
put("staleDCtrackAll", st.xs("dchoices").sum() if "dchoices" in st.index.get_level_values(0) else np.nan, "{:,.0f}",
    "stale reads of D-Choices with tracking, all runs")

# Overhead in the core configuration (CPU in cores summed over the four proxies).
for sp, nm in (("cola", "Cola"), ("memento", "CH"), ("memento+shed", "CHshed"), ("chbl-e0.25+coh", "CHBLwhole")):
    put(f"opsReq{nm}", mean(core, sp, "cache_ops_per_request"), "{:.2f}", f"cache operations per request, core, {sp}")
    put(f"cpuProxy{nm}", mean(core, sp, "proxy_cpu"), "{:.1f}", f"proxy CPU cores (4 proxies), core, {sp}")
    put(f"netProxy{nm}", mean(core, sp, "proxy_net_mbps"), "{:.1f}", f"proxy network MB/s, core, {sp}")
put("cpuCtl", mean(core, "cola", "ctl_cpu"), "{:.2f}", "controller CPU cores, core, CoLA")
for sp, nm in (("cola", "Cola"), ("memento", "CH"), ("memento+upd", "Upd")):
    put(f"rssProxy{nm}", mean(core, sp, "proxy_rss_mb"), "{:,.0f}", f"proxy resident memory MB (sum of 4), core, {sp}")
    put(f"netProxy{nm}", mean(core, sp, "proxy_net_mbps"), "{:.1f}", f"proxy network MB/s, core, {sp}")
put("pnnColaVsUpdPct", 100 * (mean(core, "cola", "p99_ms") / mean(core, "memento+upd", "p99_ms") - 1), "{:.0f}\\%",
    "relative p99 change of CoLA over CH with in-place updates, core")
put("netCtlNoShed", mean(core, "pegasus+upd", "ctl_net_mbps"), "{:.1f}", "controller network MB/s, core, hot set without shedding")
put("netCtl", mean(core, "cola", "ctl_net_mbps"), "{:.1f}", "controller network MB/s, core, CoLA")
put("opsReqColaPct", 100 * (mean(core, "cola", "cache_ops_per_request") / mean(core, "memento", "cache_ops_per_request") - 1),
    "{:.0f}\\%", "extra cache operations per request, CoLA over CH, core")
put("cpuProxyColaPct", 100 * (mean(core, "cola", "proxy_cpu") / mean(core, "memento", "proxy_cpu") - 1),
    "{:.0f}\\%", "extra proxy CPU, CoLA over CH, core")

# Per-operation server time on real memcached (scripts: cmd/mccal).
cal = os.path.join(os.path.dirname(os.path.abspath(RES)), "calibration", "mccal_local.json")
if os.path.exists(cal):
    import json
    ops = {r["op"]: r["service_us"] for r in json.load(open(cal))["results"]}
    single = [v for k, v in ops.items() if k != "cas_update"]
    put("calLo", min(single), "{:.1f}", "real memcached: lowest server time of a single operation, us")
    put("calHi", max(single), "{:.1f}", "real memcached: highest server time of a single operation, us")
    put("calDelAbsent", ops.get("delete_absent", np.nan), "{:.1f}", "real memcached: delete of an absent key, us")
    put("calCAS", ops.get("cas_update", np.nan), "{:.1f}", "real memcached: version-guarded update (get + CAS store), us")

# Layer 1 (CH with in-place updates of the hot keys, no replication) against
# CoLA (layer 2 adds replication and shedding), emulated tier.
pu, hu = paired(core, "cola", "memento+upd")
put("colaVsUpd", pu, "{:.0f}\\%", "CoLA DB reads below CH with in-place updates, core (paired mean)")
put("colaVsUpdCI", hu, "{:.0f}", "95% half-width, CoLA vs CH with in-place updates, core")
pu2, hu2 = paired(core, "memento+upd", "memento+shed")
put("updVsCHshed", pu2, "{:.0f}\\%", "CH with in-place updates: DB reads below CH with shedding, core")
put("updVsCHshedCI", hu2, "{:.0f}", "95% half-width, CH with in-place updates vs CH with shedding, core")
for sp, nm in (("memento+upd", "Upd"),):
    put(f"db{nm}", mean(core, sp, "db_reads"), "{:,.0f}", f"DB reads/s, core, {sp}")
    put(f"pnn{nm}", mean(core, sp, "p99_ms"), "{:.0f}", f"p99 ms, core, {sp}")
    put(f"to{nm}", 100 * mean(core, sp, "timeout_share"), "{:.1f}\\%", f"cache timeouts per read, core, {sp}")
put("toCola", 100 * mean(core, "cola", "timeout_share"), "{:.1f}\\%", "cache timeouts per read, core, cola")
gains, to_u, to_c = [], [], []
zz = d[(d.workload == "zipf") & (d.alpha == 0.99) & (d.proxies == 4)]
for _, g in zz.groupby(["rate", "read"]):
    if {"cola", "memento+upd"} <= set(g.spec):
        gains.append(paired(g, "cola", "memento+upd")[0])
        to_u.append(100 * mean(g, "memento+upd", "timeout_share"))
        to_c.append(100 * mean(g, "cola", "timeout_share"))
for nm, v in (("colaVsUpd", gains), ("toUpd", to_u), ("toCola", to_c)):
    v = [x for x in v if not np.isnan(x)]
    put(nm + "Lo", min(v) if v else np.nan, "{:.0f}" if nm == "colaVsUpd" else "{:.1f}", f"min over alpha 0.99 configurations: {nm}")
    put(nm + "Hi", max(v) if v else np.nan, "{:.0f}" if nm == "colaVsUpd" else "{:.1f}", f"max over alpha 0.99 configurations: {nm}")
for rd, word in ((0.99, "One"), (0.95, "Five"), (0.9, "Ten"), (0.8, "Twenty")):
    g = zz[(zz.rate == 20000) & (zz.read == rd)]
    put(f"replVsUpd{word}", paired(g, "pegasus+upd", "memento+upd")[0], "{:.0f}",
        f"% DB reads of CoLA without shedding below CH with in-place updates, {word} % writes")
for frame, tag in ((sat, "Sat"), (z24, "Load")):
    put(f"to{tag}Upd", 100 * mean(frame, "memento+upd", "timeout_share"), "{:.1f}\\%", f"timeouts, {tag}, memento+upd")
    put(f"db{tag}Upd", mean(frame, "memento+upd", "db_reads"), "{:,.0f}", f"DB reads/s, {tag}, memento+upd")
    put(f"pnn{tag}Upd", mean(frame, "memento+upd", "p99_ms"), "{:.0f}", f"p99 ms, {tag}, memento+upd")
    put(f"pnn{tag}Cola", mean(frame, "cola", "p99_ms"), "{:.0f}", f"p99 ms, {tag}, cola")
    pv, ph = paired(frame, "cola", "memento+upd")
    put(f"colaVsUpd{tag}", pv, "{:.0f}", f"% CoLA DB reads below CH with in-place updates, {tag}")
    put(f"colaVsUpd{tag}CI", ph, "{:.0f}", f"95% half-width, {tag}")

# CoLA against CH with in-place updates and shedding (no replication): what
# replication adds on top of the two simple parts.
us_g, us_lo_cfg = [], []
for (rate, rd), g in zz.groupby(["rate", "read"]):
    if {"cola", "memento+upd+shed"} <= set(g.spec):
        us_g.append(paired(g, "cola", "memento+upd+shed")[0])
v = [x for x in us_g if not np.isnan(x)]
put("colaVsUSLo", min(v) if v else np.nan, "{:.0f}", "min % CoLA below CH with updates and shedding, alpha 0.99 configurations")
put("colaVsUSHi", max(v) if v else np.nan, "{:.0f}", "max % CoLA below CH with updates and shedding, alpha 0.99 configurations")
pv, ph = paired(core, "cola", "memento+upd+shed")
put("colaVsUS", pv, "{:.0f}", "% CoLA below CH with updates and shedding, core (paired mean)")
put("colaVsUSCI", ph, "{:.0f}", "95% half-width, CoLA vs CH with updates and shedding, core")
pv, ph = paired(sat, "cola", "memento+upd+shed")
put("colaVsUSSat", pv, "{:.0f}", "% CoLA below CH with updates and shedding, alpha 1.2")
put("colaVsUSSatCI", ph, "{:.0f}", "95% half-width, alpha 1.2")
pv, ph = paired(core, "memento+upd+shed", "memento+upd")
put("usVsUpd", pv, "{:.0f}", "% CH with updates and shedding below CH with updates, core")
put("usVsUpdCI", ph, "{:.0f}", "95% half-width")
for sp, nm in (("memento+upd+shed", "US"),):
    put(f"db{nm}", mean(core, sp, "db_reads"), "{:,.0f}", f"DB reads/s, core, {sp}")
    put(f"pnn{nm}", mean(core, sp, "p99_ms"), "{:.0f}", f"p99 ms, core, {sp}")
    put(f"to{nm}", 100 * mean(core, sp, "timeout_share"), "{:.1f}\\%", f"timeouts, core, {sp}")
    put(f"toSat{nm}", 100 * mean(sat, sp, "timeout_share"), "{:.1f}\\%", f"timeouts, alpha 1.2, {sp}")
    put(f"pnnSat{nm}", mean(sat, sp, "p99_ms"), "{:.0f}", f"p99 ms, alpha 1.2, {sp}")
gaps = []
for (rate, rd), g in zz.groupby(["rate", "read"]):
    if {"cola", "memento+upd+shed"} <= set(g.spec):
        gaps.append(mean(g, "cola", "p99_ms") - mean(g, "memento+upd+shed", "p99_ms"))
put("pnnGapUSLo", min(gaps) if gaps else np.nan, "{:.0f}", "min p99 ms CoLA above CH with updates and shedding")
put("pnnGapUSHi", max(gaps) if gaps else np.nan, "{:.0f}", "max p99 ms CoLA above CH with updates and shedding")
mm = os.path.join(RES, "main_summary.csv")
if os.path.exists(mm):
    m3 = pd.read_csv(mm)
    m3 = m3[(m3.alpha == 0.99) & (m3.read == 0.94)]
    lv = [paired(g, "cola", "memento+upd+shed", "db_rate")[0] for _, g in m3.groupby("rate")]
    lv = [x for x in lv if not np.isnan(x)]
    put("loadVsUSLo", min(lv) if lv else np.nan, "{:.0f}", "min % CoLA DB requests below CH with updates and shedding, load sweep")
    put("loadVsUSHi", max(lv) if lv else np.nan, "{:.0f}", "max % CoLA DB requests below CH with updates and shedding, load sweep")
put("repsUpd", int(core[core.spec == "memento+upd"].rep.nunique()), "{:d}", "runs of CH with in-place updates, core")
# The configuration with the largest gain of CoLA over CH + updates + shedding, with its interval.
best = None
for (rate, rd), g in zz.groupby(["rate", "read"]):
    if {"cola", "memento+upd+shed"} <= set(g.spec):
        v, h = paired(g, "cola", "memento+upd+shed")
        if best is None or v > best[0]:
            best = (v, h, rate, rd)
if best:
    put("colaVsUSMaxCI", best[1], "{:.0f}", "95% half-width of the largest CoLA gain over CH + updates + shedding")
    macros["colaVsUSMaxWhere"] = (f"{round((1 - best[3]) * 100)}\\% writes" if best[2] == 20000 else f"{best[2] / 1000:g}k requests/s")
    notes["colaVsUSMaxWhere"] = "configuration of the largest CoLA gain over CH + updates + shedding"
# Share of CoLA's reduction (from CH) that CH + updates + shedding already achieves, core.
ch, us_, co = (mean(core, sp, "db_reads") for sp in ("memento", "memento+upd+shed", "cola"))
put("usShareOfCola", 100 * (ch - us_) / (ch - co), "{:.0f}\\%", "share of CoLA's DB-read reduction from CH achieved by CH + updates + shedding, core")
put("pnnColaVsUSPct", 100 * (mean(core, "cola", "p99_ms") / mean(core, "memento+upd+shed", "p99_ms") - 1), "{:.0f}\\%",
    "relative p99 increase of CoLA over CH + updates + shedding, core")
for sp, nm in (("memento+upd+shed", "US"),):
    put(f"cpuProxy{nm}", mean(core, sp, "proxy_cpu"), "{:.1f}", f"proxy CPU cores, core, {sp}")
    put(f"rssProxy{nm}", mean(core, sp, "proxy_rss_mb"), "{:,.0f}", f"proxy memory MB, core, {sp}")
    put(f"netProxy{nm}", mean(core, sp, "proxy_net_mbps"), "{:.1f}", f"proxy network MB/s, core, {sp}")
    put(f"opsReq{nm}", mean(core, sp, "cache_ops_per_request"), "{:.2f}", f"cache ops per request, core, {sp}")

# Real memcached on the cluster (results/paper_mc): costs without server overload.
mcd = RES if os.path.exists(os.path.join(RES, "mc_summary.csv")) else os.path.join(os.path.dirname(os.path.abspath(RES)), "paper_mc")
if os.path.exists(os.path.join(mcd, "mc_summary.csv")):
    m = pd.read_csv(os.path.join(mcd, "mc_summary.csv"))
    m["low"] = m.throughput < 0.95 * m.rate
    put("mccRuns", len(m), "{:d}", "runs on real memcached (cluster)")
    put("mccLow", int(m.low.sum()), "{:d}", "real-memcached runs below 95% of offered load")
    put("mccWriteErrors", m.write_errors.sum(), "{:,.0f}", "failed writes, real memcached (cluster)")
    cm = m[m.spec.str.match(BY_DESIGN) | m.spec.isin(["cola", "pegasus+upd"])]
    put("mccCheckedCoh", cm.checked.sum() / 1e6, "{:.0f}", "checked reads of coherent schemes on real memcached, millions")
    put("mccStaleCoh", cm.stale.sum(), "{:,.0f}", "stale reads of coherent schemes on real memcached")
    put("mccRhoMax", m.max_rho.max(), "{:.2f}", "largest server load / capacity on real memcached")
    m99 = m[m.alpha == 0.99]
    put("mccStaleCHBL", 100 * m99[m99.spec == "chbl-e0.25+naive"].stale.sum() / m99[m99.spec == "chbl-e0.25+naive"].checked.sum(),
        "{:.1f}\\%", "CH-BL primary-only stale share, real memcached, alpha 0.99")
    put("mccStaleTrack", m99[m99.spec == "chbl-e0.25"].stale_per_million.mean(), "{:,.0f}",
        "CH-BL per-proxy tracking stale per million, real memcached, alpha 0.99 (mean over write ratios)")
    m12 = m[m.alpha == 1.2]
    put("mccStaleCHBLsat", 100 * m12[m12.spec == "chbl-e0.25+naive"].stale.sum() / max(1, m12[m12.spec == "chbl-e0.25+naive"].checked.sum()),
        "{:.0f}\\%", "CH-BL primary-only stale share, real memcached, alpha 1.2")
    upd_ch, cola_upd, p_cola, p_upd, p_ch = {}, [], [], [], []
    for (a, r), g in m.groupby(["alpha", "read"]):
        key = "Sat" if a == 1.2 else {0.99: "One", 0.95: "Five", 0.9: "Ten", 0.8: "Twenty"}[r]
        upd_ch[key] = paired(g, "memento+upd", "memento")[0]
        v, h = paired(g, "cola", "memento+upd")
        put(f"mccColaVsUpd{key}", v, "{:.1f}", f"real memcached: % CoLA DB reads below CH with in-place updates ({key})")
        put(f"mccColaVsUpd{key}CI", h, "{:.1f}", f"real memcached: 95% half-width ({key})")
        if a == 0.99:
            cola_upd.append(v)
        else:
            put("mccColaMoreSat", -v, "{:.1f}", "real memcached alpha 1.2: % more DB reads of CoLA than CH with updates")
        p_cola.append(mean(g, "cola", "p99_ms")); p_upd.append(mean(g, "memento+upd", "p99_ms")); p_ch.append(mean(g, "memento", "p99_ms"))
        put(f"mccUpdVsCH{key}", upd_ch[key], "{:.0f}", f"real memcached: % CH with in-place updates below CH ({key})")
    rows = []
    for (a, r), g in sorted(m.groupby(["alpha", "read"]), key=lambda x: (x[0][0], -x[0][1])):
        lab = (f"{round((1 - r) * 100)}\\%" if a == 0.99 else "$\\alpha{=}1.2$")
        uv, uh = paired(g, "memento+upd", "memento")
        wv, wh = paired(g, "memento+upd", "memento+wait")
        cv, ch_ = paired(g, "cola", "memento+upd")
        fmt = lambda v, h: "--" if np.isnan(v) else (f"{v:.0f} $\\pm$ {h:.0f}" if h >= 0.95 else f"{v:.1f} $\\pm$ {h:.1f}")
        fmt1 = lambda v, h: "--" if np.isnan(v) else f"{(0.0 if abs(v) < 0.05 else v):.1f} $\\pm$ {h:.1f}"
        rows.append(" & ".join([lab, f"{mean(g, 'memento', 'db_reads'):,.0f}", f"{mean(g, 'memento+wait', 'db_reads'):,.0f}",
                                f"{mean(g, 'memento+upd', 'db_reads'):,.0f}", fmt(uv, uh), fmt(wv, wh), fmt1(cv, ch_),
                                f"{mean(g, 'memento', 'p99_ms'):.1f}", f"{mean(g, 'memento+wait', 'p99_ms'):.1f}",
                                f"{mean(g, 'memento+upd', 'p99_ms'):.1f}", f"{mean(g, 'cola', 'p99_ms'):.1f}"]) + " \\\\")
    os.makedirs(os.path.join(OUT, "eval", "tex"), exist_ok=True)
    with open(os.path.join(OUT, "eval", "tex", "mc_body.tex"), "w") as fh:
        fh.write("% Generated by coh_numbers.py -- do not edit.\n\\newcommand{\\mcrows}{%\n" + "\n".join(rows) + "}\n")
    put("mccColaVsUpdLo", min(cola_upd), "{:.1f}", "real memcached alpha 0.99: min % CoLA below CH with updates")
    if "memento+wait" in set(m.spec):
        for (a, r), g in m.groupby(["alpha", "read"]):
            key = "Sat" if a == 1.2 else {0.99: "One", 0.95: "Five", 0.9: "Ten", 0.8: "Twenty"}[r]
            v, h = paired(g, "memento+upd", "memento+wait")
            put(f"mccUpdVsWait{key}", v, "{:.1f}" if v < 10 else "{:.0f}",
                f"real memcached: % CH with updates below CH with lease waiting ({key})")
            put(f"mccUpdVsWait{key}CI", h, "{:.1f}", f"95% half-width ({key})")
            put(f"mccWaitVsCH{key}", paired(g, "memento+wait", "memento")[0], "{:.0f}", f"real memcached: % CH with waiting below CH ({key})")
        ten = m[(m.alpha == 0.99) & (m.read == 0.9)]
        sat = m[m.alpha == 1.2]
        for nm, g in (("Ten", ten), ("Sat", sat)):
            put(f"mccPnnWait{nm}", mean(g, "memento+wait", "p99_ms"), "{:.1f}", f"real memcached: p99 ms CH with waiting ({nm})")
            put(f"mccPnnUpd{nm}", mean(g, "memento+upd", "p99_ms"), "{:.1f}", f"real memcached: p99 ms CH with updates ({nm})")
    # Emulated tier: lease waiting in plain CH.
    zw = d[(d.workload == "zipf") & (d.proxies == 4)]
    wd, wp = [], []
    for _, g in zw.groupby(["alpha", "read", "rate"]):
        if "memento+wait" in set(g.spec):
            wd.append(-paired(g, "memento+wait", "memento")[0])
            wp.append(mean(g, "memento+wait", "p99_ms") / mean(g, "memento", "p99_ms"))
    put("emuWaitMoreLo", min(wd) if wd else np.nan, "{:.0f}", "emulated: min % more DB reads of CH with waiting than CH")
    put("emuWaitMoreHi", max(wd) if wd else np.nan, "{:.0f}", "emulated: max % more DB reads of CH with waiting than CH")
    put("emuWaitPnnLo", min(wp) if wp else np.nan, "{:.1f}", "emulated: min p99 ratio CH with waiting / CH")
    put("emuWaitPnnHi", max(wp) if wp else np.nan, "{:.1f}", "emulated: max p99 ratio CH with waiting / CH")
    put("mccColaVsUpdHi", max(cola_upd), "{:.1f}", "real memcached alpha 0.99: max % CoLA below CH with updates")
    for nm, v in (("Cola", p_cola), ("Upd", p_upd), ("CH", p_ch)):
        put(f"mccPnn{nm}Lo", min(v), "{:.1f}", f"real memcached: min p99 ms, {nm}")
        put(f"mccPnn{nm}Hi", max(v), "{:.1f}", f"real memcached: max p99 ms, {nm}")
    g = m[(m.alpha == 0.99) & (m.read == 0.9)]
    put("mccGiveupCH", mean(g, "memento", "lease_giveup_per_s"), "{:,.0f}", "real memcached: lease give-ups/s, CH, 10% writes")
    put("mccGiveupUpd", mean(g, "memento+upd", "lease_giveup_per_s"), "{:,.1f}", "real memcached: lease give-ups/s, CH with updates, 10% writes")
    put("mccPnnShed", mean(g, "memento+shed", "p99_ms"), "{:.1f}", "real memcached: p99 ms, CH with shedding, 10% writes")
    pus = [mean(gg, "memento+upd+shed", "p99_ms") for _, gg in m.groupby(["alpha", "read"])]
    put("mccPnnUSLo", min(pus), "{:.1f}", "real memcached: min p99 ms, CH with updates and shedding")
    put("mccPnnUSHi", max(pus), "{:.1f}", "real memcached: max p99 ms, CH with updates and shedding")
    put("mccPnnCHten", mean(g, "memento", "p99_ms"), "{:.1f}", "real memcached: p99 ms, CH, 10% writes")
    cal = os.path.join(mcd, "mccal_cluster.json")
    if os.path.exists(cal):
        import json
        ops = {r["op"]: r["service_us"] for r in json.load(open(cal))}
        single = [v for k, v in ops.items() if k != "cas_update"]
        put("calcLo", min(single), "{:.0f}", "cluster memcached: lowest single-operation server time, us")
        put("calcHi", max(single), "{:.0f}", "cluster memcached: highest single-operation server time, us")
        put("calcCAS", ops["cas_update"], "{:.0f}", "cluster memcached: version-guarded update, us")
if os.path.exists(os.path.join(mcd, "dbver_summary.csv")):
    dv = pd.read_csv(os.path.join(mcd, "dbver_summary.csv"))
    put("dbverStale", dv.stale.sum(), "{:,.0f}", "stale reads with store-assigned versions")
    put("dbverCola", mean(dv, "cola", "db_reads"), "{:,.0f}", "CoLA DB reads/s with store-assigned versions, core")
    put("dbverRuns", len(dv), "{:d}", "runs with store-assigned versions")

# Repetitions.
reps = d.groupby(["spec", "workload", "alpha", "rate", "read", "proxies"]).rep.nunique()
put("repsMin", reps.min() if len(reps) else np.nan, "{:d}", "min repetitions per configuration")
put("repsMax", reps.max() if len(reps) else np.nan, "{:d}", "max repetitions per configuration")

os.makedirs(os.path.join(OUT, "eval"), exist_ok=True)
with open(os.path.join(OUT, "eval", "numbers.tex"), "w") as fh:
    fh.write("% Generated by chash/scripts/coh_numbers.py -- do not edit.\n")
    for k, v in macros.items():
        fh.write(f"\\newcommand{{\\num{k}}}{{{v}\\xspace}}\n")
with open(os.path.join(OUT, "eval", "numbers.md"), "w") as fh:
    fh.write("| macro | value | meaning |\n|---|---|---|\n")
    for k, v in macros.items():
        fh.write(f"| `\\num{k}` | {v.replace(chr(92) + '%', '%')} | {notes[k]} |\n")
missing = [k for k, v in macros.items() if v == "??"]
print(f"{len(macros)} numbers written" + (f"; missing: {', '.join(missing)}" if missing else ""))
