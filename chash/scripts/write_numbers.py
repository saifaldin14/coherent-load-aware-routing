#!/usr/bin/env python3
"""Numbers, tables and figures of the write-action study (delete, update or install).

Usage: python3 scripts/write_numbers.py [<paper dir>]
Reads results/paper_survey/{explore,holdout,causes,norefill}.csv (simulation of the 54
Twitter clusters), results/paper_wr (memcached runs and their predictions),
results/paper_wr_onecore (the first round of them),
results/paper_wr_defaults, results/paper_ud (Zipf runs) and results/paper_cap.
Writes <paper>/eval/numbers_write.{tex,md}, <paper>/eval/tex/write_*.tex and
<paper>/eval/figs/fig_{actions,causes,write}.pdf. A value that cannot be computed yet is
"??". Prints every registered hypothesis with its outcome.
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
    "font.family": "sans-serif", "font.sans-serif": ["Helvetica", "Arial", "DejaVu Sans"], "font.size": 9,
    "axes.spines.top": False, "axes.spines.right": False, "axes.linewidth": 0.7, "axes.grid": True,
    "axes.axisbelow": True, "grid.color": "#ebebeb", "savefig.bbox": "tight", "savefig.pad_inches": 0.03, "pdf.fonttype": 42})
UPD, INS, ADA, GREY = "#E69F00", "#0072B2", "#111111", "#8a8a8a"
ACTS = ["db_delete", "db_update", "db_allocate"]
macros, notes = {}, {}


def put(name, value, note):
    macros[name] = "??" if value is None else str(value)
    notes[name] = note


def pct(v, d=0):
    return f"{0.0 if round(v, d) == 0 else v:.{d}f}\\%"


def verdict(name, held, detail):
    print(f"{name}: " + ("pending" if held is None else ("held" if held else "FAILED") + f" ({detail})"))


def path(*p):
    q = os.path.join(RES, *p)
    return q if os.path.exists(q) else None


def summary(f, start="empty"):
    """Clusters that enter the summary, with savings in % of delete's database reads."""
    d = pd.read_csv(f)
    if "start" in d:
        d = d[d.start == start]
    d = d[(d.reads >= 0.01 * (d.reads + d.writes)) & (d.db_delete >= 0.01 * d.reads)].copy()
    for a, n in (("db_update", "upd"), ("db_allocate", "ins"), ("db_adaptive", "ada")):
        if a in d:
            d[n] = 100 * (1 - d[a] / d.db_delete)
    d["best"] = 100 * (1 - d[ACTS].min(axis=1) / d.db_delete)
    return d


def paired(x):
    x = x.dropna()
    return float(x.mean()), float(stats.t.ppf(0.975, len(x) - 1) * x.std(ddof=1) / np.sqrt(len(x))) if len(x) > 1 else np.nan


FR = {0.1: "Ten", 0.25: "Quarter", 0.5: "Half"}
# ------------------------------------------------ design data and held-out data
for tag, f in (("ds", "explore.csv"), ("ho", "holdout.csv")):
    d = summary(path("paper_survey", f))
    for fr, nm in FR.items():
        g = d[d.cache_frac == fr]
        put(f"{tag}N{nm}", len(g), f"{f}, cache {fr}: clusters in the summary")
        for col, c in (("upd", "Upd"), ("ins", "Ins"), ("ada", "Ada")):
            put(f"{tag}{c}Save{nm}", int((g[col] >= 10).sum()), f"{f}, {fr}: clusters where {col} saves >= 10%")
            put(f"{tag}{c}Forty{nm}", int((g[col] >= 40).sum()), f"{f}, {fr}: clusters where {col} saves >= 40%")
            put(f"{tag}{c}Hurt{nm}", int((g[col] <= -1).sum()), f"{f}, {fr}: clusters where {col} reads >= 1% more than delete")
            put(f"{tag}{c}Worst{nm}", pct(max(0, -g[col].min()), 1 if -g[col].min() < 10 else 0), f"{f}, {fr}: largest increase over delete, {col}")
            put(f"{tag}{c}Med{nm}", pct(g[col].median(), 1), f"{f}, {fr}: median saving, {col}")
        put(f"{tag}Near{nm}", int((g.best - g.ada <= 2).sum()), f"{f}, {fr}: adaptive within 2 points of the best action")
        put(f"{tag}Gap{nm}", f"{(g.best - g.ada).max():.1f}", f"{f}, {fr}: largest gap to the best action, points")
        for a, c in zip(ACTS, ("Del", "Upd", "Ins")):
            o = g[[x for x in ACTS if x != a]].min(axis=1)
            put(f"{tag}{c}Beaten{nm}", int((g[a] > 1.01 * o).sum()), f"{f}, {fr}: {a} reads > 1% more than another action")
