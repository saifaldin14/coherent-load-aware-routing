#!/usr/bin/env python3
"""Numbers, tables and figures of the write-action study (delete, update or install).

Usage: python3 scripts/write_numbers.py [<paper dir>]
Reads results/paper_survey/{explore,holdout,causes,norefill,policies,switch,margin_design}.csv
(simulation of the 54 Twitter clusters), meta.csv (applications at Meta), results/paper_wr (memcached runs and their predictions),
results/paper_wr_onecore (the first round of them),
results/paper_wr_defaults, results/paper_forward (later-window replay),
results/paper_ud (Zipf runs) and results/paper_cap.
Writes <paper>/eval/numbers_write.{tex,md}, the table bodies in <paper>/eval/tex and
<paper>/eval/figs/fig_{actions,causes,write,cores}.pdf. A value that cannot be computed yet is
"??". Prints every registered hypothesis with its outcome.
"""
import json
import os
import re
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


def minus(text):
    """A minus sign in front of negative numbers in table cells."""
    text = re.sub(r"(?<=& )-0\.0(?=[ $\\])", "0.0", text)
    return re.sub(r"(?<=& )-(?=[0-9])", "$-$", text)


def verdict(name, held, detail):
    print(f"{name}: " + ("pending" if held is None else ("held" if held else "FAILED") + f" ({detail})"))
    if re.fullmatch("[A-Z][1-6]", name):
        suffix = ("One", "Two", "Three", "Four", "Five", "Six")[int(name[1]) - 1]
        put("test" + name[0] + suffix, None if held is None else ("met" if held else "failed"), f"{name}: {detail}")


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


def compare_choices(prefix, rates, choices):
    """Compare a frozen choice and each constant to the same per-cluster minimum."""
    rates = rates.loc[choices.index, ["delete", "update", "install"]].copy()
    if rates.isna().any().any() or (rates.delete <= 0).any():
        raise ValueError(f"{prefix}: incomplete actions or zero delete denominator")
    best = rates.min(axis=1)
    rates["choice"] = [rates.at[k, a] for k, a in choices.items()]
    gaps = 100 * rates.sub(best, axis=0).div(rates.delete, axis=0)
    for action, gap in gaps.items():
        key = prefix + action.capitalize()
        put(key + "Exact", int((gap == 0).sum()), f"{prefix}: {action} matches best fixed mean, ties included")
        put(key + "Near", int((gap <= 2).sum()), f"{prefix}: {action} within two points")
        put(key + "Mean", f"{gap.mean():.2f}", f"{prefix}: {action} mean gap, points of delete's reads")
        put(key + "Max", f"{gap.max():.2f}", f"{prefix}: {action} maximum gap, points of delete's reads")
    return gaps


def compare_replays(reference, alternative, label):
    """Smallest possible worst gap for a single action shared by two replays."""
    left, right = reference[ACTS].align(alternative[ACTS], join="inner", axis=0)
    if left.empty or not left.index.is_unique:
        raise ValueError(f"{label}: expected a nonempty set of unique workload pairs")
    gaps = []
    for rates in (left, right):
        if not np.isfinite(rates).all().all() or (rates.db_delete <= 0).any():
            raise ValueError(f"{label}: missing data or zero baseline")
        gaps.append(100 * rates.sub(rates.min(axis=1), axis=0).div(rates.db_delete, axis=0))
    worst = np.maximum(gaps[0], gaps[1]).min(axis=1)
    shift = 100 * (left.db_allocate / left.db_delete - right.db_allocate / right.db_delete).abs()
    put(label + "Pairs", len(left), f"{label}: workloads eligible under both replays")
    for epsilon, word in ((1, "One"), (2, "Two"), (5, "Five")):
        put(label + word, int((worst > epsilon).sum()), f"{label}: no shared action within {epsilon} points of both minima")
    put(label + "Shift", int((shift >= 10).sum()), f"{label}: installation saving changes by at least ten points")
    put(label + "Max", f"{shift.max():.1f}", f"{label}: largest absolute change in install saving (points)")


def complete_rounds(frame, workloads, specs, prefix):
    """Keep the maximal balanced prefix; only the last round may be in progress."""
    expected = {(w, s) for w in workloads for s in specs}
    rounds = 0
    for rep, group in frame.groupby("rep"):
        seen = set(zip(group.workload, group.spec))
        if rep != rounds or len(seen) != len(group) or not seen <= expected:
            raise ValueError(f"{prefix}: missing, duplicate or unexpected run in round {rep}")
        if seen == expected:
            rounds += 1
    if not rounds:
        raise ValueError(f"{prefix}: no complete round")
    put(prefix + "Recorded", len(frame), f"{prefix}: all recorded runs before selecting complete rounds")
    put(prefix + "Rounds", rounds, f"{prefix}: complete rounds included in comparisons")
    put(prefix + "CheckedAll", f"{int(frame.checked.sum()):,}".replace(",", "{,}"), f"{prefix}: reads checked in the entire snapshot")
    put(prefix + "StaleAll", int(frame.stale.sum()), f"{prefix}: stale reads in the entire snapshot")
    put(prefix + "FailedAll", int(frame.write_errors.sum()), f"{prefix}: failed writes in the entire snapshot")
    return frame[frame.rep < rounds].copy()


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
verdict("R1", rok, "P1-P3 with causal sizes and TTLs, 25% cache")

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

# ------------------------------------------------ choosing offline, ablation, total database load, when to use which action
def held(fr):
    """Held-out savings of one cache size, with the action the design part of the same cluster suggests."""
    x = summary(path("paper_survey", "holdout.csv")).query("cache_frac == @fr").set_index("cluster")
    d = pd.read_csv(path("paper_survey", "explore.csv")).query("start == 'empty' and cache_frac == @fr").set_index("cluster")
    x["pick"] = d.loc[x.index, ACTS].idxmin(axis=1)
    x["off"] = [100 * (1 - x.loc[k, x.pick[k]] / x.db_delete[k]) for k in x.index]
    return x


for fr, nm in FR.items():
    x = held(fr)
    put(f"ofNear{nm}", int((x.best - x.off <= 2).sum()), f"{fr}: action chosen on the design part is within 2 points of the best on the held-out part")
    put(f"ofWorst{nm}", pct(max(0, -x.off.min()), 1), f"{fr}: its largest increase over delete")
    put(f"ofGap{nm}", f"{(x.best - x.off).max():.1f}", f"{fr}: its largest gap to the best action, points")
    put(f"ofSave{nm}", int((x.off >= 10).sum()), f"{fr}: clusters where it saves >= 10%")
    put(f"ofHurt{nm}", int((x.off <= -1).sum()), f"{fr}: clusters where it is >= 1% worse than delete")
    put(f"ofMed{nm}", pct(x.off.median(), 1), f"{fr}: its median saving")
    put(f"insNear{nm}", int((x.best - x.ins <= 2).sum()), f"{fr}: always installing is within 2 points of the best")
    put(f"updNear{nm}", int((x.best - x.upd <= 2).sum()), f"{fr}: always updating is within 2 points of the best")
    put(f"delNear{nm}", int((x.best <= 2).sum()), f"{fr}: always deleting is within 2 points of the best")
