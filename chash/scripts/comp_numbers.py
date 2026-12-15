#!/usr/bin/env python3
"""LaTeX macros for every number Part I (the comparison of key-to-server
mappings) quotes from experiments.

Usage: python3 scripts/comp_numbers.py <results dir> <paper dir>
Reads the aggregates written by scripts/analyze.py (results/agg_*.csv) and
writes <paper>/eval/numbers_comp.tex and numbers_comp.md. A value that cannot
be computed is written as "??" so it is visible in the PDF.
"""
import heapq
import os
import sys

import numpy as np
import pandas as pd

RES = sys.argv[1] if len(sys.argv) > 1 else "results"
OUT = sys.argv[2] if len(sys.argv) > 2 else "../paper"
macros, notes = {}, {}

# Whole-key schemes in their deployed configurations (ring with Envoy's
# default 100 virtual nodes); load-aware schemes are reported separately.
WHOLE = ["modulo", "ring-v100", "hrw", "maglev", "anchor", "dx", "memento", "memento-binomial",
         "memento-jumpback", "lrh-c4"]
WHOLE_LIVE = ["modulo", "ring-v100", "hrw", "maglev", "anchor-a64", "dx-a64", "memento", "lrh-c4"]
CONSISTENT_LIVE = [s for s in WHOLE_LIVE if s != "modulo"] + ["chbl-e0.25", "rjch-e0.25"]


def put(name, value, fmt, note):
    bad = value is None or (isinstance(value, float) and np.isnan(value))
    macros[name] = "??" if bad else fmt.format(value)
    notes[name] = note


def rng(name, vals, fmt, note):
    v = [float(x) for x in vals if not np.isnan(x)]
    put(name + "Lo", min(v) if v else np.nan, fmt, "min " + note)
    put(name + "Hi", max(v) if v else np.nan, fmt, "max " + note)


def zipf_pmf(n, a):
    p = 1.0 / np.arange(1, n + 1) ** a
    return p / p.sum()


def lpt(n_servers, alpha, nkeys=100000):
    heap = [0.0] * n_servers
    for p in zipf_pmf(nkeys, alpha):
        heapq.heapreplace(heap, heap[0] + p)
    return max(heap) * n_servers


def val(df, col, **kw):
    m = np.ones(len(df), bool)
    for k, v in kw.items():
        m &= (df[k] == v).values
    x = df[m][col]
    return float(x.iloc[0]) if len(x) else np.nan


# E1: static balance (offline router, 10^6 requests per configuration).
e1 = pd.read_csv(os.path.join(RES, "agg_e1.csv"))
for a, tag in ((0.99, ""), (1.2, "Skew")):
    rng(f"cmpReq{tag}", [val(e1, "req_max_mean", scheme=s, n=16, alpha=a) for s in WHOLE], "{:.2f}",
        f"request max/mean, whole-key schemes, N=16, alpha={a}")
rng("cmpReqBig", [val(e1, "req_max_mean", scheme=s, n=32, alpha=0.99) for s in WHOLE], "{:.1f}",
    "request max/mean, whole-key schemes, N=32, alpha=0.99")
put("cmpReqRingTen", val(e1, "req_max_mean", scheme="ring-v10", n=16, alpha=0.99), "{:.2f}",
    "request max/mean, ring v=10, N=16, alpha=0.99")
rng("cmpKey", [val(e1, "key_max_mean", scheme=s, n=16, alpha=0.99) for s in WHOLE if s not in ("ring-v100", "lrh-c4")],
    "{:.2f}", "key max/mean, N=16, schemes other than ring and LRH")
