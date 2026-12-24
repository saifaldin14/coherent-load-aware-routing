#!/usr/bin/env python3
"""Analysis of the coherent load-aware routing experiments (exp "stale").

Usage: python3 scripts/coh_analyze.py <results dir> <paper dir>
Writes <paper>/eval/coh_tables.md, <paper>/eval/tex/*.tex and
<paper>/eval/figs/coh_*.pdf.
"""
import os
import sys

import numpy as np
import pandas as pd
from scipy import stats

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt

RES = sys.argv[1] if len(sys.argv) > 1 else "results/paper_final"
OUT = sys.argv[2] if len(sys.argv) > 2 else "../paper"
TEX = os.path.join(OUT, "eval", "tex")
FIG = os.path.join(OUT, "eval", "figs")
os.makedirs(TEX, exist_ok=True)
os.makedirs(FIG, exist_ok=True)

FAMILY = {"cola": "CoLA (hot set)", "pegasus+upd": "CoLA (hot set)", "pegasus": "CoLA (hot set)", "chbl-e0.25": "CH-BL", "dchoices": "D-Choices",
          "pkg": "PKG", "memento": "CH (no load balancing)"}
MODE_ORDER = ["update + shedding", "update, no shedding", "delete, no shedding", "primary-only", "local tracking", "whole candidate set, c=2", "whole candidate set", "whole candidate set, c=4", "local tracking + shedding", "—", "shedding", "in-place updates", "in-place updates + shedding", "update-all", "update-all + shedding", "lease waiting", "shedding, lease waiting", "in-place updates, lease waiting", "in-place updates + shedding, lease waiting"]


def label(spec):
    if spec.endswith("+wait"):
        fam, mode = label(spec[:-5])
        return fam, ("lease waiting" if mode == "—" else mode + ", lease waiting")
    if spec == "memento+upd+shed":
        return FAMILY["memento"], "in-place updates + shedding"
    if spec == "cola":
        return FAMILY[spec], "update + shedding"
    if spec == "pegasus+upd":
        return FAMILY[spec], "update, no shedding"
    if spec == "pegasus":
        return FAMILY[spec], "delete, no shedding"
    if spec == "memento+upd":
        return FAMILY["memento"], "in-place updates"
    if spec == "memento+updall":
        return FAMILY["memento"], "update-all"
    if spec == "memento+updall+shed":
        return FAMILY["memento"], "update-all + shedding"
    if spec.endswith("+shed"):
        base = spec[:-5]
        return FAMILY.get(base, base), ("local tracking + shedding" if base != "memento" else "shedding")
    base, mode = spec, "local tracking"
    if spec.endswith("+naive"):
        base, mode = spec[:-6], "primary-only"
    elif "+coh" in spec:
        base, c = spec.split("+coh")
        mode = "whole candidate set" if c in ("", "3") else f"whole candidate set, c={c}"
    if base == "pkg" and mode == "local tracking":
        mode = "whole candidate set"  # PKG always invalidates both candidates
    if base == "memento":
        mode = "—"
    return FAMILY.get(base, base), mode


def load():
    p = os.path.join(RES, "stale_summary.csv")
    d = pd.read_csv(p)
    e = os.path.join(RES, "stale_extra.csv")
    if os.path.exists(e):
        x = pd.read_csv(e)
        keys = ["spec", "workload", "alpha", "rate", "read", "n", "proxies", "event", "rep"]
        d = d.merge(x[keys + ["spread_share"]], on=keys, how="left")
    d[["family", "mode"]] = d.spec.apply(lambda s: pd.Series(label(s)))
    d["stale_pct"] = d.stale / d.checked.clip(lower=1) * 100
    return d


def ci(x):
    x = np.asarray(x, float)
    x = x[~np.isnan(x)]
    if len(x) == 0:
        return np.nan, np.nan
    if len(x) == 1:
        return x[0], np.nan
    return x.mean(), stats.t.ppf(0.975, len(x) - 1) * x.std(ddof=1) / np.sqrt(len(x))


def f(m, h, digits=0):
    if np.isnan(m):
        return "—"
    s = f"{m:,.{digits}f}"
    return s if np.isnan(h) else f"{s} ± {h:,.{digits}f}"


METRICS = [("stale_per_million", "stale reads / 10⁶", 0), ("hit", "hit ratio", 3),
           ("db_reads", "DB reads/s", 0), ("p99_ms", "p99 (ms)", 1), ("max_rho", "max load ρ", 2),
           ("invalidations_per_write", "invalidations / write", 2)]