x = held(0.25)
lose = x.best - x.upd.clip(lower=0)
put("abUpdDel", int((lose > 2).sum()), "25%: clusters where the better of update and delete is > 2 points below the best action")
put("abUpdDelMax", f"{lose.max():.1f}", "25%: largest such loss, points")
lose = x.best - x.ins.clip(lower=0)
put("abInsDel", int((lose > 2).sum()), "25%: clusters where the better of install and delete is > 2 points below the best action")
put("abInsDelMax", f"{lose.max():.1f}", "25%: largest such loss, points")
w = x[["w_delete", "w_update", "w_allocate"]]
put("mixN", int(((w.div(w.sum(axis=1), axis=0) >= 0.05).sum(axis=1) >= 2).sum()), "25%: clusters where the adaptive policy used two or more actions for >= 5% of the writes each")
tot = 100 * (x.db_delete - x.db_delete * (1 - x.best / 100)) / (x.db_delete + x.writes)
put("totMed", pct(tot.median(), 1), "25%: median reduction of all database requests, reads and writes, by the best action")
put("totTen", int((tot >= 10).sum()), "25%: clusters where the best action saves >= 10% of all database requests")
put("totMax", pct(tot.max()), "25%: largest reduction of all database requests by the best action")
a = pd.read_csv(path("paper_survey", "holdout.csv")).query("start == 'empty' and cache_frac == 0.25")
put("wsThirty", int((a.writes > 0.3 * (a.reads + a.writes)).sum()), "clusters where writes are over 30% of the requests, refills removed")
put("wsN", len(a), "clusters simulated")
if path("paper_survey", "causes.csv"):
    cs = summary(path("paper_survey", "causes.csv")).query("cache_frac == 0.25").set_index("cluster")
    share = 100 * (cs.miss_write_cached + cs.miss_write_absent) / cs.db_delete
    put("caN", len(cs), "clusters in the summary of the design part, 25%")
    x["share"] = share.reindex(x.index)
    put("biNoShare", int(x.share.isna().sum()), "held-out clusters without a share from the design part")
    for nm, lo, hi in (("Lo", 0, 10), ("Mid", 10, 50), ("Hi", 50, 101)):
        b = x[(x.share >= lo) & (x.share < hi)]
        put(f"bi{nm}N", len(b), f"clusters whose share of misses after a write is in [{lo}, {hi}) %")
        put(f"bi{nm}Best", f"{b.best.median():.1f}", f"[{lo}, {hi}): median saving of the best action, held-out, %")
        put(f"bi{nm}BestMax", f"{b.best.max():.1f}", f"[{lo}, {hi}): largest saving of the best action, held-out, %")
        for k, kn in (("upd", "Upd"), ("ins", "Ins")):
            put(f"bi{nm}{kn}Min", f"{b[k].min():.1f}".replace("-", "$-$"), f"[{lo}, {hi}): smallest saving of {k}, held-out, %")
            put(f"bi{nm}{kn}Max", f"{b[k].max():.1f}", f"[{lo}, {hi}): largest saving of {k}, held-out, %")
b = [l.split() for l in open(path("paper_cost", "shadow_bench.txt")) if l.startswith("BenchmarkAccess")]
ns, by = np.mean([float(l[2]) for l in b]), np.mean([float(l[4]) for l in b])
put("shNs", f"{ns / 1000:.2f}", "processor time of the three shadow caches per sampled request, microseconds")
put("shCpu", f"{100 * 20000 / 32 * ns / 1e9:.2f}\\%", "share of a core at 20,000 requests/s and a 1/32 sample")
put("shEntry", f"{by:.0f}", "memory of a shadow cache per key it holds, bytes")
put("shKey", f"{3 * by / 32:.1f}", "memory of the three shadow caches per key in the real cache, bytes")
put("shNet", f"{20000 / 32 * 24 / 1000:.0f}", "sampled records sent to the controller at 20,000 requests/s, KB/s (24 bytes each)")

# ------------------------------------------------ Meta, object-level policies, a workload that changes
def savings(d):
    """As summary(), for the output of tracetool -policies."""
    d = d[(d.reads >= 0.01 * (d.reads + d.writes)) & (d.db_delete >= 0.01 * d.reads)].copy()
    for a, n in (("db_update", "upd"), ("db_allocate", "ins"), ("db_adaptive", "ada")):
        d[n] = 100 * (1 - d[a] / d.db_delete)
    d["best"] = 100 * (1 - d[ACTS].min(axis=1) / d.db_delete)
    d["share"] = 100 * (d.miss_write_cached + d.miss_write_absent) / d.db_delete
    for c in [c for c in d.columns if c.startswith("obj_")]:
        d[c] = 100 * (1 - d[c] / d.db_delete)
    return d


META = pd.read_csv(path("paper_survey", "meta.csv"), dtype={"cluster": str})
META["app"], META["part"] = META.cluster.str[:-2], META.cluster.str[-1]
TW = pd.read_csv(path("paper_survey", "policies.csv"))


def meta(fr, part="1"):
    return savings(META[(META.cache_frac == fr) & (META.part == part)]).set_index("app")


def meta_held(fr):
    x = meta(fr)
    d = META[(META.cache_frac == fr) & (META.part == "0")].set_index("app").loc[x.index]
    x["pick"] = d[ACTS].idxmin(axis=1)
    x["off"] = [100 * (1 - x.loc[k, x.pick[k]] / x.db_delete[k]) for k in x.index]
    x["dshare"] = 100 * (d.miss_write_cached + d.miss_write_absent) / d.db_delete
    return x


lg = open(path("paper_survey", "meta_split.txt")).read()
st = {k: int(v) for k, v in re.findall(r"(\w+):(\d+)", lg)}
put("mtRows", f"{st['rows'] / 1e6:.0f}", "Meta trace: rows, millions")
put("mtRequests", f"{(st['reads'] + st['writes']) / 1e9:.2f}", "Meta trace: reads and writes, billions, refills removed")
put("mtWrites", pct(100 * st["writes"] / (st["reads"] + st["writes"]), 1), "Meta trace: share of writes, refills removed")
put("mtRule", pct(100 * st["leaseByRule"] / st["leaseRows"], 1), "Meta trace: SET_LEASE rows that the rule for SET would also call refills")
put("mtSetRefill", pct(100 * st["setRefills"] / st["setRows"]), "Meta trace: SET rows the rule calls refills")
put("mtApps", META.app.nunique(), "Meta applications with >= 1M requests in both halves")

# Table: outcome of the actions at both companies.
body = []
for fr, nm in FR.items():
    t_, m_ = held(fr), meta_held(fr)
    put(f"mtN{nm}", len(m_), f"Meta, {fr}: applications in the summary")
    for k, kn, label in ((None, "Del", "always delete"), ("upd", "Upd", "always update"), ("ins", "Ins", "always install"),
                         ("off", "Of", "chosen offline"), ("ada", "Ada", "chosen online")):
        cells = []
        for d in (t_, m_):
            s = pd.Series(0.0, index=d.index) if k is None else d[k]
            near_, hurt = int((d.best - s <= 2).sum()), int((s <= -1).sum())
            cells += [str(near_)] + (["--"] * 4 if k is None else [str(int((s >= 10).sum())), str(hurt), pct(max(0, -s.min()), 1), pct(s.median(), 1)])
        put(f"mt{kn}Near{nm}", cells[5], f"Meta, {fr}, {label}: applications within 2 points of the best action")
        if k:
            put(f"mt{kn}Save{nm}", cells[6], f"Meta, {fr}, {label}: applications where it saves >= 10%")
            put(f"mt{kn}Hurt{nm}", cells[7], f"Meta, {fr}, {label}: applications where it is >= 1% worse than delete")
            put(f"mt{kn}Worst{nm}", cells[8], f"Meta, {fr}, {label}: largest increase over delete")
        head = {None: f"{int(100 * fr)}\\%", "upd": f"({len(t_)} / {len(m_)})"}.get(k, "")
        body.append(f"{head} & {label} & " + " & ".join(cells) + " \\\\")
    if fr < 0.5:
        body.append("\\midrule")
