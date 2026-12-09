#!/usr/bin/env python3
"""Analysis of the paper evaluation (Phase 6).

Reads results/paper/<exp>_summary.csv and <exp>_seconds.csv (copied from the
cluster) and writes Markdown tables and figures to ../paper/eval/.

For every comparison it reports mean +- 95% CI over repetitions and the
difference between the selective router ("sel") and the best baseline
(lowest mean database load among the published-scheme baselines), with a
Welch 95% CI of the difference. Gate 2 counts a win when that CI excludes 0.
"""
import math
import os
import sys

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt  # noqa: E402
import numpy as np  # noqa: E402
import pandas as pd  # noqa: E402
from scipy import stats  # noqa: E402

RES = sys.argv[1] if len(sys.argv) > 1 else "results/paper"
OUT = sys.argv[2] if len(sys.argv) > 2 else "../paper/eval"
os.makedirs(OUT, exist_ok=True)
FIG = os.path.join(OUT, "figs")
os.makedirs(FIG, exist_ok=True)

# Baselines that exist as published designs (plus our "+shed" extensions,
# reported separately as strengthened baselines).
PUBLISHED = ["memento", "ring-v100", "chbl-e0.25", "pegasus", "dchoices", "pkg"]
STRENGTHENED = ["memento+shed", "chbl-e0.25+shed", "memento+upd", "memento+adm", "pegasus+upd", "evcache"]
OURS = ["pk", "sel2s", "sel3", "sel2", "sel"]  # first present is the headline design
NAMES = {
    "memento": "Memento (whole-key)", "ring-v100": "Ring (ketama)", "chbl-e0.25": "CH-BL (Envoy)",
    "pegasus": "Pegasus-style", "dchoices": "D-Choices", "pkg": "PKG",
    "memento+shed": "Memento+shed*", "chbl-e0.25+shed": "CH-BL+shed*", "memento+gutter": "Memento+Gutter",
    "sel": "Ours v1", "sel2": "Ours v2", "sel3": "Ours v3 (v2+coalesce+admission)",
    "memento+upd": "Memento+in-place update*", "pegasus+upd": "Pegasus-style+in-place update*", "memento+adm": "Memento+admission*",
    "sel-noshed": "Ours v1 w/o shedding", "sel-noprefix": "Ours v1 w/o write-cost stop",
    "oracle": "Oracle plan (v1 policy)", "pk": "Ours: per-key treatment", "pk-oracle": "Per-key oracle plan",
    "evcache": "EVCache-style (2 copies, write-all)*", "sel2s": "Ours v2 w/o stop-fill stage",
    "chbl-e0.25+naive": "CH-BL, primary-only invalidation", "dchoices+naive": "D-Choices, primary-only invalidation",
    "pkg+naive": "PKG, primary-only invalidation", "pkg": "PKG",
}
lines = []


def load(exp):
    p = os.path.join(RES, f"{exp}_summary.csv")
    if not os.path.exists(p):
        return None
    d = pd.read_csv(p)
    return d if len(d) else None


def ci(x):
    x = np.asarray(x, float)
    x = x[~np.isnan(x)]
    if len(x) < 2:
        return (x.mean() if len(x) else math.nan), math.nan
    return x.mean(), stats.t.ppf(0.975, len(x) - 1) * x.std(ddof=1) / math.sqrt(len(x))


def diff_ci(a, b):
    """Mean of a-b (relative to mean b) with Welch 95% CI, in percent."""
    a, b = np.asarray(a, float), np.asarray(b, float)
    if len(a) < 2 or len(b) < 2:
        return math.nan, math.nan, math.nan
    d = a.mean() - b.mean()
    va, vb = a.var(ddof=1) / len(a), b.var(ddof=1) / len(b)
    se = math.sqrt(va + vb)
    df = (va + vb) ** 2 / ((va ** 2) / (len(a) - 1) + (vb ** 2) / (len(b) - 1)) if se > 0 else 1
    h = stats.t.ppf(0.975, max(df, 1)) * se
    m = b.mean()
    return 100 * d / m, 100 * (d - h) / m, 100 * (d + h) / m