h = summary(path("paper_survey", "holdout.csv"))
g = h[h.cache_frac == 0.25]
near = (g.best - g.ada <= 2).sum()
verdict("P1", near >= 0.9 * len(g), f"{near}/{len(g)}")
verdict("P2", g.ada.min() >= -2, f"worst {g.ada.min():.1f}%")
verdict("P3", (g.ada >= 10).sum() >= 15, f"{(g.ada >= 10).sum()}")
verdict("P4", min(int(macros["hoUpdBeatenQuarter"]), int(macros["hoInsBeatenQuarter"])) >= 5,
        f"update {macros['hoUpdBeatenQuarter']}, install {macros['hoInsBeatenQuarter']}")

# Held-out data with causal value sizes, and with TTLs as well.
rb = summary(path("paper_survey", "robust.csv"))
for v, vn in (("sizes", "Sz"), ("ttl", "Ttl")):
    for fr, nm in FR.items():
        g2 = rb[(rb.variant == v) & (rb.cache_frac == fr)]
        put(f"rb{vn}N{nm}", len(g2), f"robust.csv, {v}, {fr}: clusters in the summary")
        put(f"rb{vn}Near{nm}", int((g2.best - g2.ada <= 2).sum()), f"robust.csv, {v}, {fr}: adaptive within 2 points of the best action")
        put(f"rb{vn}Worst{nm}", pct(max(0, -g2.ada.min()), 1), f"robust.csv, {v}, {fr}: adaptive's largest increase over delete")
        put(f"rb{vn}Save{nm}", int((g2.ada >= 10).sum()), f"robust.csv, {v}, {fr}: clusters where adaptive saves >= 10%")
        put(f"rb{vn}Ins{nm}", int((g2.ins >= 10).sum()), f"robust.csv, {v}, {fr}: clusters where install saves >= 10%")
g2 = rb[(rb.variant == "ttl") & (rb.cache_frac == 0.25)]
rok = all((x.best - x.ada <= 2).sum() >= 0.9 * len(x) and x.ada.min() >= -2 and (x.ada >= 10).sum() >= 15
          for x in (rb[(rb.variant == v) & (rb.cache_frac == 0.25)] for v in ("sizes", "ttl")))
verdict("Robustness of P1-P3", rok, "causal sizes and TTLs, 25% cache")

# Figure: savings per cluster on the held-out data.
q = g.sort_values("best", ascending=False).reset_index(drop=True)
fig, ax = plt.subplots(figsize=(7.0, 2.3))
x = np.arange(len(q))
ax.bar(x - 0.2, q.upd, 0.4, color=UPD, label="update")
ax.bar(x + 0.2, q.ins, 0.4, color=INS, label="install")
ax.plot(x, q.ada, "_", color=ADA, ms=7, mew=1.4, label="adaptive")
ax.axhline(0, color="black", lw=0.6)
ax.set_xticks(x, [c[7:] for c in q.cluster], rotation=90, fontsize=6)
ax.set_xlabel("Twitter cluster")
ax.set_ylabel("database reads saved\nagainst delete (%)")
ax.set_xlim(-0.8, len(q) - 0.2)
ax.legend(frameon=False, fontsize=7.5)
fig.savefig(os.path.join(FIG, "fig_actions.pdf"))
plt.close(fig)