put("cmpKeyRing", val(e1, "key_max_mean", scheme="ring-v100", n=16, alpha=0.99), "{:.2f}", "key max/mean, ring v=100, N=16")
put("cmpKeyRingTen", val(e1, "key_max_mean", scheme="ring-v10", n=16, alpha=0.99), "{:.2f}", "key max/mean, ring v=10, N=16")
put("cmpLPT", lpt(16, 0.99), "{:.2f}", "max/mean of a greedy LPT whole-key assignment, N=16, alpha=0.99")
put("cmpLPTSkew", lpt(16, 1.2), "{:.2f}", "LPT max/mean, N=16, alpha=1.2")
put("cmpHotShare", 100 * zipf_pmf(100000, 1.2)[0], "{:.0f}\\%", "share of requests for the hottest key, alpha=1.2")
for e, tag in ((0.05, "Tight"), (0.25, ""), (1, "Loose")):
    put(f"cmpSpill{tag}", 100 * val(e1, "spill_frac", scheme=f"chbl-e{e:g}", n=16, alpha=0.99), "{:.0f}\\%",
        f"CH-BL eps={e}: share of requests not served by the home")
    put(f"cmpCopies{tag}", val(e1, "dup_factor", scheme=f"chbl-e{e:g}", n=16, alpha=0.99), "{:.2f}",
        f"CH-BL eps={e}: servers per requested key")

# Remapping (offline, N=16).
rm = pd.read_csv(os.path.join(RES, "agg_remap.csv"))
rm = rm[rm.n == 16]
put("cmpModRemap", val(rm, "remap_keys", scheme="modulo", event="join") * 100, "{:.0f}\\%", "keys moved by modulo on a join")
put("cmpJoinIdeal", val(rm, "ideal_keys", scheme="memento", event="join") * 100, "{:.1f}\\%", "ideal share moved on a join")
put("cmpMaglevExcess", val(rm, "excess_keys", scheme="maglev", event="join") * 100, "{:.1f}\\%", "Maglev excess keys moved on a join")
put("cmpLRHJoin", val(rm, "remap_keys", scheme="lrh-c4", event="join") * 100, "{:.1f}\\%", "keys LRH moves on a join")
put("cmpDxRestore", val(rm, "restore_mismatch", scheme="dx", event="leave") * 100, "{:.0f}\\%",
    "keys not restored by Dx after undoing a change")

# E2: live steady state, N=16, 8,000 requests/s.
e2 = pd.read_csv(os.path.join(RES, "agg_e2.csv"))
z = e2[(e2.workload == "zipf") & (e2.n == 16) & (e2.alpha == 0.99)]
rng("cmpHit", [val(z, "hit_ratio", scheme=s) for s in WHOLE_LIVE], "{:.3f}", "hit ratio, whole-key, alpha=0.99, N=16")
rng("cmpHitBL", [val(z, "hit_ratio", scheme=s) for s in ("chbl-e0.25", "rjch-e0.25")], "{:.3f}", "hit ratio, CH-BL/RJ-CH, alpha=0.99")
rng("cmpLive", [val(z, "req_max_mean", scheme=s) for s in WHOLE_LIVE], "{:.2f}", "live request max/mean, whole-key, alpha=0.99")
gap, more = [], []
for a in (0.9, 0.99, 1.2):
    g = e2[(e2.workload == "zipf") & (e2.n == 16) & (e2.alpha == a)]
    best = max(val(g, "hit_ratio", scheme=s) for s in WHOLE_LIVE)
    worst_be = min(val(g, "backend_rps", scheme=s) for s in WHOLE_LIVE)
    for s in ("chbl-e0.25", "rjch-e0.25"):
        gap.append(100 * (best - val(g, "hit_ratio", scheme=s)))
        more.append(100 * (val(g, "backend_rps", scheme=s) / worst_be - 1))
rng("cmpHitCost", gap, "{:.1f}", "hit-ratio points bounded loads lose vs the best whole-key scheme, alpha>=0.9")
rng("cmpBackendMore", more, "{:.0f}", "% more store requests under bounded loads vs the best whole-key scheme, alpha>=0.9")
put("cmpMedLat", np.median([val(z, "p50_us", scheme=s) for s in WHOLE_LIVE]) / 1000, "{:.1f}", "median p50 ms, alpha=0.99")

# E3: membership changes, live, N=16, alpha=0.99.
e3 = pd.read_csv(os.path.join(RES, "agg_e3.csv"))
rng("cmpModDip", [val(e3, "dip", scheme="modulo", event=ev) * 100 for ev in ("join", "leave", "crash", "burst")],
    "{:.0f}", "hit-ratio dip (points), modulo, any event")