def fmt(m, h, digits=0, pct=False):
    if pct:
        m, h = 100 * m, 100 * h
    if math.isnan(h):
        return f"{m:.{digits}f}"
    return f"{m:.{digits}f} ± {h:.{digits}f}"


def md_table(df):
    cols = list(df.columns)
    out = ["| " + " | ".join(cols) + " |", "|" + "---|" * len(cols)]
    for _, r in df.iterrows():
        out.append("| " + " | ".join(str(r[c]) for c in cols) + " |")
    return "\n".join(out)


gate = []  # (question, condition, diff, lo, hi)


def compare(d, group_cols, label, metric="db_rate", ours=None):
    """Per group: table of schemes and sel vs best published baseline."""
    rows = []
    for key, g in d.groupby(group_cols):
        key = key if isinstance(key, tuple) else (key,)
        cond = ", ".join(f"{c}={v}" for c, v in zip(group_cols, key))
        means = g.groupby("spec")[metric].mean()
        pubs = [s for s in PUBLISHED if s in means.index]
        strg = [s for s in STRENGTHENED + PUBLISHED if s in means.index]
        tab = []
        for spec, gs in g.groupby("spec"):
            m_db, h_db = ci(gs["db_rate"])
            m_hit, h_hit = ci(gs["hit"])
            m_to, h_to = ci(gs["timeout_share"])
            m_p99, h_p99 = ci(gs["p99_ms"])
            m_rho, _ = ci(gs["max_rho"])
            m_st, _ = ci(gs["stale_per_million"])
            m_ex, _ = ci(gs["extra_replicas"])
            m_by, _ = ci(gs["bypass_share"])
            tab.append({"scheme": NAMES.get(spec, spec), "DB req/s": fmt(m_db, h_db), "hit": fmt(m_hit, h_hit, 3),
                        "timeouts %": fmt(m_to, h_to, 1, pct=True), "p99 ms": fmt(m_p99, h_p99, 1),
                        "max load/μ": f"{m_rho:.2f}", "bypass %": f"{100 * m_by:.1f}",
                        "extra replicas": f"{m_ex:.1f}", "stale / 10⁶ reads": f"{m_st:.0f}", "_m": m_db})
        tab = pd.DataFrame(tab).sort_values("_m").drop(columns="_m")
        lines.append(f"\n**{label}: {cond}**\n")
        lines.append(md_table(tab))
        for o in ([ours] if ours else OURS):
            if o not in means.index or not pubs:
                continue
            best = means[pubs].idxmin()
            dd, lo, hi = diff_ci(g[g.spec == o][metric], g[g.spec == best][metric])
            lines.append(f"\n{NAMES.get(o, o)} vs best published baseline ({NAMES.get(best, best)}): {dd:+.1f}% "
                         f"[95% CI {lo:+.1f}, {hi:+.1f}]")
            beststr = means[strg].idxmin()
            dd2, lo2, hi2 = dd, lo, hi
            if beststr != best:
                dd2, lo2, hi2 = diff_ci(g[g.spec == o][metric], g[g.spec == beststr][metric])
                lines.append(f"; vs best including strengthened baselines ({NAMES.get(beststr, beststr)}): "
                             f"{dd2:+.1f}% [95% CI {lo2:+.1f}, {hi2:+.1f}]")
            # Gates compare each of our designs with the strongest baseline,
            # strengthened ones included.
            gate.append((NAMES.get(o, o), label, cond, NAMES.get(beststr, beststr), dd2, lo2, hi2))
            rows.append((cond, o, best, dd, lo, hi))
    return rows