# ------------------------------------------------ warm-up and refill pitfalls
e, o = summary(path("paper_survey", "explore.csv")), summary(path("paper_survey", "explore.csv"), "oracle")
j = e[e.cache_frac == 0.25].set_index("cluster").join(o[o.cache_frac == 0.25].set_index("cluster"), rsuffix="_o", how="inner")
put("orShift", int(((j.upd - j.upd_o).abs() >= 10).sum()), "clusters where preloading from the whole trace moves update's saving by >= 10 points")
put("orMax", pct(j.upd_o.max(), 1), "update's largest saving with the preloaded cache")
c32 = j.loc["cluster32"]
put("orThirtyTwo", pct(c32.upd_o, 1), "cluster32, update's saving, preloaded")
put("orThirtyTwoEmpty", pct(c32.upd, 1), "cluster32, update's saving, empty start")
c10 = j.loc["cluster10"]
put("orTen", pct(-c10.upd_o), "cluster10, update's extra reads, preloaded")
put("orTenEmpty", pct(-c10.upd, 1), "cluster10, update's extra reads, empty start")
put("orHurt", int((j.upd_o <= -1).sum()), "clusters update hurts by >= 1%, preloaded")
f = path("paper_survey", "norefill.csv")
if f:
    n = summary(f)
    k = e[e.cache_frac == 0.25].set_index("cluster").join(n.set_index("cluster"), rsuffix="_n", how="inner")
    put("rfShift", int(((k.ins - k.ins_n).abs() >= 10).sum()), "clusters where counting refills as writes moves install's saving by >= 10 points")
    put("rfMaxShift", f"{(k.ins_n - k.ins).max():.0f}", "largest increase of install's saving from counting refills as writes, points")
    put("rfSave", int((k.ins_n >= 10).sum()), "clusters install saves >= 10%, refills counted as writes")
    put("rfSaveRight", int((k.ins >= 10).sum()), "the same clusters, refills removed")
else:
    for m in ("rfShift", "rfMaxShift", "rfSave", "rfSaveRight"):
        put(m, None, "pending: norefill.csv")
sv = pd.read_csv(path("paper_survey", "survey.csv")).query("window == 1")
put("rfClusters", int((sv.refills >= 0.01 * sv.rows).sum()), "clusters where refills are >= 1% of the requests")
put("rfMost", pct(100 * (sv.refills / sv.rows).max()), "largest share of requests that are refills")

# ------------------------------------------------ causes of delete's misses, sensitivity
f = path("paper_survey", "causes.csv")
if f:
    c = summary(f)
    c["afterw"] = 100 * (c.miss_write_cached + c.miss_write_absent) / c.db_delete
    c["cached"] = 100 * c.miss_write_cached / c.db_delete
    g = c[c.cache_frac == 0.25]
    put("caCorrIns", f"{g.afterw.corr(g.ins):.2f}", "correlation, share of delete's misses that follow a write vs install's saving")
    put("caCorrUpd", f"{g.cached.corr(g.upd):.2f}", "correlation, share that follow a write that removed a copy vs update's saving")
    put("caHalf", int((g.afterw >= 50).sum()), "clusters where at least half of delete's misses follow a write")
    put("caFew", int((g.afterw < 10).sum()), "clusters where under 10% of delete's misses follow a write")
    put("caMedian", pct(g.afterw.median(), 1), "median share of delete's misses that follow a write")
    for v, nm in (("ad_r8", "REight"), ("ad_r32", "RThirtyTwo"), ("ad_r128", "ROneTwoEight"), ("ad_e10k", "ETenK"), ("ad_e200k", "ETwoHundredK")):
        for fr, fn in FR.items():
            z = c[c.cache_frac == fr]
            s = 100 * (1 - z[v] / z.db_delete)
            put(f"se{nm}Near{fn}", int((z.best - s <= 2).sum()), f"{v}, cache {fr}: clusters within 2 points of the best action")
            put(f"se{nm}Worst{fn}", pct(max(0, -s.min()), 1), f"{v}, cache {fr}: largest increase over delete")
    fig, ax = plt.subplots(figsize=(3.3, 2.4))
    ax.plot([0, 100], [0, 100], color=GREY, lw=0.8)
    ax.plot(g.cached, g.upd, "o", ms=3.5, color=UPD, label="update (copy was cached)")
    ax.plot(g.afterw, g.ins, "^", ms=3.5, color=INS, label="install (any write)")
    ax.set_xlabel("delete's misses that follow a write (%)")
    ax.set_ylabel("database reads saved (%)")
    ax.legend(frameon=False, fontsize=7, loc="upper left")
    fig.savefig(os.path.join(FIG, "fig_causes.pdf"))
    plt.close(fig)

