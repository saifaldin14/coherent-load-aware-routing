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
RES = sys.argv[1] if len(sys.argv) > 1 else "results/paper"
OUT = sys.argv[2] if len(sys.argv) > 2 else "../paper"


def load():
    d = pd.read_csv(os.path.join(RES, "stale_summary.csv"))
    e = os.path.join(RES, "stale_extra.csv")
    if os.path.exists(e):
        x = pd.read_csv(e)
        keys = ["spec", "workload", "alpha", "rate", "read", "n", "proxies", "event", "rep"]
        d = d.merge(x[keys + ["spread_share"]], on=keys, how="left")
    d["stale_pct"] = 100 * d.stale / d.checked.clip(lower=1)
    return d


d = load()
z = d[(d.workload == "zipf") & (d.alpha == 0.99) & (d.rate == 20000)]
core = z[(z.read == 0.9) & (z.proxies == 4)]
macros = {}
notes = {}


BASELINES = r"^(memento|memento\+shed|chbl-e0\.25|chbl-e0\.25\+coh\d*|dchoices|dchoices\+coh\d*|pkg|pkg\+coh\d*)$"


def mean(frame, spec, col):
    v = frame[frame.spec == spec][col]
    return float(v.mean()) if len(v) else np.nan


def put(name, value, fmt, note):
    macros[name] = "??" if value is None or (isinstance(value, float) and np.isnan(value)) else fmt.format(value)
    notes[name] = note


def lower(a, b):
    """Percent by which a is below b."""
    return 100 * (1 - a / b) if b and not np.isnan(a) and not np.isnan(b) else np.nan


# Staleness of deployed routers (core: 4 proxies, 10% writes).
put("staleCHBL", mean(core, "chbl-e0.25+naive", "stale_pct"), "{:.1f}\\%", "CH-BL as deployed, stale % of reads, core")
put("staleDC", mean(core, "dchoices+naive", "stale_pct"), "{:.0f}\\%", "D-Choices as deployed, stale %, core")
put("stalePKG", mean(core, "pkg+naive", "stale_pct"), "{:.0f}\\%", "PKG as deployed, stale %, core")
one = z[(z.read == 0.9) & (z.proxies == 1)]
put("staleCHBLone", mean(one, "chbl-e0.25+naive", "stale_pct"), "{:.0f}\\%", "CH-BL as deployed, 1 proxy")
put("staleDCone", mean(one, "dchoices+naive", "stale_pct"), "{:.0f}\\%", "D-Choices as deployed, 1 proxy")
for n, nm in ((4, "Four"), (8, "Eight")):
    g = z[(z.read == 0.9) & (z.proxies == n)]
    put(f"staleLocal{nm}", mean(g, "chbl-e0.25", "stale_per_million"), "{:,.0f}",
        f"CH-BL local tracking, stale per million, {n} proxies")
sat = d[(d.workload == "zipf") & (d.alpha == 1.2) & (d.proxies == 4) & (d.read == 0.9)]
put("staleCHBLsat", mean(sat, "chbl-e0.25+naive", "stale_pct"), "{:.0f}\\%", "CH-BL as deployed, alpha 1.2")
put("staleDCsat", mean(sat, "dchoices+naive", "stale_pct"), "{:.0f}\\%", "D-Choices as deployed, alpha 1.2")

# Database reads, core.
for sp, nm in (("cola", "Cola"), ("memento", "CH"), ("chbl-e0.25", "CHBL"), ("chbl-e0.25+naive", "CHBLdep"),
               ("chbl-e0.25+coh", "CHBLwhole"), ("memento+shed", "CHshed"), ("chbl-e0.25+shed", "CHBLshed")):
    put(f"db{nm}", mean(core, sp, "db_reads"), "{:,.0f}", f"DB reads/s, core, {sp}")
    put(f"pnn{nm}", mean(core, sp, "p99_ms"), "{:.0f}", f"p99 ms, core, {sp}")
put("colaVsCH", lower(mean(core, "cola", "db_reads"), mean(core, "memento", "db_reads")), "{:.0f}\\%",
    "CoLA DB reads below CH, core")
put("colaVsCHBL", lower(mean(core, "cola", "db_reads"), mean(core, "chbl-e0.25", "db_reads")), "{:.0f}\\%",
    "CoLA DB reads below CH-BL local tracking, core")


def coherent(frame):
    """Baselines from the paper that served no stale read in this configuration."""
    b = frame[frame.spec.str.match(BASELINES)]
    st = b.groupby("spec").stale.sum()
    return b[b.spec.isin(st[st == 0].index)]


def best_coherent(frame, col="db_reads"):
    c = coherent(frame)
    if not len(c):
        return np.nan, ""
    m = c.groupby("spec")[col].mean()
    return float(m.min()), m.idxmin()


bc, bcn = best_coherent(core)
put("dbBestCoh", bc, "{:,.0f}", f"DB reads/s of the best coherent baseline, core ({bcn})")
put("colaVsBestCoh", lower(mean(core, "cola", "db_reads"), bc), "{:.0f}\\%",
    "CoLA DB reads below the best coherent baseline, core")
pm = coherent(core).groupby("spec").p99_ms.mean()
put("pnnMinCoh", pm.min() if len(pm) else np.nan, "{:.0f}", f"lowest p99 ms among coherent baselines, core ({pm.idxmin() if len(pm) else ''})")
put("pnnCoreGap", mean(core, "cola", "p99_ms") - pm.min() if len(pm) else np.nan, "{:.0f}",
    "p99 ms CoLA pays over the fastest coherent baseline, core")