def bar_figure(d, group_cols, fname, title, specs=None):
    groups = list(d.groupby(group_cols))
    if not groups:
        return
    specs = specs or [s for s in PUBLISHED + STRENGTHENED + ["sel", "sel2", "sel3", "oracle"] if s in set(d.spec)]
    fig, axes = plt.subplots(1, len(groups), figsize=(3.2 * len(groups), 3.2), sharey=False)
    axes = np.atleast_1d(axes)
    for ax, (key, g) in zip(axes, groups):
        ms, hs = [], []
        for s in specs:
            m, h = ci(g[g.spec == s]["db_rate"])
            ms.append(m)
            hs.append(0 if math.isnan(h) else h)
        colors = ["#c0392b" if s == "sel2" else ("#e59866" if s == "sel" else ("#7f8c8d" if s == "oracle" else "#5d7ea8"))
                  for s in specs]
        ax.bar(range(len(specs)), ms, yerr=hs, color=colors, capsize=2)
        ax.set_xticks(range(len(specs)))
        ax.set_xticklabels([NAMES.get(s, s) for s in specs], rotation=70, fontsize=7)
        key = key if isinstance(key, tuple) else (key,)
        ax.set_title(", ".join(f"{c}={v}" for c, v in zip(group_cols, key)), fontsize=8)
        ax.set_ylabel("database req/s", fontsize=8)
    fig.suptitle(title, fontsize=9)
    fig.tight_layout()
    fig.savefig(os.path.join(FIG, fname), dpi=150)
    plt.close(fig)
    lines.append(f"\n![{title}](figs/{fname})\n")


def timeseries(exp, group_cols, fname, title, event_at, specs):
    p = os.path.join(RES, f"{exp}_seconds.csv")
    if not os.path.exists(p):
        return None
    s = pd.read_csv(p)
    if not len(s):
        return None
    out = []
    for key, g in s.groupby(group_cols):
        fig, ax = plt.subplots(1, 2, figsize=(8, 2.8))
        for spec in specs:
            gs = g[g.spec == spec]
            if not len(gs):
                continue
            ts = gs.groupby("t")[["db_rate", "hit", "p99_ms", "cache_errors"]].mean()
            ax[0].plot(ts.index, ts.db_rate, label=NAMES.get(spec, spec), lw=1.2)
            ax[1].plot(ts.index, ts.p99_ms, lw=1.2)
            pre = gs[(gs.t >= event_at - 8) & (gs.t < event_at)]
            post = gs[(gs.t >= event_at) & (gs.t < event_at + 20)]
            per_rep = []
            for rep, gr in gs.groupby("rep"):
                b = gr[(gr.t >= event_at - 8) & (gr.t < event_at)].db_rate.mean()
                a = gr[(gr.t >= event_at) & (gr.t < event_at + 20)]
                per_rep.append((a.db_rate.mean(), a.db_rate.max(), a.hit.mean(), b))
            pr = np.array(per_rep)
            m_post, h_post = ci(pr[:, 0])
            out.append({"condition": ", ".join(str(k) for k in (key if isinstance(key, tuple) else (key,))),
                        "scheme": NAMES.get(spec, spec), "DB before": f"{pre.db_rate.mean():.0f}",
                        "DB after (20 s mean)": fmt(m_post, h_post), "DB peak": f"{pr[:, 1].mean():.0f}",
                        "hit after": f"{pr[:, 2].mean():.3f}", "p99 after ms": f"{post.p99_ms.mean():.1f}",
                        "_post": pr[:, 0].tolist(), "_spec": spec})
        for a in ax:
            a.axvline(event_at, color="k", ls=":", lw=0.8)
            a.set_xlabel("time (s)", fontsize=8)
        ax[0].set_ylabel("database req/s", fontsize=8)
        ax[1].set_ylabel("p99 latency (ms)", fontsize=8)
        ax[1].set_yscale("log")
        ax[0].legend(fontsize=6)
        k = key if isinstance(key, tuple) else (key,)
        fn = fname.replace(".png", "_" + "_".join(str(x) for x in k).replace("/", "") + ".png")
        fig.suptitle(f"{title} ({', '.join(str(x) for x in k)})", fontsize=9)
        fig.tight_layout()
        fig.savefig(os.path.join(FIG, fn), dpi=150)
        plt.close(fig)
        lines.append(f"\n![{title}](figs/{fn})\n")
    return pd.DataFrame(out)


lines.append("# Phase 6 evaluation: generated tables\n")
lines.append("Generated by `chash/scripts/paper_analyze.py`. Mean ± 95% CI over repetitions. "
             "\"*\" marks strengthened baselines (our shedding added to a published scheme).\n")