rng("cmpModExtra", [val(e3, "extra_backend", scheme="modulo", event=ev) / 1000 for ev in ("join", "leave", "crash", "burst")],
    "{:.1f}", "thousand extra store requests, modulo, any event")
for ev, tag in (("join", "Join"), ("leave", "Leave"), ("crash", "Crash"), ("burst", "Burst")):
    rng(f"cmpDip{tag}", [val(e3, "dip", scheme=s, event=ev) * 100 for s in CONSISTENT_LIVE], "{:.0f}",
        f"hit-ratio dip (points), consistent schemes, {ev}")
    rng(f"cmpExtra{tag}", [val(e3, "extra_backend", scheme=s, event=ev) / 1000 for s in CONSISTENT_LIVE], "{:.1f}",
        f"thousand extra store requests, consistent schemes, {ev}")
put("cmpModRecovery", val(e3, "recovery_s", scheme="modulo", event="crash"), "{:.0f}", "s for modulo to recover after a crash")
put("cmpDetect", np.nanmean(e3[e3.event == "crash"].detect_ms) / 1000, "{:.1f}", "s from crash to view change (mean)")
cdips = [val(e3, "dip", scheme=s, event=ev) * 100 for s in CONSISTENT_LIVE for ev in ("crash",)]
ldips = [val(e3, "dip", scheme=s, event="leave") * 100 for s in CONSISTENT_LIVE]
put("cmpCrashMean", np.mean(cdips), "{:.1f}", "mean crash dip, consistent schemes (points)")
put("cmpLeaveMean", np.mean(ldips), "{:.1f}", "mean leave dip, consistent schemes (points)")

# E5: tight store (2,400 requests/s).
e5 = pd.read_csv(os.path.join(RES, "agg_e5.csv"))
CONS5 = ["ring-v100", "maglev", "memento", "chbl-e0.25", "rjch-e0.25"]
put("cmpModSlow", val(e5, "slow_s", scheme="modulo", event="crash"), "{:.0f}", "slow seconds (p99>100ms of 16), modulo, crash")
put("cmpModWorst", val(e5, "worst_p99", scheme="modulo", event="crash") / 1000, "{:.1f}", "worst per-second p99 (s), modulo, crash")
rng("cmpSlow", [val(e5, "slow_s", scheme=s, event="crash") for s in CONS5], "{:.1f}", "slow seconds, consistent, crash")
rng("cmpBurstSlow", [val(e5, "slow_s", scheme=s, event="burst") for s in CONS5], "{:.0f}", "slow seconds, consistent, burst")
put("cmpModBurstSlow", val(e5, "slow_s", scheme="modulo", event="burst"), "{:.0f}", "slow seconds, modulo, burst")
# Store utilisation before the event, averaged over the crash and burst runs (as in the E5 table).
rng("cmpUtil", [100 * e5[e5.scheme == s].util.mean() for s in ("modulo", "ring-v100", "maglev", "memento")],
    "{:.0f}", "% store utilisation before the event, whole-key")
rng("cmpUtilBL", [100 * e5[e5.scheme == s].util.mean() for s in ("chbl-e0.25", "rjch-e0.25")],
    "{:.0f}", "% store utilisation before the event, bounded loads")

# E6: cache servers with 1,000 operations/s.
e6 = pd.read_csv(os.path.join(RES, "agg_e6.csv"))
W6 = ["ring-v100", "maglev", "memento"]
B6 = ["chbl-e0.25", "rjch-e0.25"]
rng("cmpCapTo", [100 * val(e6, "timeouts", scheme=s, rate=8000) for s in W6], "{:.0f}", "% timeouts, whole-key, 8k")
rng("cmpCapToBL", [100 * val(e6, "timeouts", scheme=s, rate=8000) for s in B6], "{:.1f}", "% timeouts, bounded, 8k")
rng("cmpCapHit", [val(e6, "hit", scheme=s, rate=8000) for s in W6], "{:.2f}", "hit ratio, whole-key, 8k")
rng("cmpCapHitBL", [val(e6, "hit", scheme=s, rate=8000) for s in B6], "{:.2f}", "hit ratio, bounded, 8k")
g = [100 * (val(e6, "hit", scheme=b, rate=8000) - val(e6, "hit", scheme=w, rate=8000)) for b in B6 for w in W6]
rng("cmpCapGain", g, "{:.0f}", "hit-ratio points bounded loads gain over whole-key at 8k")
put("cmpCapTight", val(e6, "hit", scheme="chbl-e0.05", rate=8000), "{:.2f}", "hit ratio, CH-BL eps=0.05, 8k")