for sp, nm in (("pegasus", "Del"), ("pegasus+upd", "Upd")):
    put(f"dbAbl{nm}", mean(core, sp, "db_reads"), "{:,.0f}", f"DB reads/s, core, {sp} (no shedding)")
    put(f"pnnAbl{nm}", mean(core, sp, "p99_ms"), "{:.0f}", f"p99 ms, core, {sp} (no shedding)")
for sp, nm in (("cola", "Cola"), ("memento", "CH"), ("chbl-e0.25+coh", "CHBLwhole")):
    put(f"rho{nm}", mean(core, sp, "max_rho"), "{:.2f}", f"max server load / capacity, core, {sp}")
    put(f"hit{nm}", mean(core, sp, "hit"), "{:.2f}", f"hit ratio, core, {sp}")

# Write-ratio sweep: CoLA vs CH and CH-BL (4 proxies, 20k).
w = z[z.proxies == 4]
vs_ch, vs_chbl, vs_coh = [], [], []
for rd in sorted(w.read.unique()):
    g = w[w.read == rd]
    c = mean(g, "cola", "db_reads")
    vs_ch.append(lower(c, mean(g, "memento", "db_reads")))
    vs_chbl.append(lower(c, mean(g, "chbl-e0.25", "db_reads")))
    vs_coh.append(lower(c, best_coherent(g)[0]))
for nm, vals in (("CH", vs_ch), ("CHBL", vs_chbl), ("Coh", vs_coh)):
    v = [x for x in vals if not np.isnan(x)]
    put(f"writesVs{nm}Lo", min(v) if v else np.nan, "{:.0f}", f"min % CoLA below {nm} across write ratios")
    put(f"writesVs{nm}Hi", max(v) if v else np.nan, "{:.0f}", f"max % CoLA below {nm} across write ratios")

# Saturation (alpha 1.2, 20k; and alpha 0.99, 24k).
z24 = d[(d.workload == "zipf") & (d.alpha == 0.99) & (d.rate == 24000) & (d.proxies == 4) & (d.read == 0.9)]
for frame, tag in ((sat, "Sat"), (z24, "Load")):
    for sp, nm in (("cola", "Cola"), ("memento", "CH"), ("chbl-e0.25", "CHBL"), ("pegasus+upd", "NoShed"),
                   ("memento+shed", "CHshed"), ("chbl-e0.25+shed", "CHBLshed")):
        put(f"to{tag}{nm}", 100 * mean(frame, sp, "timeout_share"), "{:.1f}\\%", f"timeouts, {tag}, {sp}")
        put(f"rho{tag}{nm}", mean(frame, sp, "max_rho"), "{:.2f}", f"max load, {tag}, {sp}")
        put(f"db{tag}{nm}", mean(frame, sp, "db_reads"), "{:,.0f}", f"DB reads/s, {tag}, {sp}")

# Model check (as deployed, Zipf).
if "spread_share" in d:
    m = d[d.spec.isin(["chbl-e0.25+naive", "dchoices+naive"]) & (d.workload == "zipf") & d.spread_share.notna()]
    r = (m.stale / m.checked.clip(lower=1)) / m.spread_share
    r = r.groupby([m.spec, m.alpha, m.rate, m.read, m.proxies]).mean()
    put("modelLo", r.min() if len(r) else np.nan, "{:.2f}", "min measured/predicted stale share, Zipf")
    put("modelHi", r.max() if len(r) else np.nan, "{:.2f}", "max measured/predicted stale share, Zipf")

# Twitter traces (4 proxies).
for wl, nm in (("trace:c34", "Rd"), ("trace:c7", "Wr")):
    t = d[(d.workload == wl) & (d.proxies == 4)]
    put(f"tr{nm}CHBLdep", mean(t, "chbl-e0.25+naive", "stale_per_million"), "{:,.0f}", f"{wl}: CH-BL as deployed, stale/1e6")
    put(f"tr{nm}CHBL", mean(t, "chbl-e0.25", "stale_per_million"), "{:,.0f}", f"{wl}: CH-BL local tracking, stale/1e6")
    put(f"tr{nm}DCdep", mean(t, "dchoices+naive", "stale_per_million"), "{:,.0f}", f"{wl}: D-Choices as deployed, stale/1e6")
    put(f"tr{nm}ColaVsCH", abs(lower(mean(t, "cola", "db_reads"), mean(t, "memento", "db_reads"))), "{:.1f}\\%",
        f"{wl}: absolute difference between CoLA's and CH's DB reads")
    put(f"tr{nm}RhoCola", mean(t, "cola", "max_rho"), "{:.2f}", f"{wl}: CoLA max load")
    put(f"tr{nm}RhoCH", mean(t, "memento", "max_rho"), "{:.2f}", f"{wl}: CH max load")

# Load sweep (main experiment: 6% writes, 4 proxies): CoLA vs the better of CH and CH-BL.
mp = os.path.join(RES, "main_summary.csv")
if os.path.exists(mp):
    m = pd.read_csv(mp)
    m = m[(m.alpha == 0.99) & (m.read == 0.94) & (m.workload == "zipf")]
    gains = []
    for rate in sorted(m.rate.unique()):
        g = m[m.rate == rate]
        gains.append(lower(mean(g, "cola", "db_rate"), best_coherent(g, "db_rate")[0]))
    v = [x for x in gains if not np.isnan(x)]
    put("loadVsLo", min(v) if v else np.nan, "{:.0f}", "min % CoLA DB requests below the best coherent baseline, 16k-24k")
    put("loadVsHi", max(v) if v else np.nan, "{:.0f}", "max % CoLA DB requests below the best coherent baseline, 16k-24k")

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
        adv.append(lower(mean(g, "cola", col), m[col].min()))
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
    put("mcRates", "/".join(f"{r/1000:g}k" for r in sorted(mm.rate.unique())), "{}", "offered loads, real memcached")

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