def table(d, title, md, texname):
    rows = []
    for (fam, mode), g in d.groupby(["family", "mode"]):
        r = {"routing": fam, "invalidation": mode, "runs": len(g)}
        for col, name, dg in METRICS:
            if col in g:
                r[name] = f(*ci(g[col]), dg)
        r["_o"] = (list(FAMILY.values()).index(fam) if fam in FAMILY.values() else 9,
                   MODE_ORDER.index(mode) if mode in MODE_ORDER else 5)
        rows.append(r)
    if not rows:
        if os.path.exists(os.path.join(TEX, texname)):
            os.remove(os.path.join(TEX, texname))
        return
    t = pd.DataFrame(rows).sort_values("_o").drop(columns="_o")
    md.append(f"\n### {title}\n")
    md.append("| " + " | ".join(t.columns) + " |")
    md.append("|" + "---|" * len(t.columns))
    for _, r in t.iterrows():
        md.append("| " + " | ".join(str(v) for v in r.values) + " |")
    cols = ["routing", "invalidation"] + [n for _, n, _ in METRICS]
    with open(os.path.join(TEX, texname), "w") as fh:
        fh.write("\\begin{tabular}{ll" + "r" * len(METRICS) + "}\n\\toprule\n")
        hdr = ["Routing", "Invalidation", "Stale/$10^6$", "Hit", "DB reads/s", "p99 (ms)", "Max $\\rho$", "Inv./write"]
        fh.write(" & ".join(hdr) + " \\\\\n\\midrule\n")
        last = None
        for _, r in t.iterrows():
            fam = r["routing"] if r["routing"] != last else ""
            last = r["routing"]
            vals = [fam, r["invalidation"]] + [str(r.get(n, "—")).replace("±", "$\\pm$") for _, n, _ in METRICS]
            fh.write(" & ".join(v.replace("—", "--") for v in vals) + " \\\\\n")
        fh.write("\\bottomrule\n\\end{tabular}\n")


OWNED = ("fresh_by_scheme", "core", "csize", "proxies1", "proxies8", "writes1", "writes5", "writes20", "trace_c34", "trace_c7",
         "skew12", "load24", "load_sweep", "model", "model_primary", "model_deployed",
         "mc_writes1", "mc_writes5", "mc_writes10", "mc_writes20", "mc_skew12")


