#!/usr/bin/env python3
"""Numbers, tables and figures of the update-or-delete study
(paper/REGISTRATIONS.md, "Update or delete").

Usage: python3 scripts/ud_numbers.py [<paper dir>]
Reads results/paper_survey (the offline survey), results/paper_trace/prediction.csv
(predictions for the cluster runs) and results/paper_ud (the runs, when present).
Writes <paper>/eval/numbers_ud.tex and .md, <paper>/eval/tex/ud_*.tex and
<paper>/eval/figs/fig_{survey,predict}.pdf. A value that cannot be computed yet is "??".
Every registered hypothesis is printed with its outcome.
"""
import os
import sys

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt
import numpy as np
import pandas as pd
from scipy import stats

HERE = os.path.dirname(os.path.abspath(__file__))
RES = os.path.join(HERE, "..", "results")
OUT = sys.argv[1] if len(sys.argv) > 1 else os.path.join(HERE, "..", "..", "paper")
TEX, FIG = os.path.join(OUT, "eval", "tex"), os.path.join(OUT, "eval", "figs")
os.makedirs(TEX, exist_ok=True)
os.makedirs(FIG, exist_ok=True)

plt.rcParams.update({
    "font.family": "sans-serif", "font.sans-serif": ["Helvetica Neue", "Helvetica", "Arial", "DejaVu Sans"],
    "font.size": 9, "axes.spines.top": False, "axes.spines.right": False, "axes.linewidth": 0.7,
    "axes.grid": True, "axes.axisbelow": True, "grid.color": "#ebebeb",
    "savefig.bbox": "tight", "savefig.pad_inches": 0.03, "pdf.fonttype": 42,
})
UPD, HOT = "#0072B2", "#E69F00"

macros, notes, verdicts = {}, {}, []


def put(name, value, note):
    macros[name] = "??" if value is None or (isinstance(value, float) and np.isnan(value)) else value
    notes[name] = note


def pct(v, d=0):
    if v is None or np.isnan(v):
        return "??"
    if round(v, d) == 0:
        v = 0.0  # no "-0"
    return f"{v:.{d}f}\\%"


def verdict(name, held, detail):
    verdicts.append(f"{name}: {'held' if held else 'FAILED'} ({detail})" if held is not None else f"{name}: pending")


def cname(c):
    return c.replace("cluster", "")


def paired(a, b):
    """Mean of the per-repeat differences a - b and its 95% half width."""
    x = (a - b).dropna()
    if len(x) < 2:
        return np.nan, np.nan
    return float(x.mean()), float(stats.t.ppf(0.975, len(x) - 1) * x.std(ddof=1) / np.sqrt(len(x)))


# ------------------------------------------------------------- offline survey
s = pd.read_csv(os.path.join(RES, "paper_survey", "survey.csv"))
s["save"] = 100 * (1 - s.db_updall / s.db_delete.clip(lower=1))
s["savehot"] = 100 * (1 - s.db_updhot / s.db_delete.clip(lower=1))
s["included"] = (s.reads >= 0.01 * (s.reads + s.writes)) & (s.db_delete >= 0.01 * s.reads)
s["refill_share"] = 100 * s.refills / s.rows
p1 = s[s.window == 1]
inc = p1[p1.included]
ten = inc[inc.save >= 10]
under5 = inc[inc.save < 5]
ratio = (ten.savehot / ten.save).median()
put("svClusters", f"{p1.cluster.nunique()}", "clusters in the survey")
put("svIncluded", f"{len(inc)}", "clusters in the summary")
put("svTen", f"{len(ten)}", "clusters where update-all saves at least 10% of delete's database reads")
put("svFive", f"{len(under5)}", "clusters where update-all saves under 5%")
put("svHalf", f"{int((inc.save >= 40).sum())}", "clusters where update-all saves at least 40%")
put("svWorse", f"{int((inc.save <= -1).sum())}", "clusters where update-all reads at least 1% more than delete")
put("svWorstMore", pct(-inc.save.min()), "largest increase in database reads from update-all")
put("svBest", pct(inc.save.max(), 1), "largest saving of update-all")
put("svMedian", pct(inc.save.median(), 1), "median saving of update-all over the summary clusters")
put("svHotRatio", pct(100 * ratio), "median share of update-all's saving that update-hot gets (clusters >= 10%)")
for w, nm in ((10, "Ten"), (-1, "All")):
    q = s[(s.window == w) & s.included]
    put(f"svTen{nm}", f"{int((q.save >= 10).sum())}", f"clusters saving >= 10% with refill window {w} s (-1: no refills)")
    put(f"svFive{nm}", f"{int((q.save < 5).sum())}", f"clusters saving < 5% with refill window {w}")
    put(f"svIncluded{nm}", f"{len(q)}", f"clusters in the summary with window {w}")