# ------------------------------------------------ real memcached
pred = pd.read_csv(path("paper_wr", "prediction.csv")).set_index("cluster")
order = list(pred.index)
P = {"upd": 100 * (1 - pred.db_update / pred.db_delete), "ins": 100 * (1 - pred.db_allocate / pred.db_delete)}
SP = {"del": "memento+wait", "upd": "memento+updall+wait", "ins": "memento+alloc+wait", "ada": "memento+adapt+wait"}
f = path("paper_wr", "write_summary.csv")
t = pd.read_csv(f) if f else pd.DataFrame(columns=["workload", "spec", "rep"])
M, rows, reps = {"upd": {}, "ins": {}, "ada": {}}, [], []
lat = {}
for c in order:
    w = t[t.workload == "trace:c" + c[7:]]
    by = {k: w[w.spec == s].set_index("rep") for k, s in SP.items()}
    n = min(len(v) for v in by.values())
    if n == 0:
        continue
    reps.append(n)
    for k in M:
        M[k][c] = paired(100 * (1 - by[k].db_reads / by["del"].db_reads))
    lat[c] = {k: by[k].p99_ms.mean() for k in by}
    cell = lambda k: f"{M[k][c][0]:.1f}" + ("" if np.isnan(M[k][c][1]) else f" $\\pm$ {M[k][c][1]:.1f}")
    rows.append(f"{c[7:]} & {100 * pred.writes[c] / (pred.reads[c] + pred.writes[c]):.0f} & {by['del'].db_reads.mean():,.0f} & "
                f"{P['upd'][c]:.1f} & {cell('upd')} & {P['ins'][c]:.1f} & {cell('ins')} & {cell('ada')} & " +
                " & ".join(f"{lat[c][k]:.1f}" for k in ("del", "upd", "ins", "ada")) + " \\\\")
open(os.path.join(TEX, "write_mc_body.tex"), "w").write("\\newcommand{\\writemcrows}{" + "%\n" + "\n".join(rows) + "}\n")
have = len(M["ins"]) == len(order)
put("wrRuns", len(t) if len(t) else None, "memcached runs of the write-action study")
put("wrReps", min(reps) if have else None, "fewest runs per cluster and scheme")
nr = min(reps, default=0) if have else 0
put("wrRunsNote", f"Schemes are paired by run, and intervals are 95\\% Student-$t$ over {nr} runs" if nr > 1 else
    "This draft reports the first run of every cluster, and the repeats are in progress", "how many runs the memcached results rest on")
put("wrClusters", len(order), "clusters replayed on memcached")
for k, nm in (("upd", "Upd"), ("ins", "Ins")):
    gap = [abs(M[k][c][0] - P[k][c]) for c in M[k]]
    put(f"wr{nm}Within", sum(x <= 10 for x in gap) if have else None, f"{k}: clusters within 10 points of the prediction")
    put(f"wr{nm}Gap", f"{max(gap):.0f}" if have else None, f"{k}: largest gap, points")
    verdict("W1" if k == "ins" else "W2", sum(x <= 10 for x in gap) >= 8 if have else None,
            f"{sum(x <= 10 for x in gap)}/{len(gap)} within 10 points, largest gap {max(gap, default=0):.1f}")