# RQ1/RQ2: steady state, synthetic
d = load("main")
if d is not None:
    lines.append("\n## RQ1–RQ2: steady state, Zipf workloads (16 servers, 4 proxies)\n")
    compare(d, ["alpha", "rate"], "Steady state")
    bar_figure(d, ["alpha", "rate"], "main_db.png", "Database load, Zipf, 6% writes")
d = load("skew12")
if d is not None:
    lines.append("\n## High skew, read-mostly (α = 1.2, 99% reads)\n")
    compare(d, ["alpha", "rate"], "High skew")
    bar_figure(d, ["alpha", "rate"], "skew12_db.png", "Database load, α=1.2, 99% reads")
d = load("trace")
if d is not None:
    lines.append("\n## Twitter production traces\n")
    compare(d, ["workload", "rate"], "Trace")
    bar_figure(d, ["workload", "rate"], "trace_db.png", "Database load, Twitter traces")
d = load("pg")
if d is not None:
    lines.append("\n## Real database (PostgreSQL on one core)\n")
    compare(d, ["alpha", "rate"], "PostgreSQL")
    compare(d, ["alpha", "rate"], "PostgreSQL p99", metric="p99_ms")

# RQ3: failures
f = timeseries("fail", ["event"], "fail_ts.png", "Failure of the hottest server", 10,
               ["memento", "memento+gutter", "chbl-e0.25", "pegasus", "pegasus+upd", "sel", "sel2"])
if f is not None and len(f):
    lines.append("\n## RQ3: failures of the server holding the hottest key\n")
    lines.append(md_table(f.drop(columns=["_post", "_spec"])))
    for cond, g in f.groupby("condition"):
        base = g[~g._spec.isin(OURS)]
        for o in OURS:
            ours = g[g._spec == o]
            if len(ours) and len(base):
                best = base.iloc[np.argmin([np.mean(x) for x in base._post])]
                dd, lo, hi = diff_ci(ours.iloc[0]._post, best._post)
                lines.append(f"\n{cond}: {NAMES.get(o, o)} vs best ({best.scheme}) DB after event {dd:+.1f}% [95% CI {lo:+.1f}, {hi:+.1f}]")
                gate.append((NAMES.get(o, o), "Failure", cond, best.scheme, dd, lo, hi))

# RQ4: proxies
d = load("proxies")
if d is not None:
    lines.append("\n## RQ4: number of proxies\n")
    compare(d, ["proxies"], "Proxies")
    fig, ax = plt.subplots(1, 2, figsize=(7, 2.8))
    for spec, g in d.groupby("spec"):
        t = g.groupby("proxies")[["db_rate", "max_rho"]].mean()
        ax[0].plot(t.index, t.db_rate, marker="o", label=NAMES.get(spec, spec))
        ax[1].plot(t.index, t.max_rho, marker="o")
    ax[0].set_xlabel("proxies")
    ax[1].set_xlabel("proxies")
    ax[0].set_ylabel("database req/s")
    ax[1].set_ylabel("max server load / μ")
    ax[0].legend(fontsize=7)
    fig.tight_layout()
    fig.savefig(os.path.join(FIG, "proxies.png"), dpi=150)
    plt.close(fig)
    lines.append("\n![proxies](figs/proxies.png)\n")

# RQ5: write ratio and coherence
d = load("writes")
if d is not None:
    m = load("main")
    if m is not None:
        m = m[(m.alpha == 0.99) & (m.rate == 20000) & (m.spec.isin(set(d.spec)))]
        d = pd.concat([d, m])
    lines.append("\n## RQ5: write ratio, invalidation cost and staleness\n")
    compare(d, ["read"], "Read ratio")
    t = d.groupby(["read", "spec"])[["invalidations_per_write", "stale_per_million", "fills_rejected_per_s"]].mean().round(2)
    lines.append("\n" + md_table(t.reset_index()))