fills = p1[p1.refills > 0]
put("svRefillClusters", f"{int((p1.refill_share >= 1).sum())}", "clusters where refills are at least 1% of requests")

# Exploratory (added after the registered survey): update a copy read since it was stored, else delete.
keys = ("Ten", "Worse", "WorstMore", "Median", "Share", "HarmLeft")
if "db_updread" in p1:
    rd = 100 * (1 - inc.db_updread / inc.db_delete.clip(lower=1))
    harmed = inc.save <= -1
    put("rdTen", f"{int((rd >= 10).sum())}", "read-since-stored rule: clusters saving at least 10%")
    put("rdWorse", f"{int((rd <= -1).sum())}", "read rule: clusters reading at least 1% more than delete")
    put("rdWorstMore", pct(max(0.0, -rd.min())), "read rule: largest increase")
    put("rdMedian", pct(rd.median(), 1), "read rule: median saving")
    put("rdShare", pct(100 * (rd[inc.save >= 10] / inc.save[inc.save >= 10]).median()),
        "read rule: median share of update-all's saving (clusters >= 10%)")
    put("rdHarmLeft", f"{int((rd[harmed] <= -1).sum())}", "clusters update-all harms that the read rule still harms")
else:
    for k in keys:
        put(f"rd{k}", "??", "pending: read-since-stored rule")
verdict("T1", len(ten) >= 10 and len(under5) >= len(inc) / 2, f"{len(ten)} clusters >= 10%, {len(under5)} of {len(inc)} under 5%")
verdict("T2", ratio < 0.5, f"median update-hot / update-all = {ratio:.2f} over {len(ten)} clusters")

# Figure: per-cluster saving of update-all and update-hot, sorted.
q = inc.sort_values("save", ascending=False)
fig, ax = plt.subplots(figsize=(7.0, 2.3))
x = np.arange(len(q))
ax.bar(x, q.save, color=UPD, width=0.8, label="update every written key")
ax.plot(x, q.savehot, "o", color=HOT, ms=3, label="update only the 1,024 most read keys")
ax.axhline(0, color="black", lw=0.6)
ax.set_xticks(x, [cname(c) for c in q.cluster], rotation=90, fontsize=6)
ax.set_xlabel("Twitter cluster")
ax.set_ylabel("database reads saved (%)")
ax.set_xlim(-0.8, len(q) - 0.2)
ax.legend(frameon=False, fontsize=7.5)
fig.savefig(os.path.join(FIG, "fig_survey.pdf"))
plt.close(fig)

# Appendix table: every cluster.
rows = []
for r in p1.assign(n=p1.cluster.str[7:].astype(int)).sort_values("n").itertuples():
    wr = 100 * r.writes / max(1, r.reads + r.writes)
    sv = f"{r.save:.1f}" if r.included else "--"
    sh = f"{r.savehot:.1f}" if r.included else "--"
    rows.append(f"{r.n} & {r.refill_share:.1f} & {wr:.1f} & {100 * r.db_delete / max(1, r.reads):.1f} & {sv} & {sh} \\\\")