open(os.path.join(TEX, "actions_body.tex"), "w").write("\\newcommand{\\actionrows}{%\n" + minus("\n".join(body)) + "}\n")
t_, m_ = held(0.25), meta_held(0.25)
put("allN", len(t_) + len(m_), "25%: workloads of both companies")
put("allOf", int((t_.best - t_.off <= 2).sum() + (m_.best - m_.off <= 2).sum()), "25%: workloads where the offline choice is within 2 points of the best")
put("allAda", int((t_.best - t_.ada <= 2).sum() + (m_.best - m_.ada <= 2).sum()), "25%: workloads where the online policy is within 2 points of the best")
both = pd.concat([t_, m_], verify_integrity=True)
counts = both[ACTS]
minimum = counts.min(axis=1)
chosen = pd.Series([counts.at[k, a] for k, a in both.pick.items()], index=both.index)
qualified = counts.sub(minimum, axis=0).mul(100).le(2 * both.db_delete, axis=0).sum(axis=1)
put("allExact", int(chosen.eq(minimum).sum()), "25%: offline choice attains minimum measured miss count, including ties")
put("allGap", f"{(100 * (chosen - minimum) / both.db_delete).max():.2f}", "25%: maximum offline shortfall, points of delete's reads")
put("allEasy", int(qualified.eq(3).sum()), "25%: all three actions within two points")
put("allUnique", int(qualified.eq(1).sum()), "25%: just one action within two points")
put("allUniqueHit", int((qualified.eq(1) & chosen.eq(minimum)).sum()), "25%: unique qualifying action chosen offline")
put("upTen", int(((both.db_update - chosen) * 10 >= both.db_delete).sum()), "25%: offline choice saves at least ten points over update")
for d, fixed, co in ((t_, "ins", "Tw"), (m_, "upd", "Mt")):
    put(f"gain{co}", f"{(d.off - d[fixed]).mean():.2f}", f"25%: mean additional saving vs {fixed}, points, {co}")
    put(f"gainMax{co}", f"{(d.off - d[fixed]).max():.2f}", f"25%: largest additional saving vs {fixed}, points, {co}")
for k, kn in ((None, "Del"), ("upd", "Upd"), ("ins", "Ins")):
    put(f"all{kn}", sum(int((d.best - (0 if k is None else d[k]) <= 2).sum()) for d in (t_, m_)), f"25%: workloads of both companies where always {kn} is within 2 points of the best")
put("hoInsMaxQuarter", pct(t_.ins.max(), 1), "Twitter, 25%: largest saving of install")
put("mtOfGapMax", f"{max((x_.best - x_.off).max() for x_ in map(meta_held, FR)):.1f}", "Meta, all cache sizes: largest gap of the offline choice, points")
put("mtOfGap", f"{(m_.best - m_.off).max():.1f}", "Meta, 25%: largest gap of the offline choice, points")
put("mtBestMax", pct(m_.best.max()), "Meta, 25%: largest saving of any action")
d0 = meta(0.25, "0")
design_tw = e[e.cache_frac == 0.25].set_index("cluster")
compare_replays(design_tw, t_, "rankTwitter")
compare_replays(design_tw, o[o.cache_frac == 0.25].set_index("cluster"), "rankPreload")
compare_replays(design_tw, summary(path("paper_survey", "norefill.csv")).query("cache_frac == 0.25").set_index("cluster"), "rankRefill")
compare_replays(t_, rb[(rb.variant == "ttl") & (rb.cache_frac == 0.25)].set_index("cluster"), "rankExpiry")
compare_replays(d0, m_, "rankMeta")
put("mtDesignN", len(d0), "Meta, design part, 25%: applications in the summary")
put("mtHalf", int((d0.share >= 50).sum()), "Meta, design part: applications where at least half of delete's misses follow a write")
put("mtFew", int((m_.dshare < 10).sum()), "Meta: applications whose share (design part) is under 10%")
near_ = (m_.best - m_.off <= 2).sum()
verdict("M1", near_ >= 0.9 * len(m_), f"{near_}/{len(m_)}")
near_ = (m_.best - m_.ada <= 2).sum()
verdict("M2", near_ >= 0.9 * len(m_) and m_.ada.min() >= -2, f"{near_}/{len(m_)}, worst {m_.ada.min():.1f}%")
lo, hi = m_[m_.dshare < 10], m_[m_.dshare >= 50]
verdict("M3", lo.best.max() <= 10 and hi.ins.min() >= 5, f"under 10%: at most {lo.best.max():.1f}; from 50%: install at least {hi.ins.min():.1f} ({len(hi)} applications)")
verdict("M4", (m_.dshare < 10).sum() > len(m_) / 2, f"{(m_.dshare < 10).sum()}/{len(m_)}")

# Table: other readings of Meta's trace. The timing checks were added after V1 and V2.
VAR = pd.read_csv(path("paper_survey", "meta_variants.csv"), dtype={"cluster": str})
with open(path("paper_survey", "meta_prefix.txt")) as fh:
    prefix = {key: int(value) for key, value in re.findall(r"(\w+):(\d+)", fh.read())}
if prefix["rows"] != 1_000_000:
    raise ValueError("The labelled prefix audit requires exactly one million rows")
put("prefixLeases", f"{prefix['leaseRows']:,}".replace(",", "{,}"), "lease-fill rows in the first million records of day one")
put("prefixMain", pct(100 * prefix["leaseByRule"] / prefix["leaseRows"], 1), "prefix recall, main rule")
for v, key, suffix in (("same", "Same", "PrevOnly"), ("prior", "Prior", "LaterOnly")):
    put("prefix" + key, pct(100 * (prefix["leaseByRule"] - prefix["lease" + suffix]) / prefix["leaseRows"], 1),
        f"prefix recall, {v}")
timing_file = path("paper_survey", "meta_timing.csv")
if timing_file:
    timing = pd.read_csv(timing_file, dtype={"cluster": str})
    for v, key, suffix in (("same", "Same", "PrevOnly"), ("prior", "Prior", "LaterOnly")):
        selected_ids = timing.loc[timing.variant == v, "cluster"]
        if sorted(selected_ids) != sorted(META.loc[META.cache_frac == 0.25, "cluster"]):
            raise ValueError(f"Timing check {v} must contain each application and half exactly once")
        put("recall" + key, pct(100 * (st["leaseByRule"] - st["lease" + suffix]) / st["leaseRows"], 1),
            f"{v}: share of labelled lease fills matched by timing alone")
        put("matched" + key, pct(100 * (st["setRefills"] - st["set" + suffix]) / st["setRows"], 1),
            f"{v}: ordinary SET rows classified as refills")
    put("leaseTotal", f"{st['leaseRows'] / 1e6:.1f}", "labelled SET_LEASE rows in five days, millions")
    put("leaseAfter", pct(100 * st["leaseLaterOnly"] / st["leaseRows"], 1), "lease fill rows matched only by later rows in the same second")
    put("setTotal", f"{st['setRows'] / 1e6:.1f}", "ordinary SET rows in five days, millions")
    VAR = pd.concat([VAR, timing], ignore_index=True)
else:
    print("Timing sensitivity: prefix only; five-day comparison pending")