ok = 0
for c in M["ins"]:
    m = {"del": 0.0, "upd": M["upd"][c][0], "ins": M["ins"][c][0]}
    p = {"del": 0.0, "upd": P["upd"][c], "ins": P["ins"][c]}
    ok += max(m.values()) - m[max(p, key=p.get)] <= 2
put("wrChoice", ok if have else None, "clusters where the action predicted best is measured best or within 2 points")
verdict("W3", ok >= 8 if have else None, f"{ok}/{len(M['ins'])}")
over = {c: 100 * ((1 - M["ada"][c][0] / 100) / min(1.0, *(1 - M[k][c][0] / 100 for k in ("upd", "ins"))) - 1) for c in M["ada"]}
put("wrAdaNear", sum(x <= 5 for x in over.values()) if have else None, "clusters where adaptive makes at most 5% more database reads than the best fixed action")
put("wrAdaOver", pct(max(over.values()), 1) if have else None, "largest excess of adaptive over the best fixed action")
worst = -min((v[0] for v in M["ada"].values()), default=0)
put("wrAdaWorst", pct(max(0, worst), 1) if have else None, "largest increase of adaptive over delete")
put("wrAdaMax", pct(max((v[0] for v in M["ada"].values()), default=0)) if have else None, "largest saving of adaptive")
verdict("W5", sum(x <= 5 for x in over.values()) >= 8 if have else None, f"{sum(x <= 5 for x in over.values())}/{len(over)} within 5%, {', '.join(f'{c[7:]}:{x:.1f}' for c, x in over.items())}")
verdict("W6", worst <= 2 if have else None, f"worst {worst:.1f}%")
if len(t):
    put("wrStale", int(t.stale.sum()), "stale reads, write-action runs")
    put("wrChecked", f"{t.checked.sum() / 1e6:.0f}", "checked reads, write-action runs, millions")
    put("wrFailed", int(t.write_errors.sum()), "writes reported as failed, write-action runs")
    put("wrPnnMax", f"{max((lat[c]['ins'] - lat[c]['del'] for c in lat), default=0):.1f}", "largest p99 increase of install over delete, ms")
    put("wrPnnMin", f"{max((lat[c]['del'] - lat[c]['ins'] for c in lat), default=0):.1f}", "largest p99 decrease of install below delete, ms")
    put("wrTimeouts", "no" if t.timeout_share.max() == 0 else "some", "whether any cache operation timed out")
    verdict("W4", t.stale.sum() == 0 if have else None, f"{int(t.stale.sum())} stale")
mg = []
for c in order:
    w = t[t.workload == "trace:c" + c[7:]]
    for k, col in (("del", "db_delete"), ("upd", "db_update"), ("ins", "db_allocate")):
        x = w[w.spec == SP[k]]
        if len(x):
            mg.append((abs(100 * (1 - x.hit.mean()) - 100 * pred[col][c] / pred.reads[c]), c, k))
full = len(mg) == 3 * len(order)
put("wrMissN", len(mg) if full else None, "cluster and action pairs with a measured and a predicted miss ratio")
put("wrMissSix", sum(x[0] <= 6 for x in mg) if full else None, "pairs whose miss ratios differ by at most 6 points")
put("wrMissGap", f"{max(mg)[0]:.0f}" if full else None, "largest difference of measured and predicted miss ratio, points")
put("wrInsTen", sum(v[0] >= 10 for v in M["ins"].values()) if have else None, "clusters where install saves >= 10% on memcached")
put("wrInsMax", pct(max((v[0] for v in M["ins"].values()), default=0)) if have else None, "largest saving of install on memcached")
put("wrInsWorst", pct(max(0, -min((v[0] for v in M["ins"].values()), default=0)), 1) if have else None, "largest increase of install over delete on memcached")
put("wrTimeout", pct(100 * t[t.spec.isin([SP["ins"], SP["ada"]])].timeout_share.max(), 1) if len(t) else None, "largest timeout share of a run that installs")
put("wrTimeoutDel", pct(100 * t[t.spec == SP["del"]].timeout_share.max(), 2) if len(t) else None, "largest timeout share of a run that deletes")
for m in ("wrStale", "wrChecked", "wrFailed", "wrPnnMax", "wrPnnMin"):
    if m not in macros:
        put(m, None, "pending")