open(os.path.join(TEX, "ud_survey_body.tex"), "w").write("\\newcommand{\\svrows}{%\n" + "\n".join(rows) + "}\n")

# ------------------------------------------------------------- cluster runs
pred = pd.read_csv(os.path.join(RES, "paper_trace", "prediction.csv"))
pred = pred.set_index("cluster")
order = list(pred.index)
psave = 100 * (1 - pred.db_updall / pred.db_delete.clip(lower=1))
tp = os.path.join(RES, "paper_ud2", "trace_summary.csv")
t = pd.read_csv(tp) if os.path.exists(tp) else pd.DataFrame(columns=["workload", "spec", "rep"])
# Registered: update-all against delete whose readers wait (T3, T4). Added after the fact
# ("Update-all with lease waiting"): the same waiting policy on both sides.
COMPARE = {"reg": ("memento+updall", "memento+wait"), "nw": ("memento+updall", "memento"),
           "w": ("memento+updall+wait", "memento+wait"), "wait": ("memento+wait", "memento"),
           "hot": ("memento+upd", "memento")}
sav = {k: {} for k in COMPARE}  # cluster -> (mean, half width)
hitdrop, rows = [], []
for c in order:
    w = t[t.workload == f"trace:c{cname(c)}"]
    by = {sp: g.set_index("rep") for sp, g in w.groupby("spec")}
    full = lambda sp: sp in by and len(by[sp]) >= 5
    for k, (a, b) in COMPARE.items():
        if full(a) and full(b):
            sav[k][c] = paired(100 * (1 - by[a].db_reads / by[b].db_reads), 0 * by[b].db_reads)
    if c not in sav["reg"] or c not in sav["nw"]:
        continue
    hitdrop.append(-100 * (by["memento+updall"].hit - by["memento+wait"].hit).mean())
    cell = lambda k: f"{sav[k][c][0]:.1f} $\\pm$ {sav[k][c][1]:.1f}" if c in sav[k] else "--"
    wr = 100 * pred.writes[c] / (pred.reads[c] + pred.writes[c])
    p99 = by["memento+updall+wait"].p99_ms.mean() if full("memento+updall+wait") else np.nan
    rows.append(f"{cname(c)} & {wr:.1f} & {by['memento+wait'].db_reads.mean():,.0f} & {psave[c]:.1f} & "
                f"{cell('reg')} & {cell('nw')} & {cell('w')} & {cell('wait')} & {by['memento+wait'].p99_ms.mean():.1f} & "
                f"{'--' if np.isnan(p99) else f'{p99:.1f}'} \\\\")
open(os.path.join(TEX, "ud_trace_body.tex"), "w").write(
    "\\newcommand{\\udtracerows}{%\n" + "\n".join(rows) + "}\n" if rows else "\\newcommand{\\udtracerows}{}\n")
complete = len(sav["reg"]) == len(order)
put("trRunClusters", f"{len(order)}", "clusters replayed on real memcached")
for k, nm in (("reg", "Reg"), ("nw", "NoWait"), ("w", "BothWait")):
    full = len(sav[k]) == len(order)
    gaps = [abs(m - psave[c]) for c, (m, _) in sav[k].items()]
    ms = [m for m, _ in sav[k].values()]
    put(f"tr{nm}Within", f"{sum(x <= 10 for x in gaps)}" if full else "??", f"{k}: clusters within 10 points of the prediction")
    put(f"tr{nm}MaxGap", f"{max(gaps):.0f}" if full else "??", f"{k}: largest gap, points")
    put(f"tr{nm}Max", pct(max(ms)) if full else "??", f"{k}: largest measured saving")
    put(f"tr{nm}Min", pct(min(ms)) if full else "??", f"{k}: smallest measured saving")
    put(f"tr{nm}Ten", f"{sum(m >= 10 for m in ms)}" if full else "??", f"{k}: clusters saving at least 10%")