VAR["app"], VAR["part"] = VAR.cluster.str[:-2], VAR.cluster.str[-1]
body, variants = [], {}
original = META[(META.cache_frac == 0.25) & (META.part == "0")].set_index("app")
for v, label in (("", "Main rule"), ("same", "Same second"), ("prior", "Earlier rows"),
                 ("shuffled", "Shuffle"), ("nosets", "No sets"), ("allsets", "All sets")):
    if v in ("same", "prior") and not timing_file:
        continue
    src = META[META.cache_frac == 0.25] if v == "" else VAR[VAR.variant == v]
    x = savings(src[src.part == "1"]).set_index("app")
    d = src[src.part == "0"].set_index("app").loc[x.index]
    pick = d[ACTS].idxmin(axis=1)
    off = pd.Series([100 * (1 - x.loc[k, pick[k]] / x.db_delete[k]) for k in x.index], index=x.index)
    near_ = lambda s_: int((x.best - s_ <= 2).sum())
    wr = 100 * src[src.part == "1"].writes.sum() / (src[src.part == "1"].writes.sum() + src[src.part == "1"].reads.sum())
    # Train once with the main interpretation; evaluate without reselecting under the variant.
    frozen = original.loc[x.index, ACTS].idxmin(axis=1)
    transfer = pd.Series([100 * (1 - x.at[k, frozen[k]] / x.at[k, "db_delete"]) for k in x.index], index=x.index)
    body.append(f"{label} & {wr:.1f} & {len(x)} & {near_(0)} & {near_(x.upd)} & {near_(x.ins)} & {near_(off)} & {near_(transfer)} & {near_(x.ada)} \\\\")
    variants[v] = (near_(off), len(x), near_(0), near_(x.ins))
    if v:
        nm = {"same": "Same", "prior": "Prior", "shuffled": "Sh", "nosets": "No", "allsets": "Al"}[v]
        compare_replays(m_, x, "rank" + nm)
        if v == "allsets":
            common = m_.index.intersection(x.index)
            main = m_.loc[common]
            extreme = x.loc[common]
            flip = (main.upd - main.ins > 2) & (extreme.ins - extreme.upd > 2)
            put("rankReverse", int(flip.sum()), "Meta: update leads install by >2 points, then install leads by >2 under all ordinary SETs")
            put("rankChangedReads", int((main.reads != extreme.reads).sum()), "Meta: held-out read counts changed by reclassification")
            put("rankMainMedian", pct(main.ins.median(), 1), "Meta: median installation saving on common applications, main rule")
            put("rankAllMedian", pct(extreme.ins.median(), 1), "Meta: median installation saving on common applications, all ordinary SETs")
        if v == "prior":
            put("rankPriorMedian", pct(x.ins[m_.index.intersection(x.index)].median(), 1), "Meta: median installation saving on common applications, prior rows only")
        if v == "prior":
            later = pick.reindex(m_.index)
            if len(later.dropna()) != len(m_) or not pick.equals(x[ACTS].idxmin(axis=1)):
                raise ValueError("The text says that both halves lead to the same choice under prior rows")
            put("priorPicks", int((later == "db_allocate").sum()), "Meta, prior rows only: applications where the filter picks install")
            put("priorPicksNear", int((m_.best - m_.ins <= 2)[later == "db_allocate"].sum()), "of these, near best under the main rule")
        put(f"va{nm}Frozen", near_(transfer), f"Meta, {v}: near best keeping main interpretation's earlier choice")
        put(f"va{nm}N", len(x), f"Meta, {v}: applications in the summary")
        for k_, val in (("Del", near_(0)), ("Upd", near_(x.upd)), ("Ins", near_(x.ins)), ("Of", near_(off)), ("Ada", near_(x.ada))):
            put(f"va{nm}{k_}", val, f"Meta, {v}, {k_}: applications within 2 points of the best action")
        put(f"va{nm}Save", int((x.ins >= 10).sum()), f"Meta, {v}: applications where install saves >= 10%")
# The same comparison with the measured reads and the byte budget of the main rule in every variant.
anchored_file = path("paper_survey", "meta_anchored.csv")
if anchored_file:
    AN = pd.read_csv(anchored_file, dtype={"cluster": str})
    AN["app"], AN["part"] = AN.cluster.str[:-2], AN.cluster.str[-1]
    ref = META[META.cache_frac == 0.25].set_index("cluster").sort_index()
    base = AN[AN.variant == "main"].set_index("cluster").sort_index()
    if not base[ACTS + ["reads", "writes"]].equals(ref[ACTS + ["reads", "writes"]]):
        raise ValueError("The anchored main rule must reproduce meta.csv")
    for v, nm in (("same", "Same"), ("prior", "Prior"), ("nosets", "No"), ("allsets", "Al")):
        g = AN[AN.variant == v].set_index("cluster").sort_index()
        if not g.reads.equals(base.reads):
            raise ValueError(f"Anchored {v} must measure the reads of the main rule")
        x = savings(AN[(AN.variant == v) & (AN.part == "1")]).set_index("app")
        compare_replays(m_, x, "anch" + nm)
        common = m_.index.intersection(x.index)
        chosen = original.loc[common, ACTS].idxmin(axis=1)
        gap = pd.Series([x.at[k, "best"] - 100 * (1 - x.at[k, chosen[k]] / x.at[k, "db_delete"]) for k in common], index=common)
        put(f"anch{nm}Frozen", int((gap <= 2).sum()), f"anchored {v}: main interpretation's earlier choice within 2 points")
        put(f"anch{nm}FrozenMax", f"{gap.max():.1f}", f"anchored {v}: largest gap of that choice, points")
        put(f"anch{nm}Median", pct(x.ins[common].median(), 1), f"anchored {v}: median installation saving")
        dl = 100 * (x.db_delete[common] / m_.db_delete[common] - 1)
        put(f"anch{nm}Delete", pct(dl.median()), f"anchored {v}: median change in delete's database reads against the main rule")
        flip = (m_.upd - m_.ins > 2)[common] & (x.ins - x.upd > 2)[common]
        put(f"anch{nm}Reverse", int(flip.sum()), f"anchored {v}: update leads by >2 points under the main rule, install under the variant")
else:
    print("Anchored reconstructions: pending")
if any(k[0] != k[1] for k in variants.values()):
    raise ValueError("The text says that Fit is near best in every eligible application of every reading")
put("vaRows", {4: "four", 6: "six"}[len(variants)], "readings of Meta's trace in the variants table")
open(os.path.join(TEX, "variants_body.tex"), "w").write("\\newcommand{\\variantrows}{%\n" + "\n".join(body) + "}\n")
verdict("V1", all(variants[v][0] >= .9 * variants[v][1] for v in ("shuffled", "nosets", "allsets")), "offline coverage in each registered reconstruction")
verdict("V2", all(variants[v][2] > variants[v][3] for v in ("shuffled", "nosets")), "delete vs install, shuffled and no sets")

# Test the three-band shortcut separately from the registered comparison to delete.
t_["dshare"] = share.reindex(t_.index)
screen = pd.concat([t_, m_], verify_integrity=True)
if screen.dshare.isna().any():
    raise ValueError("Missing design-window miss share for the threshold analysis")