if M["ins"]:
    fig, ax = plt.subplots(figsize=(3.3, 2.5))
    lo = min([0] + [v[0] for k in ("upd", "ins") for v in M[k].values()] + [P[k][c] for k in ("upd", "ins") for c in M[k]]) - 6
    ax.plot([lo, 104], [lo, 104], color=GREY, lw=0.8)
    for k, mk, col, lab in (("upd", "o", UPD, "update"), ("ins", "^", INS, "install")):
        ax.errorbar([P[k][c] for c in M[k]], [M[k][c][0] for c in M[k]], yerr=[0 if np.isnan(M[k][c][1]) else M[k][c][1] for c in M[k]],
                    fmt=mk, ms=4, lw=0.8, color=col, label=lab)
    ax.set_xlabel("predicted saving against delete (%)")
    ax.set_ylabel("measured on memcached (%)")
    ax.legend(frameon=False, fontsize=7.5)
    fig.savefig(os.path.join(FIG, "fig_write.pdf"))
    plt.close(fig)
# the first round, with every memcached process confined to one core
o = pd.read_csv(path("paper_wr_onecore", "write_summary.csv"))
og, ot = {"ins": [], "upd": []}, []
for c in order:
    w = o[o.workload == "trace:c" + c[7:]]
    by = {k: w[w.spec == s_].set_index("rep") for k, s_ in SP.items()}
    for k in og:
        og[k].append(abs(paired(100 * (1 - by[k].db_reads / by["del"].db_reads))[0] - P[k][c]))
    ot.append(paired(100 * (1 - by["ada"].db_reads / by["del"].db_reads))[0])
put("ocRuns", len(o), "write-action runs with one core per memcached")
put("ocInsWithin", sum(x <= 10 for x in og["ins"]), "one core: install within 10 points of the prediction")
put("ocUpdWithin", sum(x <= 10 for x in og["upd"]), "one core: update within 10 points of the prediction")
put("ocAdaWorst", pct(-min(ot), 1), "one core: largest increase of adaptive over delete")
put("ocStale", int(o.stale.sum()), "one core: stale reads")
put("ocPnn", f"{o[o.spec == SP['ins']].p99_ms.max():.0f}", "one core: largest p99 of installing, ms")
put("ocTimeout", pct(100 * o.timeout_share.max(), 1), "one core: largest timeout share of a run")
b = pd.read_csv(path("paper_wr_defaults", "write_summary.csv"))
b = b[(b.workload == "trace:c48") & (b.spec == SP["ins"])]
put("dfPnn", " and ".join(f"{v:.0f}" for v in sorted(b.p99_ms)), "cluster48, install, p99 of the two runs with memcached's defaults, ms")
put("dfFailed", f"{int(b.write_errors.sum()):,}", "cluster48, install, failed writes with the defaults")