waits = [m for m, _ in sav["wait"].values()]
full = len(sav["wait"]) == len(order)
put("trWaitMax", pct(max(waits)) if full else "??", "largest saving from waiting on leases alone (delete)")
put("trWaitTen", f"{sum(m >= 10 for m in waits)}" if full else "??", "clusters where waiting alone saves at least 10%")
put("trMaxHitDrop", f"{max(0.0, max(hitdrop)):.1f}" if complete else "??", "largest read hit ratio drop of update-all, points")
gaps = [abs(m - psave[c]) for c, (m, _) in sav["reg"].items()]
verdict("T3", None if not complete else all(x <= 10 for x in gaps),
        f"{sum(x <= 10 for x in gaps)}/{len(gaps)} clusters within 10 points; largest gap {max(gaps, default=np.nan):.1f}")
verdict("T4", None if not complete else max(hitdrop) <= 1, f"largest hit ratio drop {max(hitdrop, default=np.nan):.2f} points")
if len(t):
    put("trCheckedCoh", f"{t.checked.sum() / 1e6:.0f}", "checked reads in the trace runs, millions")
    put("trStaleCoh", f"{int(t.stale.sum()):,}", "stale reads in the trace runs")
    put("trWriteErrors", f"{int(t.write_errors.sum()):,}", "writes reported as failed in the trace runs")

if sav["reg"]:
    fig, ax = plt.subplots(figsize=(3.3, 2.7))
    lo = min(min(psave[c] for c in sav["reg"]), min(m for k in ("reg", "w") for m, _ in sav[k].values())) - 8
    ax.plot([lo, 105], [lo, 105], color="#8a8a8a", lw=0.8)
    for k, style, label in (("reg", dict(fmt="x", color=HOT), "delete waits, update-all does not (registered)"),
                            ("w", dict(fmt="o", color=UPD), "both wait")):
        if sav[k]:
            ax.errorbar([psave[c] for c in sav[k]], [sav[k][c][0] for c in sav[k]], yerr=[sav[k][c][1] for c in sav[k]],
                        ms=4, lw=0.8, label=label, **style)
    for c in sav["reg"]:
        y = sav["w"].get(c, sav["reg"][c])[0]
        ax.annotate(cname(c), (psave[c], y), textcoords="offset points", xytext=(4, -8), fontsize=6.5)
    ax.set_xlabel("predicted saving (%)")
    ax.set_ylabel("measured saving (%)")
    ax.legend(frameon=False, fontsize=6.5, loc="upper left")
    fig.savefig(os.path.join(FIG, "fig_predict.pdf"))
    plt.close(fig)

# ------------------------------------------------------ update-all, emulated
zp = os.path.join(RES, "paper_ud", "udz_summary.csv")
z = pd.read_csv(zp) if os.path.exists(zp) else None
cfgs = {"core": (0.99, 0.9, 20000), "wOne": (0.99, 0.99, 20000), "wFive": (0.99, 0.95, 20000),
        "wTwenty": (0.99, 0.8, 20000), "sat": (1.2, 0.9, 20000), "load": (0.99, 0.9, 24000)}