shortcut = screen.off.mask(screen.dshare < 10, 0).mask(screen.dshare >= 50, screen.ins)
put("shortcutNear", int((screen.best - shortcut <= 2).sum()), "25%: near-best count for delete / simulate / install shortcut")
put("shortcutGap", f"{(screen.best - shortcut).max():.2f}", "25%: largest shortcut shortfall, points")
put("caseFortyEightDesign", pct(-design_tw.at["cluster48", "ins"]), "Cluster 48, design window: additional database reads from installing rather than deleting")
put("caseFiftyExtra", f"{int(t_.at['cluster50', 'db_allocate'] - t_.at['cluster50', 'db_update']):,}".replace(",", "{,}"),
    "Cluster 50: additional database reads from installing rather than updating")
body = []
for lo, hi, label in ((0, 10, "under 10\\%"), (10, 50, "10--$<$50\\%"), (50, 101, "50\\% or more")):
    for d, co in ((t_, "Twitter"), (m_, "Meta")):
        b_ = d[(d.dshare >= lo) & (d.dshare < hi)]
        rng = lambda k: f"{b_[k].min():.1f} to {b_[k].max():.1f}".replace("-", "$-$")
        body.append(f"{label if co == 'Twitter' else ''} & {co} & {len(b_)} & {b_.best.median():.1f} & {rng('upd')} & {rng('ins')} \\\\")
open(os.path.join(TEX, "advice_body.tex"), "w").write("\\newcommand{\\advicerows}{%\n" + "\n".join(body) + "}\n")
put("mtLoBestMax", f"{m_[m_.dshare < 10].best.max():.1f}", "Meta: largest saving of any action where the share is under 10%")
put("mtHiN", int((m_.dshare >= 50).sum()), "Meta: applications whose share is at least 50%")
put("mtHiInsMin", f"{m_[m_.dshare >= 50].ins.min():.0f}", "Meta: smallest saving of install where the share is at least 50%")

# Table: object-level policies.
body, ob = [], {}
for d, co, cn in ((savings(TW[TW.cache_frac == 0.25]), "Twitter", "Tw"), (meta(0.25), "Meta", "Mt")):
    for k, label in (("obj_upd", "update or delete"), ("obj_ins", "install or delete")):
        for x_, xn in (("01", "0.1"), ("05", "0.5"), ("1", "1")):
            s = d[f"{k}_{x_}"]
            ob[(cn, k, x_)] = int((d.best - s <= 2).sum())
            body.append((cn, k, xn, ob[(cn, k, x_)], pct(max(0, -s.min()), 1), f"{s.mean():.1f}", (s - d.best).max()))
    put(f"ob{cn}Gain", f"{max(b_[6] for b_ in body if b_[0] == cn):.1f}", f"{co}, 25%: most that an object-level policy gains over the best whole-cache action, points")
    put(f"ob{cn}Mean", f"{d.best.mean():.1f}", f"{co}, 25%: mean saving of the best whole-cache action, %")
    for s, sn in ((d.off if "off" in d else (held(0.25) if cn == "Tw" else meta_held(0.25)).off, "Of"), (d.ada, "Ada")):
        put(f"ob{cn}{sn}Mean", f"{s.mean():.1f}", f"{co}, 25%: mean saving, {sn}")
put("obGain", f"{max(b_[6] for b_ in body):.2f}", "25%: most that an object-level rule gains over the best whole-cache action in any workload, points")
look = {(b_[0], b_[1], b_[2]): b_ for b_ in body}
rows_ = []
for k, label in (("obj_upd", "update or delete"), ("obj_ins", "install or delete")):
    for xn in ("0.1", "0.5", "1"):
        a_, b_ = look[("Tw", k, xn)], look[("Mt", k, xn)]
        if xn == "0.1":
            action = "Update" if k == "obj_upd" else "Install"
            for row in (a_, b_):
                put(f"ob{row[0]}{action}Low", row[5], f"{row[0]}: mean saving (%) of {label} at r = {xn}")
        rows_.append(f"{label if xn == '0.1' else ''} & {xn} & {a_[3]} & {a_[4]} & {a_[5]} & {b_[3]} & {b_[4]} & {b_[5]} \\\\")
open(os.path.join(TEX, "object_body.tex"), "w").write("\\newcommand{\\objectrows}{%\n" + minus("\n".join(rows_)) + "}\n")
d = savings(TW[TW.cache_frac == 0.25])
below = [int((d.best - d[f"obj_upd_{x_}"] > 2).sum()) for x_ in ("01", "05", "1")]
put("obLoseLo", min(below), "Twitter, 25%: clusters where the update-or-delete rule is > 2 points below the best action, fewest over r")
put("obLoseHi", max(below), "the same, most over r")
verdict("O1", min(below) >= 8, f"{below} of {len(d)}")
bi = d[["obj_ins_01", "obj_ins_05", "obj_ins_1"]].max(axis=1)
put("obInsNear", int((d.best - bi <= 2).sum()), "Twitter, 25%: clusters where install-or-delete at its best r is within 2 points of the best action")
required = int(np.ceil(0.9 * len(d)))
put("obInsTarget", required, "O2: minimum number of Twitter clusters needed to reach 90%")
verdict("O2", (d.best - bi <= 2).sum() >= required, f"{(d.best - bi <= 2).sum()}/{len(d)}")

# Table: sequences of two clusters.
sw = pd.read_csv(path("paper_survey", "switch.csv"))
c1 = c2 = 0
rows_, wins, SETTLE, FEW = [], 0, [], []
relative_excess = []
name = {"db_delete": "delete", "db_update": "update", "db_allocate": "install"}
for (a, b), g in sw.groupby(["first", "second"], sort=False):
    fz, after = g[g.block < 0][ACTS].sum().idxmin(), g[g.block >= 0]
    tot_, on = after[ACTS].sum(), after.db_adaptive.sum()
    c1 += on < tot_[fz]
    c2 += on <= 1.05 * tot_.min()
    if on > 1.05 * tot_.min():
        FEW.append(int(tot_.min()))
        relative_excess.append(100 * (on / tot_.min() - 1))
    if tot_[fz] > tot_.min():
        wins += on < tot_[fz]
        act, want = after.action.to_numpy(), ACTS.index(tot_.idxmin())
        settle = next(i for i in range(len(act)) if (act[i:] == act[-1]).all())
        SETTLE.append(((settle + 1) / 10, name[ACTS[act[-1]]]))
        rows_.append(f"{a[7:]}, {b[7:]} & {name[fz]} & {name[tot_.idxmin()]} & {100 * (1 - on / tot_[fz]):.1f} & {(on - tot_.min()) / 1000:.1f} & {(settle + 1) / 10:.1f} & {name[ACTS[act[-1]]]} \\\\")
open(os.path.join(TEX, "switch_body.tex"), "w").write("\\newcommand{\\switchrows}{%\n" + "\n".join(rows_) + "}\n")
n_ = sw.groupby(["first", "second"]).ngroups
put("swCtwoFail", len(FEW), "sequences where the online policy is more than 5% above the best action for the second part")
put("swExcessLo", pct(min(relative_excess), 1), "C2 failures: minimum excess reads relative to the best fixed action")
put("swExcessHi", pct(max(relative_excess), 1), "C2 failures: maximum excess reads relative to the best fixed action")
put("swFewReads", f"{int(np.ceil(max(FEW) / 100) * 100)}", "in those, the best action's database reads in the second part are below this")
put("swFast", f"{max(x_ for x_, a_ in SETTLE if a_ == 'install'):.1f}", "million requests until the online policy keeps installing, slowest sequence")
put("swSlowLo", f"{min(x_ for x_, a_ in SETTLE if a_ != 'install'):.1f}", "million requests until it gives installing up, fastest")
put("swSlowHi", f"{max(x_ for x_, a_ in SETTLE if a_ != 'install'):.1f}", "the same, slowest")
put("swSame", n_ - len(rows_), "sequences where the action best on the first cluster is also the best on the second")
put("swN", n_, "sequences of two clusters")
put("swChange", len(rows_), "sequences where the action best on the first cluster is not the best on the second")
put("swWins", wins, "of those, sequences where the online policy makes fewer database reads than the frozen choice")
put("swCone", int(c1), "sequences where the online policy makes fewer database reads than the frozen choice")
put("swCtwo", int(c2), "sequences where it is within 5% of the best action for the second part")
verdict("C1", c1 >= 15, f"{c1}/{n_}")
verdict("C2", c2 >= 15, f"{c2}/{n_}")