# E4: router cost at N=10^4.
e4 = pd.read_csv(os.path.join(RES, "agg_e4.csv"))
f4 = e4[(e4.n == 10000) & (e4.removed_frac == 0)]
for s, tag in (("hrw", "HRW"), ("modulo", "Mod"), ("jump", "Jump"), ("jumpback", "JumpBack"), ("anchor", "Anchor"),
               ("ring-v100", "Ring")):
    put(f"cmpNs{tag}", val(f4, "lookup_ns", scheme=s), "{:,.0f}", f"lookup ns at N=1e4, {s}")
put("cmpMaglevBuild", val(f4, "update_us", scheme="maglev") / 1000, "{:.0f}", "Maglev rebuild ms at N=1e4")
small = e4[(e4.n <= 100) & (e4.removed_frac == 0)]
put("cmpNsSmallMax", small.lookup_ns.max(), "{:.0f}", "slowest lookup ns at N<=100 (any scheme; HRW at N=100)")

# Runs repeated under the run-validity rule (steady state and churn): a key
# logged more than once in stalls.csv took more than one attempt.
st = pd.read_csv(os.path.join(RES, "live", "stalls.csv"))
st["exp"], st["scheme"] = st.key.str.split("|").str[0], st.key.str.split("|").str[1]
att = st[st.exp.isin(["e2", "e3"])].groupby(["key", "scheme"]).size().reset_index(name="n")
rt = att.groupby("scheme").agg(runs=("n", "size"), retried=("n", lambda x: int((x > 1).sum())))
put("cmpRetried", int(rt.retried.sum()), "{:d}", "steady-state and churn runs that took more than one attempt")
put("cmpRetriedRuns", int(rt.runs.sum()), "{:d}", "steady-state and churn runs")
put("cmpRetryLo", int(rt.retried.min()), "{:d}", "fewest retried runs of one scheme")
put("cmpRetryHi", int(rt.retried.max()), "{:d}", "most retried runs of one scheme")
os.makedirs(os.path.join(OUT, "eval", "tex"), exist_ok=True)
with open(os.path.join(OUT, "eval", "tex", "cmp_retries.tex"), "w") as fh:
    fh.write("\\begin{tabular}{lrr}\n\\toprule\nScheme & Runs & Repeated \\\\\n\\midrule\n")
    for sc, r in rt.sort_index().iterrows():
        fh.write(f"{sc} & {int(r.runs)} & {int(r.retried)} \\\\\n")
    fh.write("\\bottomrule\n\\end{tabular}\n")

os.makedirs(os.path.join(OUT, "eval"), exist_ok=True)
with open(os.path.join(OUT, "eval", "numbers_comp.tex"), "w") as fh:
    fh.write("% Generated by chash/scripts/comp_numbers.py -- do not edit.\n")
    for k, v in macros.items():
        fh.write(f"\\newcommand{{\\num{k}}}{{{v}\\xspace}}\n")
with open(os.path.join(OUT, "eval", "numbers_comp.md"), "w") as fh:
    fh.write("| macro | value | meaning |\n|---|---|---|\n")
    for k, v in macros.items():
        fh.write(f"| `\\num{k}` | {v.replace(chr(92) + '%', '%')} | {notes[k]} |\n")
missing = [k for k, v in macros.items() if v == "??"]
print(f"{len(macros)} Part I numbers written" + (f"; missing: {', '.join(missing)}" if missing else ""))