def main():
    # Tables are rebuilt from scratch, so one whose data is missing shows as pending.
    for name in OWNED:
        if os.path.exists(os.path.join(TEX, name + ".tex")):
            os.remove(os.path.join(TEX, name + ".tex"))
    d = load()
    zipf = d[d.workload == "zipf"]
    base = zipf[(zipf.alpha == 0.99) & (zipf.rate == 20000)]
    md = ["# Coherent load-aware routing: results", "",
          "Generated by `scripts/coh_analyze.py` from `stale_*.csv`. Mean ± 95% CI over repetitions; "
          "stale = reads returning a version older than one acknowledged before the read began."]

    csz = base["mode"].str.startswith("whole candidate set, c=")
    table(base[(base.read == 0.9) & (base.proxies == 4) & ~csz], "Core: 4 proxies, α = 0.99, 10% writes, 20k req/s", md, "core.tex")
    table(base[(base.read == 0.9) & (base.proxies == 4) & (base["mode"].str.startswith("whole candidate set") | (base["mode"] == "local tracking")) & base.family.isin(["CH-BL", "D-Choices"])],
          "Candidate-set size c (4 proxies, 10% writes)", md, "csize.tex")
    for n in (1, 8):
        table(base[(base.read == 0.9) & (base.proxies == n) & ~csz], f"{n} prox{'y' if n == 1 else 'ies'}", md, f"proxies{n}.tex")
    for rd in (0.8, 0.95, 0.99):
        table(base[(base.read == rd) & (base.proxies == 4)], f"{round((1 - rd) * 100)}% writes, 4 proxies", md, f"writes{round((1-rd)*100)}.tex")
    for wl in sorted(set(d.workload) - {"zipf"}):
        table(d[(d.workload == wl) & (d.proxies == 4)], f"Trace {wl.split(':')[1]}, 4 proxies", md, f"trace_{wl.split(':')[1]}.tex")
    table(zipf[(zipf.alpha == 1.2) & (zipf.proxies == 4)], "α = 1.2, 4 proxies, 10% writes", md, "skew12.tex")
    table(zipf[(zipf.rate == 24000) & (zipf.proxies == 4)], "24k req/s, 4 proxies, 10% writes", md, "load24.tex")

    # Staleness vs proxies.
    s = base[(base.read == 0.9) & (base.family != "CH (no load balancing)")]
    if len(s):
        fig, ax = plt.subplots(figsize=(5, 3.2))
        for (fam, mode), g in s.groupby(["family", "mode"]):
            if mode.startswith("whole candidate set, c="):
                continue
            m = g.groupby("proxies").stale_per_million.mean()
            ls = {"primary-only": "-", "local tracking": "--"}.get(mode, ":")
            ax.plot(m.index, m.values + 1, ls, marker="o", label=f"{fam}, {mode}")
        ax.set_yscale("log")
        ax.set_xlabel("proxies")
        ax.set_ylabel("stale reads per 10⁶ (+1)")
        ax.legend(fontsize=6)
        fig.tight_layout()
        fig.savefig(os.path.join(FIG, "coh_proxies.pdf"))
        plt.close(fig)
        md.append("\n### Staleness vs number of proxies (α = 0.99, 10% writes)\n")
        t = s.groupby(["family", "mode", "proxies"]).stale_per_million.mean().round(0).unstack()
        md.append(t.to_markdown() if hasattr(t, "to_markdown") else str(t))

    # Staleness and cost vs write ratio.
    w = base[base.proxies == 4]
    if w.read.nunique() > 1:
        fig, axs = plt.subplots(1, 2, figsize=(7, 3))
        for (fam, mode), g in w.groupby(["family", "mode"]):
            if mode.startswith("whole candidate set, c="):
                continue
            m = g.groupby("read")[["stale_per_million", "db_reads"]].mean()
            x = (1 - m.index) * 100
            axs[0].plot(x, m.stale_per_million + 1, marker="o", label=f"{fam}, {mode}")
            axs[1].plot(x, m.db_reads, marker="o", label=f"{fam}, {mode}")
        axs[0].set_yscale("log")
        axs[0].set_xlabel("writes (%)")
        axs[0].set_ylabel("stale reads per 10⁶ (+1)")
        axs[1].set_xlabel("writes (%)")
        axs[1].set_ylabel("DB reads/s")
        axs[1].legend(fontsize=5)
        fig.tight_layout()
        fig.savefig(os.path.join(FIG, "coh_writes.pdf"))
        plt.close(fig)

    # Load sweep from the main experiment (α = 0.99, 6% writes, 4 proxies).
    mp = os.path.join(RES, "main_summary.csv")
    if os.path.exists(mp):
        m = pd.read_csv(mp)
        names = {"cola": "CoLA", "pegasus+upd": "CoLA, no shedding", "pegasus": "CoLA, delete, no shedding",
                 "memento+upd+shed": "CH, in-place updates + shedding", "memento+upd": "CH, in-place updates",
                 "memento+shed": "CH, shedding", "memento": "CH (no load balancing)",
                 "chbl-e0.25": "CH-BL (local tracking)", "chbl-e0.25+shed": "CH-BL (local tracking) + shedding",
                 "dchoices": "D-Choices (local tracking)"}
        m = m[(m.alpha == 0.99) & (m.read == 0.94) & m.spec.isin(list(names))]
        order = list(names)
        md.append("\n### Load sweep (main experiment: α = 0.99, 6% writes, 4 proxies)\n")
        md.append("| load | routing | runs | DB req/s | DB reads/s | hit | p99 (ms) | max ρ | stale / 10⁶ |")
        md.append("|---|---|---|---|---|---|---|---|---|")
        lines = []
        for rate in sorted(m.rate.unique()):
            first = True
            for sp in order:
                g = m[(m.rate == rate) & (m.spec == sp)]
                if not len(g):
                    continue
                v = [f(*ci(g.db_rate)), f(*ci(g.db_reads)), f(*ci(g.hit), 3), f(*ci(g.p99_ms), 1),
                     f(*ci(g.max_rho), 2), f(*ci(g.stale_per_million))]
                md.append(f"| {rate/1000:.0f}k | {names[sp]} | {len(g)} | " + " | ".join(v) + " |")
                lines.append(" & ".join([f"{rate/1000:.0f}k" if first else "", names[sp]] + [x.replace("±", "$\\pm$") for x in v]) + " \\\\")
                first = False
            lines.append("\\midrule")
        if lines:
            lines[-1] = "\\bottomrule"
            with open(os.path.join(TEX, "load_sweep.tex"), "w") as fh:
                fh.write("\\begin{tabular}{llrrrrrr}\n\\toprule\nLoad & Routing & DB req/s & DB reads/s & Hit & p99 (ms) & Max $\\rho$ & Stale/$10^6$ \\\\\n\\midrule\n")
                fh.write("\n".join(lines) + "\n\\end{tabular}\n")

    # Model check: stale share vs spread share (Eq. 1).
    if "spread_share" in d:
        mm = d[d["mode"].isin(["primary-only", "local tracking"]) & d.spread_share.notna() & (d.family != "PKG")].copy()
        mm["pred"] = np.where(mm["mode"] == "primary-only", mm.spread_share, mm.spread_share * (mm.proxies - 1) / mm.proxies)
        mm["meas"] = mm.stale / mm.checked.clip(lower=1)
        mm["wl"] = np.where(mm.workload == "zipf", "Zipf " + mm.alpha.astype(str) + ", " + (mm.rate / 1000).astype(int).astype(str) + "k",
                            mm.workload.str.replace("trace:", "trace ", regex=False))
        t = mm.groupby(["wl", "family", "mode", "proxies", "read"])[["spread_share", "pred", "meas"]].mean().reset_index()
        if len(t):
            md.append("\n### Model check: measured stale share vs predicted (σ primary-only; σ(P−1)/P local tracking)\n")
            md.append("| workload | routing | invalidation | proxies | writes | spread share σ | predicted | measured | ratio |")
            md.append("|---|---|---|---|---|---|---|---|---|")
            rows = []
            for _, r in t.iterrows():
                ratio = r.meas / r.pred if r.pred > 0 else float("nan")
                wr = "trace" if r.wl.startswith("trace") else f"{round((1-r.read)*100)}%"
                md.append(f"| {r.wl} | {r.family} | {r['mode']} | {int(r.proxies)} | {wr} | {r.spread_share:.3f} | {r.pred:.4f} | {r.meas:.4f} | {ratio:.2f} |")
                rows.append(f"{r.wl} & {r.family} & {r['mode']} & {int(r.proxies)} & {wr.replace('%', '\\%')} & {r.spread_share:.3f} & {r.pred:.4f} & {r.meas:.4f} \\\\")
            dep = [r for r in rows if " & primary-only & " in r]
            with open(os.path.join(TEX, "model_primary.tex"), "w") as fh:
                fh.write("\\begin{tabular}{llrrrrr}\n\\toprule\nWorkload & Routing & Proxies & Writes & $\\sigma$ & Pred. & Meas. \\\\\n\\midrule\n")
                fh.write("\n".join(r.replace(" & primary-only", "") for r in dep) + "\n\\bottomrule\n\\end{tabular}\n")
            with open(os.path.join(TEX, "model.tex"), "w") as fh:
                fh.write("\\begin{tabular}{lllrrrrr}\n\\toprule\nWorkload & Routing & Invalidation & Proxies & Writes & $\\sigma$ & Predicted & Measured \\\\\n\\midrule\n")
                fh.write("\n".join(rows) + "\n\\bottomrule\n\\end{tabular}\n")

    # Real memcached (results/paper_mc next to the campaign v2 results).
    mcp = os.path.join(RES, "mc_summary.csv")
    if not os.path.exists(mcp):
        mcp = os.path.join(os.path.dirname(os.path.abspath(RES)), "paper_mc", "mc_summary.csv")
    if os.path.exists(mcp):
        m = pd.read_csv(mcp)
        m[["family", "mode"]] = m.spec.apply(lambda s: pd.Series(label(s)))
        for rd in (0.99, 0.95, 0.9, 0.8):
            pc = round((1 - rd) * 100)
            table(m[(m.alpha == 0.99) & (m.read == rd)], f"Real memcached, {pc}% writes", md, f"mc_writes{pc}.tex")
        table(m[m.alpha == 1.2], "Real memcached, α = 1.2, 10% writes", md, "mc_skew12.tex")

    # Freshness evidence per scheme: runs, checked reads, stale reads, unchecked
    # or malformed reads, and writes reported as failed, for both tiers.
    lines = []
    for tier, src in (("emulated", os.path.join(RES, "stale_summary.csv")), ("memcached", mcp)):
        if not os.path.exists(src):
            continue
        t = pd.read_csv(src)
        if tier == "emulated" and os.path.exists(os.path.join(RES, "main_summary.csv")):
            t = pd.concat([t, pd.read_csv(os.path.join(RES, "main_summary.csv"))], ignore_index=True)
        g = t.groupby("spec").agg(runs=("rep", "size"), checked=("checked", "sum"), stale=("stale", "sum"),
                                  unchecked=("unchecked", "sum"), malformed=("malformed", "sum"), werr=("write_errors", "sum"))
        first = True
        for sp, r in g.sort_values("checked", ascending=False).iterrows():
            lines.append(" & ".join([tier if first else "", sp.replace("+", "{+}"), f"{int(r.runs)}", f"{r.checked / 1e6:.1f}",
                                     f"{int(r.stale):,}", f"{int(r.unchecked + r.malformed)}", f"{int(r.werr)}"]) + " \\\\")
            first = False
        lines.append("\\midrule")
    if lines:
        lines[-1] = "\\bottomrule"
        with open(os.path.join(TEX, "fresh_by_scheme.tex"), "w") as fh:
            fh.write("\\begin{tabular}{llrrrrr}\n\\toprule\nTier & Scheme & Runs & Checked ($10^6$) & Stale & Unchecked & Failed writes \\\\\n\\midrule\n")
            fh.write("\n".join(lines) + "\n\\end{tabular}\n")

    with open(os.path.join(OUT, "eval", "coh_tables.md"), "w") as fh:
        fh.write("\n".join(md) + "\n")
    print("\n".join(md))


if __name__ == "__main__":
    main()