# Margin (design part).
mg_ = summary(path("paper_survey", "margin_design.csv")).query("cache_frac == 0.25")
for c, nm in (("ad_m0", "Zero"), ("ad_m2", "Two"), ("ad_m5", "Five"), ("ad_m10", "Ten")):
    put(f"mg{nm}", int((mg_.best - 100 * (1 - mg_[c] / mg_.db_delete) <= 2).sum()), f"design part, 25%: near best with margin {c}")

# Table: a closer look at some clusters.
sv1 = sv.set_index("cluster")
hq = pd.read_csv(path("paper_survey", "holdout.csv")).query("start == 'empty' and cache_frac == 0.25").set_index("cluster")
rows_ = []
for c, why in ((12, "written before the first read"), (43, "read, written and read again"), (50, "large values crowd each other out"),
               (8, "large values evicted before the read"), (48, "written values are rarely read"), (19, "few writes")):
    a, b = hq.loc[f"cluster{c}"], cs.loc[f"cluster{c}"]
    s = lambda k: 100 * (1 - a[k] / a.db_delete)
    rows_.append(f"{c} & {100 * a.writes / (a.reads + a.writes):.0f} & {sv1.mean_value_bytes[f'cluster{c}']:,.0f} & {100 * b.miss_write_cached / b.db_delete:.0f} & "
                 f"{100 * b.miss_write_absent / b.db_delete:.0f} & {s('db_update'):.1f} & {s('db_allocate'):.1f} & {why} \\\\".replace("& -", "& $-$"))
open(os.path.join(TEX, "cases_body.tex"), "w").write("\\newcommand{\\caserows}{%\n" + "\n".join(rows_) + "}\n")

# Supplement: every application, held-out part.
rows_ = []
allm = {fr: meta(fr) for fr in FR}
raw_ = META[(META.part == "1") & (META.cache_frac == 0.25)].set_index("app")
ds_ = META[(META.part == "0") & (META.cache_frac == 0.25)].set_index("app")
for a in sorted(raw_.index, key=int):
    x_ = ds_.loc[a]
    cells = [a, f"{100 * raw_.writes[a] / (raw_.reads[a] + raw_.writes[a]):.1f}", f"{100 * (x_.miss_write_cached + x_.miss_write_absent) / x_.db_delete:.1f}"]
    for fr in FR:
        cells += [f"{allm[fr].loc[a, k]:.1f}" for k in ("upd", "ins", "ada")] if a in allm[fr].index else ["--"] * 3
    rows_.append(" & ".join(cells) + " \\\\")
open(os.path.join(TEX, "meta_apps_body.tex"), "w").write("\\newcommand{\\metaapprows}{%\n" + minus("\n".join(rows_)) + "}\n")

# Figure: savings per workload at both companies.
fig, axs = plt.subplots(1, 2, figsize=(7.0, 2.4), gridspec_kw={"width_ratios": [52, 29], "wspace": 0.06}, sharey=True)
for ax, d, lab in ((axs[0], held(0.25), "Twitter cluster"), (axs[1], meta_held(0.25), "Meta application")):
    q = d.sort_values("best", ascending=False).reset_index()
    x = np.arange(len(q))
    ax.bar(x - 0.2, q.upd, 0.4, color=UPD, label="update")
    ax.bar(x + 0.2, q.ins, 0.4, color=INS, label="install")
    ax.plot(x, q.off, "_", color=ADA, ms=6, mew=1.3, label="chosen offline")
    ax.axhline(0, color="black", lw=0.6)
    ax.set_xlabel(lab)
    ax.set_xlim(-0.8, len(q) - 0.2)
axs[0].set_xticks(np.arange(len(held(0.25))), [c[7:] for c in held(0.25).sort_values("best", ascending=False).index], rotation=90, fontsize=5)
axs[1].set_xticks([])
axs[0].set_ylabel("database reads saved\nagainst delete (%)")
axs[0].legend(frameon=False, fontsize=7.5)
fig.savefig(os.path.join(FIG, "fig_actions.pdf"), bbox_inches="tight")
plt.close(fig)

# Figure: p99 per second when installing on cluster 43, one core against two.
fig, ax = plt.subplots(figsize=(3.3, 1.9))
for dr, lab, col in (("paper_wr_onecore", "one core", UPD), ("paper_wr", "two cores", INS)):
    s = pd.read_csv(path(dr, "write_seconds.csv"))
    s = s[(s.workload == "trace:c43") & (s.spec == "memento+alloc+wait") & (s.rep == 0)]
    ax.plot(s.t, s.p99_ms, color=col, lw=1.2, label=lab)
ax.set_xlabel("second of the measurement")
ax.set_ylabel("p99 (ms)")
ax.set_ylim(0, None)
ax.legend(frameon=False, fontsize=7.5)
fig.savefig(os.path.join(FIG, "fig_cores.pdf"))
plt.close(fig)

# ------------------------------------------------ real memcached
pred = pd.read_csv(path("paper_wr", "prediction.csv")).set_index("cluster")
order = list(pred.index)
P = {"upd": 100 * (1 - pred.db_update / pred.db_delete), "ins": 100 * (1 - pred.db_allocate / pred.db_delete)}
SP = {"del": "memento+wait", "upd": "memento+updall+wait", "ins": "memento+alloc+wait", "ada": "memento+adapt+wait"}
f = path("paper_wr", "write_summary.csv")
workloads = ["trace:c" + c[7:] for c in order]
t = complete_rounds(pd.read_csv(f), workloads, SP.values(), "wr")
M, rows, reps = {"upd": {}, "ins": {}, "ada": {}}, [], []
lat, MISS, LOAD = {}, {}, {}
for c in order:
    w = t[t.workload == "trace:c" + c[7:]]
    by = {k: w[w.spec == s].set_index("rep") for k, s in SP.items()}
    n = min(len(v) for v in by.values())
    if n == 0 or any(sorted(v.index) != list(range(n)) for v in by.values()):
        raise ValueError(f"{c}: unbalanced or duplicate networked replay rounds")
    reps.append(n)
    for k in M:
        M[k][c] = paired(100 * (1 - by[k].db_reads / by["del"].db_reads))
    lat[c] = {k: by[k].p99_ms.mean() for k in by}
    cell = lambda k: f"{M[k][c][0]:.1f}" + ("" if np.isnan(M[k][c][1]) else f"$\\pm${M[k][c][1]:.1f}")
    miss = {k: 100 * (1 - by[k].hit.mean()) for k in by}
    load = 100 * (1 - by["ada"].db_rate.mean() / by["del"].db_rate.mean())
    MISS[c], LOAD[c] = miss, load
    rows.append(f"{c[7:]} & {100 * pred.writes[c] / (pred.reads[c] + pred.writes[c]):.0f} & {by['del'].db_reads.mean():,.0f} & "
                f"{P['upd'][c]:.1f} & {cell('upd')} & {P['ins'][c]:.1f} & {cell('ins')} & {cell('ada')} & {load:.1f} & {miss['del']:.1f} & {miss['ada']:.1f} & " +
                " & ".join(f"{lat[c][k]:.1f}" for k in ("del", "upd", "ins", "ada")) + " \\\\")