# Ablations
d = load("ablation")
if d is not None:
    m = load("main")
    if m is not None:
        m = m[(m.alpha == 0.99) & (m.rate.isin(set(d.rate))) & (m.spec.isin(["sel", "memento+shed", "oracle", "memento"]))]
        d = pd.concat([d, m])
    lines.append("\n## Ablations (α = 0.99)\n")
    compare(d, ["alpha", "rate"], "Ablation")

# Flash crowd
f = timeseries("flash", ["alpha"], "flash_ts.png", "Popularity shift (new hot set at t=20 s)", 20,
               ["memento", "chbl-e0.25", "pegasus", "pegasus+upd", "sel", "sel2"])
if f is not None and len(f):
    lines.append("\n## Flash crowd\n")
    lines.append(md_table(f.drop(columns=["_post", "_spec"])))

# Decoupled write popularity (per-key treatment)
d = load("decoupled")
if d is not None:
    lines.append("\n## Decoupled write popularity (writes Zipf over a permutation correlated rho with reads)\n")
    compare(d, ["workload", "read"], "Decoupled")
    bar_figure(d, ["workload", "read"], "decoupled_db.png", "Database load, decoupled write popularity")

# Treatment mix chosen by the per-key planner
mix = []
for exp in ["main", "decoupled", "trace", "writes"]:
    p = os.path.join(RES, f"{exp}_extra.csv")
    if os.path.exists(p):
        x = pd.read_csv(p)
        x = x[x.spec.isin(["pk", "pk-oracle"])]
        if len(x):
            mix.append(x.groupby(["exp", "spec", "workload", "alpha", "rate", "read"])[["pk_N", "pk_D", "pk_U", "pk_R", "updates_per_write"]].mean().round(1).reset_index())
if mix:
    lines.append("\n## Per-key treatment mix (decision keys at the end of the run)\n")
    lines.append(md_table(pd.concat(mix)))

# S1: staleness of load-balanced routing vs number of proxies
d = load("stale")
if d is not None:
    lines.append("\n## S1: stale reads of load-balanced routing vs number of proxies (α = 0.99, 10% writes)\n")
    t = d.groupby(["spec", "proxies"]).stale_per_million.agg(["mean", "min", "max"]).round(0).reset_index()
    t["spec"] = t.spec.map(lambda s: NAMES.get(s, s))
    lines.append(md_table(t))
    p = os.path.join(RES, "stale_extra.csv")
    if os.path.exists(p):
        x = pd.read_csv(p)
        m = d.merge(x[["spec", "proxies", "rep", "spread_share"]], on=["spec", "proxies", "rep"])
        # Model (see phase6b doc): copies created by one proxy are invalidated
        # only by writes through proxies that know them; with primary-only
        # invalidation by none. Stale share of spread reads ~ (P-1)/P (local
        # tracking) or ~1 (primary only) when the key is written much more
        # often than evicted.
        def pred(r):
            if r.spec.endswith("+naive"):
                return 1e6 * r.spread_share
            if r.spec.startswith("chbl"):
                return 1e6 * r.spread_share * (r.proxies - 1) / r.proxies
            return float("nan")
        m["predicted"] = m.apply(pred, axis=1)
        t2 = m.groupby(["spec", "proxies"])[["spread_share", "stale_per_million", "predicted"]].mean().round(4).reset_index()
        lines.append("\nMeasured vs predicted (upper-bound model: every write lands between a fill and the next read):\n")
        lines.append(md_table(t2))

# Gates
lines.append("\n## Gate summary (each design vs the strongest baseline, strengthened ones included)\n")
g = pd.DataFrame(gate, columns=["design", "question", "condition", "best baseline", "diff %", "lo", "hi"])
if len(g):
    g["significant win"] = g.hi < 0
    g["significant loss"] = g.lo > 0
    for c in ["diff %", "lo", "hi"]:
        g[c] = g[c].round(1)
    lines.append(md_table(g))
    for des, gg in g.groupby("design"):
        lines.append(f"\n{des}: significant wins {int(gg['significant win'].sum())} of {len(gg)}; "
                     f"significant losses {int(gg['significant loss'].sum())}.")
with open(os.path.join(OUT, "phase6_tables.md"), "w") as fh:
    fh.write("\n".join(lines) + "\n")
print("\n".join(lines))