# ------------------------------------------------ Zipf runs: update-all against hot-only and CoLA
z = pd.read_csv(path("paper_ud", "udz_summary.csv"))
zr = []
for key, (al, rd, rate) in {"Core": (0.99, 0.9, 20000), "One": (0.99, 0.99, 20000), "Five": (0.99, 0.95, 20000),
                            "Twenty": (0.99, 0.8, 20000), "Sat": (1.2, 0.9, 20000), "Load": (0.99, 0.9, 24000)}.items():
    g = z[(z.alpha == al) & (z.read == rd) & (z.rate == rate)]
    b = {s: v.set_index("rep").db_reads for s, v in g.groupby("spec")}
    m, hw = paired(100 * (1 - b["memento+updall"] / b["memento+upd"]))
    put(f"zu{key}", f"{m:.1f}", f"{key}: % fewer DB reads, every written key vs hot keys only")
    put(f"zu{key}CI", f"{hw:.1f}", f"{key}: half width")
    m, hw = paired(100 * (b["memento+updall+shed"] / b["cola"] - 1))
    put(f"zc{key}", f"{m:+.1f}".replace("-", "$-$").replace("+", "$+$"), f"{key}: DB reads of update+shedding relative to CoLA, %")
    put(f"zc{key}CI", f"{hw:.1f}", f"{key}: half width")
    zr.append((m, hw))
put("zcTies", sum(abs(m) <= hw for m, hw in zr), "configurations where update + shedding and CoLA are not separated")
put("zcWins", sum(m < -hw for m, hw in zr), "configurations where update + shedding reads less than CoLA")
put("zcLosses", sum(m > hw for m, hw in zr), "configurations where CoLA reads less")
put("zcN", len(zr), "Zipf configurations")
put("zStale", int(z.stale.sum()), "stale reads in the Zipf update runs")

cap = pd.read_json(path("paper_cap", "validation.jsonl"), lines=True)
half = cap[(cap.test == "fixed_rate") & (cap.rate == 1000)]
x = half[half.quota == "2.6%"].p99_ms / 1000
put("capPnnLow", f"{x.min():.1f}--{x.max():.1f}\\,s", "p99 at 1,000 gets/s under a 2.6% CPU quota")

for nm, q in (("mcc", ("paper_mc", "mc_overhead.csv")), ("emu", ("paper_final", "stale_overhead.csv"))):
    o = pd.read_csv(path(*q))
    o = o[(o.workload == "zipf") & (o.alpha == 0.99) & (o.spec == "memento")]
    put(f"{nm}DataMB", f"{o.cache_data_mb.mean():.0f}", f"{q[1]}: data held by the cache servers, MB (CH, Zipf 0.99)")

with open(os.path.join(OUT, "eval", "numbers_write.tex"), "w") as fh:
    fh.write("% Generated by chash/scripts/write_numbers.py -- do not edit.\n")
    fh.writelines(f"\\newcommand{{\\num{k}}}{{{v}\\xspace}}\n" for k, v in macros.items())
with open(os.path.join(OUT, "eval", "numbers_write.md"), "w") as fh:
    fh.write("| macro | value | meaning |\n|---|---|---|\n")
    fh.writelines(f"| `\\num{k}` | {v} | {notes[k]} |\n" for k, v in macros.items())

# Supplement: every cluster, held-out requests.
raw = pd.read_csv(path("paper_survey", "holdout.csv")).query("start == 'empty'")
cz = pd.read_csv(path("paper_survey", "causes.csv")).query("cache_frac == 0.25").set_index("cluster") if path("paper_survey", "causes.csv") else None
rows = []
for c in sorted(raw.cluster.unique(), key=lambda x: int(x[7:])):
    r0 = raw[(raw.cluster == c) & (raw.cache_frac == 0.25)].iloc[0]
    fw = "--"
    if cz is not None and c in cz.index and cz.db_delete[c] > 0:
        fw = f"{100 * (cz.miss_write_cached[c] + cz.miss_write_absent[c]) / cz.db_delete[c]:.1f}"
    cells = [c[7:], f"{100 * r0.writes / max(1, r0.reads + r0.writes):.1f}", fw]
    for fr in FR:
        s = h[(h.cluster == c) & (h.cache_frac == fr)]
        cells += [f"{s[k].iloc[0]:.1f}" for k in ("upd", "ins", "ada")] if len(s) else ["--"] * 3
    rows.append(" & ".join(cells) + " \\\\")
open(os.path.join(TEX, "write_clusters_body.tex"), "w").write("\\newcommand{\\writeclusterrows}{%\n" + "\n".join(rows) + "}\n")