open(os.path.join(TEX, "write_mc_body.tex"), "w").write("\\newcommand{\\writemcrows}{" + "%\n" + minus("\n".join(rows)) + "}\n")
have = len(M["ins"]) == len(order)
if len(set(reps)) != 1 or len(t) != len(order) * len(SP) * min(reps):
    raise ValueError("Use an equal number of complete rounds across the networked study")
put("wrRuns", len(t) if len(t) else None, "memcached runs of the write-action study")
put("wrReps", min(reps) if have else None, "fewest runs per cluster and scheme")
nr = min(reps, default=0) if have else 0
put("wrRunsNote", f"We pair by round and give 95\\% Student-$t$ half-widths for read savings over {nr} rounds" if nr > 1 else
    "This draft reports the first run of every cluster, and the repeats are in progress", "how many runs the memcached results rest on")
put("wrProvisional", "" if nr >= 5 else ", first run" if nr <= 1 else f", first {nr} runs", "marks the memcached verdicts until the campaign is complete")
put("wrClusters", len(order), "clusters replayed on memcached")
for k, nm in (("upd", "Upd"), ("ins", "Ins")):
    gap = [abs(M[k][c][0] - P[k][c]) for c in M[k]]
    put(f"wr{nm}Within", sum(x <= 10 for x in gap) if have else None, f"{k}: clusters within 10 points of the prediction")
    put(f"wr{nm}Gap", f"{max(gap):.0f}" if have else None, f"{k}: largest gap, points")
    verdict("W1" if k == "ins" else "W2", sum(x <= 10 for x in gap) >= 8 if have else None,
            f"{sum(x <= 10 for x in gap)}/{len(gap)} within 10 points, largest gap {max(gap, default=0):.1f}")
fixed_names = ["delete", "update", "install"]
forecast = pred[ACTS].rename(columns=dict(zip(ACTS, fixed_names)))
selected = forecast.idxmin(axis=1)
normalized = pd.DataFrame({
    "delete": 1.0,
    "update": {c: 1 - v[0] / 100 for c, v in M["upd"].items()},
    "install": {c: 1 - v[0] / 100 for c, v in M["ins"].items()},
})
if not have:
    raise ValueError("Same-window study requires all clusters and actions")
gaps = compare_choices("same", normalized, selected)
compare_replays(pred, normalized.rename(columns=dict(zip(fixed_names, ACTS))), "rankLive")
put("wrErrorsN", int(t.timeout_share.gt(0).sum()), "networked replay runs with at least one reported cache error")
put("wrErrorsPeak", pct(t.timeout_share.max() * 100, 3), "largest ratio of cache errors to proxy reads over all networked runs")
for c, word in (("cluster25", "TwentyFive"), ("cluster7", "Seven"), ("cluster52", "FiftyTwo")):
    put("wrPred" + word, pct(P["ins"][c], 1), f"{c}: predicted install saving vs delete")
    put("wrActual" + word, pct(M["ins"][c][0], 1), f"{c}: measured install saving vs delete")
ok = int((gaps.choice <= 2).sum())
reverse = forecast[fixed_names[::-1]].idxmin(axis=1)
put("wrTies", int((selected != reverse).sum()), "same-window: exact ties for the simulated minimum")
put("wrReverse", sum(gaps.at[c, a] <= 2 for c, a in reverse.items()), "same-window: within two points reversing tie order")
put("wrSevenGap", f"{gaps.at['cluster7', 'choice']:.2f}", "cluster 7: measured gap of first minimizer in prediction order")
put("wrChoice", ok if have else None, "clusters where the action predicted best is measured best or within 2 points")
verdict("W3", ok >= 8 if have else None, f"{ok}/{len(M['ins'])}")
fixed = {c: M[max(("upd", "ins"), key=lambda k: P[k][c])][c][0] if max(P["upd"][c], P["ins"][c]) > 0 else 0.0 for c in M["ins"]}
put("wrOffWorst", pct(max(0, -min(fixed.values(), default=0)), 1) if have else None, "largest increase over delete of the action predicted best")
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
put("wrLoadMax", pct(max(LOAD.values()), 0) if have else None, "largest reduction of all database requests by the adaptive policy")
put("wrLoadTen", sum(v >= 10 for v in LOAD.values()) if have else None, "clusters where the adaptive policy saves >= 10% of all database requests")
for c, nm in (("cluster12", "Twelve"), ("cluster32", "ThirtyTwo")):
    put(f"wrMiss{nm}Del", pct(MISS[c]["del"]) if c in MISS else None, f"{c}: share of reads that miss when deleting")
    put(f"wrMiss{nm}Ins", pct(MISS[c]["ins"], 1) if c in MISS else None, f"{c}: share of reads that miss when installing")
    put(f"wrLoad{nm}", pct(LOAD[c]) if c in LOAD else None, f"{c}: reduction of all database requests, adaptive")
ov = pd.read_csv(path("paper_wr", "write_overhead.csv"))
ov = ov[ov.rep < nr]
for k, s_ in SP.items():
    v = ov[ov.spec == s_].groupby("workload").mean(numeric_only=True)
    for col, nm, d in (("proxy_cpu", "Cpu", 2), ("cache_ops_per_request", "Ops", 2), ("proxy_net_mbps", "Net", 1), ("proxy_rss_mb", "Rss", 0)):
        put(f"co{nm}{k.capitalize()}", f"{v[col].mean():.{d}f}" if len(v) else None, f"{k}: {col}, mean over the clusters")

vd, vi = (ov[ov.spec == SP[k]].groupby("workload").mean(numeric_only=True) for k in ("del", "ins"))
put("coOpsMore", pct(100 * (vi.cache_ops_per_request.mean() / vd.cache_ops_per_request.mean() - 1)), "install against delete: more cache operations")
put("coNetMore", pct(100 * (vi.proxy_net_mbps.mean() / vd.proxy_net_mbps.mean() - 1)), "install against delete: more proxy traffic")

# Prospective replay: never use later outcomes to break a tie or select an action.
early = pd.read_csv(path("paper_forward", "early.csv")).set_index("cluster")
frozen = pd.read_csv(path("paper_forward", "choices.csv")).set_index("cluster").choice
expected = early[ACTS].idxmin(axis=1).map(dict(zip(ACTS, fixed_names)))
if not expected.equals(frozen) or not early.index.is_unique or set(frozen.index) != set(order):
    raise ValueError("Frozen action list does not match the ten early-window minima")
keys = ["workload", "rep", "spec"]
spec_names = dict(zip([SP[k] for k in ("del", "upd", "ins")], fixed_names))
fw = complete_rounds(pd.read_csv(path("paper_forward", "forward_summary.csv")), workloads, spec_names, "fw")
fw_rounds = fw.rep.nunique()
design = pd.MultiIndex.from_product([workloads, range(fw_rounds), spec_names], names=keys)
with open(path("paper_forward", "forward_manifest.jsonl")) as fh:
    attempts = pd.DataFrame(json.loads(line) for line in fh)