a2, a3 = {}, np.nan
for key, (al, rd, rate) in cfgs.items():
    lab = key[0].upper() + key[1:]
    g = None
    if z is not None:
        g = z[(z.alpha == al) & (z.read == rd) & (z.rate == rate)]
        g = {sp: x.set_index("rep") for sp, x in g.groupby("spec")}
    ok = g is not None and all(sp in g and len(g[sp]) >= 10 for sp in ("memento+upd", "memento+updall", "memento+updall+shed", "cola"))
    if not ok:
        for nm in ("Upd", "Shed", "Cola"):
            put(f"udz{nm}{lab}", "??", f"pending: {key}")
        continue
    m, h = paired(100 * (1 - g["memento+updall"].db_reads / g["memento+upd"].db_reads), 0 * g["memento+upd"].db_reads)
    put(f"udzUpd{lab}", pct(m, 1), f"{key}: % fewer DB reads, update-all vs update-hot (+/-{h:.1f})")
    put(f"udzUpd{lab}CI", f"{h:.1f}", f"{key}: half width")
    m2, h2 = paired(100 * (g["memento+updall+shed"].db_reads / g["cola"].db_reads - 1), 0 * g["cola"].db_reads)
    put(f"udzShed{lab}", pct(m2, 1), f"{key}: DB reads of update-all+shed relative to CoLA (+/-{h2:.1f})")
    put(f"udzCola{lab}", f"{g['cola'].db_reads.mean():,.0f}", f"{key}: CoLA DB reads/s")
    a2[key] = (m, h)
    if key == "core":
        a3 = m2
if z is not None:
    n = int(z.stale.sum())
    put("udzStale", f"{n:,}", "stale reads in the update-all emulated runs")
    verdict("A1", n == 0, f"{n} stale among {z.checked.sum() / 1e6:.0f} M checked")
verdict("A2", None if not {"core", "wTwenty"} <= a2.keys() else all(a2[k][0] - a2[k][1] > 0 for k in ("core", "wTwenty")),
        ", ".join(f"{k} {m:.1f}+/-{h:.1f}%" for k, (m, h) in a2.items()))
verdict("A3", None if np.isnan(a3) else abs(a3) <= 5, f"core: update-all+shed {a3:+.1f}% vs CoLA")

# ------------------------------------------------- CPU-quota cap validation
cp = os.path.join(RES, "paper_cap", "validation.jsonl")
if os.path.exists(cp):
    cap = pd.read_json(cp, lines=True)
    half = cap[(cap.test == "fixed_rate") & (cap.rate == 1000)]
    for q, nm in (("2.6%", "Low"), ("5%", "High")):
        x = half[half.quota == q].p99_ms
        lo, hi = x.min(), x.max()
        fmt = (lambda v: f"{v / 1000:.1f}\\,s") if lo >= 1000 else (lambda v: f"{v:.0f}\\,ms")
        put(f"capPnn{nm}", f"{fmt(lo)}--{fmt(hi)}" if len(x) else None, f"p99 at 1,000 gets/s under a {q} CPU quota (8 and 64 connections)")
        sat = cap[(cap.test == "saturation") & (cap.quota == q) & (cap.op == "get_hit")].ops_per_s
        put(f"capSat{nm}", f"{sat.iloc[0]:,.0f}" if len(sat) else None, f"saturation get hits/s under a {q} quota")

# ------------------------------------- data held by the cache servers (Zipf, 0.99)
for nm, f in (("mcc", "paper_mc/mc_overhead.csv"), ("emu", "paper_final/stale_overhead.csv")):
    p = os.path.join(RES, f)
    if os.path.exists(p):
        o = pd.read_csv(p)
        o = o[(o.workload == "zipf") & (o.alpha == 0.99) & (o.spec == "memento")]
        put(f"{nm}DataMB", f"{o.cache_data_mb.mean():.0f}" if len(o) else None, f"{f}: data held by the cache servers, MB (CH, alpha 0.99)")

with open(os.path.join(OUT, "eval", "numbers_ud.tex"), "w") as fh:
    fh.write("% Generated by chash/scripts/ud_numbers.py -- do not edit.\n")
    for k, v in macros.items():
        fh.write(f"\\newcommand{{\\num{k}}}{{{v}\\xspace}}\n")
with open(os.path.join(OUT, "eval", "numbers_ud.md"), "w") as fh:
    fh.write("| macro | value | meaning |\n|---|---|---|\n")
    for k, v in macros.items():
        fh.write(f"| `\\num{k}` | {v} | {notes[k]} |\n")
print("\n".join(verdicts))