attempts = attempts[attempts.rep < fw_rounds]
completed = attempts[~attempts.outcome.str.startswith("retry:")].set_index(keys)
if not completed.index.sort_values().equals(design.sort_values()) or not fw.set_index(keys).index.sort_values().equals(design.sort_values()):
    raise ValueError("Forward replay requires exactly one result per cluster, round and action")
if not completed.outcome.eq("ok").all() or completed.dropped.sum() or not completed.seed.notna().all():
    raise ValueError("Inspect forward replay failures before interpreting the results")
if not completed.groupby(level=["workload", "rep"]).seed.nunique().eq(1).all():
    raise ValueError("Forward arrival seeds differ across actions in the same round")
fw["cluster"] = fw.workload.str.replace("trace:c", "cluster", regex=False)
fw["action"] = fw.spec.map(spec_names)
wide = fw.pivot(index=["cluster", "rep"], columns="action", values=["db_reads", "db_rate", "p99_ms"])
if wide.isna().any().any() or (wide.db_reads.delete <= 0).any():
    raise ValueError("Incomplete forward measurements or nonpositive baseline")
ratios = wide.db_reads.div(wide.db_reads.delete, axis=0)
mean_rates = ratios.groupby(level="cluster").mean()[fixed_names]
gaps = compare_choices("fw", mean_rates, frozen)
advantage = []
for cluster in frozen.index:
    remaining = gaps.drop(index=cluster).mean()
    advantage.append(remaining[fixed_names].min() - remaining.choice)
put("fwSensitivityLo", f"{min(advantage):.2f}", "smallest mean advantage over best constant omitting one cluster at a time")
put("fwSensitivityHi", f"{max(advantage):.2f}", "largest mean advantage over best constant omitting one cluster at a time")
put("fwSensitivityWins", sum(x > 0 for x in advantage), "leave-one-cluster-out comparisons favoring early selection")
put("fwRuns", len(fw), "later-window memcached runs")
put("fwChecked", f"{int(fw.checked.sum()):,}".replace(",", "{,}"), "later-window reads checked")
put("fwStale", int(fw.stale.sum()), "later-window stale reads")
put("fwErrors", int(fw.write_errors.sum() + fw.unchecked.sum() + fw.malformed.sum()), "failed writes and unchecked or malformed reads")
put("fwRetries", len(attempts) - len(fw), "later-window generator retries")
put("fwTies", int((early[ACTS].eq(early[ACTS].min(axis=1), axis=0).sum(axis=1) > 1).sum()), "early-window ties for first place")
verdict("F1", (gaps.choice <= 2).sum() >= 8, f"{(gaps.choice <= 2).sum()}/{len(gaps)}")
verdict("F2", gaps.choice.mean() < gaps[fixed_names].mean().min(), f"mean gap in points: {gaps.mean().to_dict()}")
verdict("F3", fw[["stale", "write_errors", "unchecked", "malformed"]].to_numpy().sum() == 0 and fw.checked.sum() > 0,
        f"{fw.stale.sum()} stale, {macros['fwErrors']} failed or unchecked/malformed")
rows = []
for cluster, action in frozen.items():
    trial = wide.loc[cluster]
    saving = 100 * (1 - ratios.loc[cluster])
    cells = []
    for name in ("update", "install"):
        mean, halfwidth = paired(saving[name])
        cells.append(f"{mean:.1f}" if fw_rounds == 1 else f"{mean:.1f}$\\pm${halfwidth:.1f}")
    total = 100 * (1 - trial.db_rate[action] / trial.db_rate.delete)
    latency = trial.p99_ms[action] - trial.p99_ms.delete
    rows.append(" & ".join([cluster[7:], action, mean_rates.loc[cluster].idxmin(), f"{trial.db_reads.delete.mean():,.0f}",
                            *cells, f"{gaps.at[cluster, 'choice']:.2f}", f"{total.mean():.1f}", f"{latency.mean():.2f}"]) + r" \\")
with open(os.path.join(TEX, "forward_body.tex"), "w") as fh:
    fh.write("\\newcommand{\\forwardrows}{%\n" + minus("\n".join(rows)) + "}\n")

# The networked transitions are evaluated separately from the simulated switches.
if path("paper_sw", "switch_summary.csv"):
    live = pd.read_csv(path("paper_sw", "switch_summary.csv"))
    seconds = pd.read_csv(path("paper_sw", "switch_seconds.csv"))
    orders = ["trace:c48to12", "trace:c12to48"]
    live = complete_rounds(live, orders, SP.values(), "live")
    nlive = live.rep.nunique()
    seconds = seconds[seconds.rep < nlive]
    live_design = pd.MultiIndex.from_product([orders, range(nlive), SP.values()], names=keys)
    if not live.set_index(keys).index.sort_values().equals(live_design.sort_values()):
        raise ValueError("Live switch study requires both orders and all four actions in every scored round")
    periods = seconds.assign(read_rate=seconds.db_rate - seconds.db_writes).pivot(index=keys, columns="t", values="read_rate")
    if not periods.index.sort_values().equals(live_design.sort_values()) or list(periods) != list(range(90)) or periods.isna().any().any():
        raise ValueError("Missing live switch seconds or database counters")
    rates = pd.DataFrame({"early": periods.loc[:, :24].mean(axis=1), "whole": live.set_index(keys).db_reads,
                          "late": periods.loc[:, 60:89].mean(axis=1)}).groupby(level=["workload", "spec"]).mean()
    improvements, excesses = [], []
    for order_key, suffix in zip(orders, ("ToTwelve", "ToFortyEight")):
        fixed_rates = rates.loc[order_key].loc[list(spec_names)]
        before, after = fixed_rates.early.idxmin(), fixed_rates.late.idxmin()
        online = rates.loc[(order_key, SP["ada"])]
        saving = 100 * (1 - online.whole / fixed_rates.at[before, "whole"])
        excess = 100 * (online.late / fixed_rates.at[after, "late"] - 1)
        improvements.append(saving)
        excesses.append(excess)
        put("liveBefore" + suffix, spec_names[before], f"{order_key}: best fixed action in the first 25 s")
        put("liveAfter" + suffix, spec_names[after], f"{order_key}: best fixed action in the final 30 s")
        put("liveSave" + suffix, pct(saving, 1), f"{order_key}: online saving vs frozen over 90 s")
        put("liveOver" + suffix, pct(excess, 1), f"{order_key}: online excess vs best fixed in final 30 s")
    put("liveStale", int(live.stale.sum()), "live workload switches: stale reads")
    put("liveRuns", len(live), "live switch runs in balanced rounds")
    put("liveWin", sum(v > 0 for v in improvements), "orders where online beats frozen")
    put("liveNear", sum(v <= 5 for v in excesses), "orders within 5% of best fixed rate in final 30 s")
    verdict("L1", min(improvements) > 0, f"savings over frozen: {improvements}")
    verdict("L2", max(excesses) <= 5, f"final excess: {excesses}")
    verdict("L3", live.stale.sum() == 0, f"{live.stale.sum()} stale among {live.checked.sum()} checked reads")
else:
    print("L1-L3: pending; no live switch data in this snapshot")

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
    # A leading hyphen would print as a hyphen in running text.
    fh.writelines("\\newcommand{\\num%s}{%s\\xspace}\n" % (k, re.sub(r"^-(?=[0-9])", r"\\ensuremath{-}", v)) for k, v in macros.items())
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
open(os.path.join(TEX, "write_clusters_body.tex"), "w").write("\\newcommand{\\writeclusterrows}{%\n" + minus("\n".join(rows)) + "}\n")
