#!/usr/bin/env python3
"""The paper's four result figures, designed to be read at a glance.

Usage: python3 scripts/coh_figs.py <results dir> <paper dir>
Writes <paper>/eval/figs/fig_{headline,proxies,writes,saturation}.pdf (+ .png).

One colour rule everywhere: blue = CoLA, red/orange = serves stale data,
grey = coherent baseline. Few series per figure, labelled directly.
"""
import logging
import os
import sys

import numpy as np
import pandas as pd

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib.ticker import FuncFormatter

logging.getLogger("fontTools").setLevel(logging.ERROR)

RES = sys.argv[1] if len(sys.argv) > 1 else "results/paper_final"
OUT = sys.argv[2] if len(sys.argv) > 2 else "../paper"
FIG = os.path.join(OUT, "eval", "figs")
os.makedirs(FIG, exist_ok=True)

plt.rcParams.update({
    "font.family": "sans-serif",
    "font.sans-serif": ["Helvetica Neue", "Helvetica", "Arial", "DejaVu Sans"],
    "font.size": 9,
    "axes.titlesize": 8,
    "axes.titleweight": "bold",
    "axes.titlelocation": "left",
    "axes.spines.top": False,
    "axes.spines.right": False,
    "axes.linewidth": 0.7,
    "axes.grid": True,
    "axes.axisbelow": True,
    "grid.color": "#ebebeb",
    "xtick.labelsize": 8.5,
    "ytick.labelsize": 8.5,
    "savefig.bbox": "tight",
    "savefig.pad_inches": 0.03,
    "pdf.fonttype": 42,
})

COLA, STALE, STALE2, BASE, LIGHT = "#0072B2", "#D55E00", "#E69F00", "#8a8a8a", "#9ecae1"


def kfmt(x, _):
    return f"{x/1000:g}k" if abs(x) >= 1000 else f"{x:g}"


def save(fig, name):
    fig.savefig(os.path.join(FIG, name + ".pdf"))
    fig.savefig(os.path.join(FIG, name + ".png"), dpi=200)
    plt.close(fig)
    print("wrote", name)


d = pd.read_csv(os.path.join(RES, "stale_summary.csv"))
d["stale_pct"] = 100 * d.stale / d.checked.clip(lower=1)
Z = d[(d.workload == "zipf") & (d.alpha == 0.99) & (d.rate == 20000)]
core = Z[(Z.read == 0.9) & (Z.proxies == 4)]


def mean(frame, spec, col):
    v = frame[frame.spec == spec][col]
    return float(v.mean()) if len(v) else np.nan


# ------------------------------------------------------------------ Fig 2
def fig_headline():
    """Is it stale? What does it cost? Five schemes, two panels."""
    rows = [("CH-BL, primary-only", "chbl-e0.25+naive", STALE),
            ("D-Choices, primary-only", "dchoices+naive", STALE),
            ("CH-BL + tracking", "chbl-e0.25", STALE2),
            ("CH + shedding", "memento+shed", BASE),
            ("CH + in-place updates", "memento+upd", "#5a5a5a"),
            ("CH + updates + shedding", "memento+upd+shed", "#3d3d3d"),
            ("CoLA", "cola", COLA)]
    rows = [r for r in rows if r[1] in set(core.spec)]
    y = np.arange(len(rows))[::-1]
    fig, (a, b) = plt.subplots(1, 2, figsize=(7.0, 2.4), sharey=True, gridspec_kw={"wspace": 0.08})
    st = [mean(core, s, "stale_pct") for _, s, _ in rows]
    db = [mean(core, s, "db_reads") for _, s, _ in rows]
    for yi, (name, s, c), v in zip(y, rows, st):
        a.barh(yi, v, color=c, height=0.62)
        a.text(v + 0.8, yi, "none" if v == 0 else (f"{v:.1f}%" if v < 10 else f"{v:.0f}%"), va="center",
               fontsize=8.5, color="#1b7837" if v == 0 else c, fontweight="bold")
    for yi, (name, s, c), v in zip(y, rows, db):
        b.barh(yi, v, color=c, height=0.62)
        b.text(v + 80, yi, f"{v:,.0f}", va="center", fontsize=8.5, color="#333",
               fontweight="bold" if s == "cola" else None)
    a.set_yticks(y)
    a.set_yticklabels([r[0] for r in rows])
    for t in a.get_yticklabels():
        if t.get_text() == "CoLA":
            t.set_color(COLA)
            t.set_fontweight("bold")
    a.set_xlim(0, max(st) * 1.25)
    b.set_xlim(0, max(db) * 1.18)
    a.set_title("Stale reads (%)")
    b.set_title("DB reads/s")
    b.xaxis.set_major_formatter(FuncFormatter(kfmt))
    for ax in (a, b):
        ax.grid(axis="y", visible=False)
        ax.tick_params(axis="y", length=0)
    save(fig, "fig_headline")


# ------------------------------------------------------------------ Fig 3
def fig_proxies():
    """Per-proxy tracking only works with one proxy."""
    s = Z[Z.read == 0.9]
    if s.proxies.nunique() < 3:
        return False
    lines = [("CH-BL, primary-only", "chbl-e0.25+naive", STALE),
             ("CH-BL + tracking", "chbl-e0.25", STALE2),
             ("CoLA", "cola", COLA)]
    fig, ax = plt.subplots(figsize=(3.3, 2.2))
    for name, sp, c in lines:
        g = s[s.spec == sp].groupby("proxies").stale_per_million.mean()
        if not len(g):
            continue
        ax.plot(g.index, g.values + 1, marker="o", ms=4.5, lw=2.2, color=c)
        ax.text(g.index[-1] + 0.25, g.values[-1] + 1, name, va="center", fontsize=8, color=c, fontweight="bold")
    ax.set_yscale("log")
    ax.set_ylim(0.7, 3e5)
    ax.set_yticks([1, 100, 1e4, 1e5])
    ax.set_yticklabels(["0", "100", "10k", "100k"])
    ax.set_xticks([1, 4, 8])
    ax.set_xlim(0.6, 8.4)
    ax.set_xlabel("proxies")
    ax.set_title("Stale reads / million")
    save(fig, "fig_proxies")


# ------------------------------------------------------------------ Fig 4
def sweep_fig(frame, xcol, xconv, dbcol, series, xlabel, xticks, name, dbtitle):
    """Two panels (DB load, p99) over a sweep; coherent = solid, stale = dashed."""
    fig, axs = plt.subplots(1, 2, figsize=(7.0, 2.3), gridspec_kw={"wspace": 0.28})
    for label, sp, c, mk, ls, lw in series:
        g = frame[frame.spec == sp].groupby(xcol)[[dbcol, "p99_ms"]].mean().sort_index()
        if not len(g):
            continue
        x = xconv(g.index.values)
        for ax, col in zip(axs, [dbcol, "p99_ms"]):
            ax.plot(x, g[col].values, marker=mk, ms=4 if sp != "cola" else 5, lw=lw, ls=ls, color=c,
                    label=label, zorder=5 if sp == "cola" else 3)
    axs[0].set_title(dbtitle)
    axs[1].set_title("p99 (ms)")
    axs[0].yaxis.set_major_formatter(FuncFormatter(kfmt))
    for ax in axs:
        ax.set_xlabel(xlabel)
        ax.set_xticks(xticks)
    axs[1].set_ylim(0, None)
    h, l = axs[0].get_legend_handles_labels()
    fig.legend(h, l, loc="center left", bbox_to_anchor=(0.91, 0.5), frameon=False, fontsize=7.5,
               handlelength=2.6)
    save(fig, name)


# Coherent baselines: solid greys with distinct markers; stale schemes: dashed orange.
G1, G2, G3, G4 = "#4d4d4d", "#8a8a8a", "#b0b0b0", "#6b8fb3"


def fig_writes():
    """CoLA against coherent and stale schemes as writes grow (4 proxies, 20k)."""
    w = Z[Z.proxies == 4]
    if w.read.nunique() < 4:
        return False
    series = [("CoLA", "cola", COLA, "o", "-", 2.6),
              ("CoLA, no shedding", "pegasus+upd", LIGHT, "o", "-", 1.6),
              ("CH", "memento", G1, "s", "-", 1.6),
              ("CH + shedding", "memento+shed", G2, "D", "-", 1.6),
              ("CH + in-place updates", "memento+upd", G4, "P", "-", 1.8),
              ("CH + updates + shedding", "memento+upd+shed", "#2f4f6f", "X", "-", 1.8),
              ("CH-BL, whole set", "chbl-e0.25+coh", G3, "^", "-", 1.6),
              ("CH-BL + tracking (stale)", "chbl-e0.25", STALE2, "v", "--", 1.4),
              ("CH-BL, primary-only (stale)", "chbl-e0.25+naive", STALE, "x", "--", 1.4)]
    sweep_fig(w, "read", lambda r: (1 - r) * 100, "db_reads", series, "writes (%)", [1, 5, 10, 20],
              "fig_writes", "DB reads/s")


# ------------------------------------------------------------------ Fig 5
def fig_saturation():
    """Under saturation, replication alone fails; shedding fixes it."""
    z = d[(d.workload == "zipf") & (d.proxies == 4) & (d.read == 0.9)]
    groups = [("α = 1.2", z[(z.alpha == 1.2) & (z.rate == 20000)]),
              ("24k req/s", z[(z.alpha == 0.99) & (z.rate == 24000)])]
    if any(not len(g) for _, g in groups):
        return False
    bars = [("CH", "memento", BASE), ("CH + updates", "memento+upd", "#5a5a5a"),
            ("CH + updates + shedding", "memento+upd+shed", "#2f4f6f"),
            ("CoLA, no shedding", "pegasus+upd", LIGHT), ("CoLA", "cola", COLA)]
    fig, ax = plt.subplots(figsize=(3.3, 2.3))
    w = 0.16
    for i, (name, sp, c) in enumerate(bars):
        xs = np.arange(len(groups)) + (i - 2) * w
        vals = [100 * mean(g, sp, "timeout_share") for _, g in groups]
        ax.bar(xs, vals, w * 0.92, color=c, label=name)
        for x, v in zip(xs, vals):
            ax.text(x, v + 0.6, f"{v:.0f}%" if v >= 1 else f"{v:.1f}%", ha="center", fontsize=6.0, color="#333")
    ax.set_xticks(range(len(groups)))
    ax.set_xticklabels([g[0] for g in groups])
    ax.set_title("Timeouts (%)")
    ax.grid(axis="x", visible=False)
    ax.legend(frameon=False, fontsize=6.8, loc="upper right")
    ax.set_ylim(0, 40)
    save(fig, "fig_saturation")


# ------------------------------------------------------------------ model check
def fig_model():
    """Measured stale share against the measured spread share (primary-only invalidation)."""
    x = pd.read_csv(os.path.join(RES, "stale_extra.csv"))
    keys = ["spec", "workload", "alpha", "rate", "read", "n", "proxies", "event", "rep"]
    m = d.merge(x[keys + ["spread_share"]], on=keys)
    m = m[m.spec.isin(["chbl-e0.25+naive", "dchoices+naive"]) & m.spread_share.notna() & (m.spread_share > 0)]
    m["meas"] = m.stale / m.checked.clip(lower=1)
    g = m.groupby(["spec", "workload", "alpha", "rate", "read", "proxies"])[["meas", "spread_share"]].mean().reset_index()
    fig, ax = plt.subplots(figsize=(3.3, 2.5))
    lim = [2e-5, 1.0]
    ax.plot(lim, lim, color="#bbbbbb", lw=1, ls="--")
    ax.text(6e-3, 2.6e-3, "stale share = σ", rotation=37, fontsize=7.3, color="#888", ha="center")
    for (sp, tr), c, mk, name in [(("chbl-e0.25+naive", False), STALE2, "o", "CH-BL, Zipf"),
                                  (("dchoices+naive", False), STALE, "s", "D-Choices, Zipf"),
                                  (("chbl-e0.25+naive", True), STALE2, "^", "CH-BL, traces"),
                                  (("dchoices+naive", True), STALE, "v", "D-Choices, traces")]:
        h = g[(g.spec == sp) & (g.workload.str.startswith("trace") == tr)]
        if len(h):
            ax.scatter(h.spread_share, h.meas, s=22, marker=mk, color=c,
                       facecolors="none" if tr else c, linewidths=1.2, label=name)
    ax.set_xscale("log")
    ax.set_yscale("log")
    ax.set_xlim(*lim)
    ax.set_ylim(*lim)
    ax.set_xlabel("spread share σ")
    ax.set_title("Stale share")
    ax.legend(frameon=False, fontsize=7, loc="lower right")
    ax.set_xlim(1e-3, 1.0)
    save(fig, "fig_model")


# ------------------------------------------------------------------ candidate-set size
def fig_csize():
    """Whole-set invalidation gets more expensive as the candidate set grows."""
    if not {"chbl-e0.25+coh2", "chbl-e0.25+coh4"} <= set(core.spec):
        return False
    fig, ax = plt.subplots(figsize=(3.3, 2.2))
    for base, name, c, mk in [("chbl-e0.25", "CH-BL, whole set", BASE, "o"), ("dchoices", "D-Choices, whole set", "#5a5a5a", "s")]:
        xs, ys = [], []
        for cc, suf in ((2, "+coh2"), (3, "+coh"), (4, "+coh4")):
            v = mean(core, base + suf, "db_reads")
            if not np.isnan(v):
                xs.append(cc)
                ys.append(v)
        ax.plot(xs, ys, marker=mk, ms=4.5, lw=2, color=c)
        ax.text(xs[-1] + 0.08, ys[-1], name, fontsize=7.6, color=c, va="center", fontweight="bold")
    for sp, name, c in [("memento", "CH", "#999999"), ("cola", "CoLA", COLA)]:
        v = mean(core, sp, "db_reads")
        ax.axhline(v, color=c, lw=1.6, ls="--" if sp == "memento" else "-")
        ax.text(2.0, v + 70, name, fontsize=7.6, color=c, fontweight="bold" if sp == "cola" else None)
    ax.set_xticks([2, 3, 4])
    ax.set_xlim(1.9, 5.2)
    lo = min(v for v in [mean(core, "cola", "db_reads"), mean(core, "memento", "db_reads")] if not np.isnan(v))
    ax.set_ylim(500 * int(lo * 0.9 // 500), 8000)
    ax.yaxis.set_major_formatter(FuncFormatter(kfmt))
    ax.set_xlabel("candidate-set size c")
    ax.set_title("DB reads/s")
    save(fig, "fig_csize")


# ------------------------------------------------------------------ load sweep
def fig_load():
    """CoLA against coherent and stale schemes as offered load grows (6% writes)."""
    mp = os.path.join(RES, "main_summary.csv")
    if not os.path.exists(mp):
        return False
    m = pd.read_csv(mp)
    m = m[(m.alpha == 0.99) & (m.read == 0.94) & (m.workload == "zipf")]
    if m.rate.nunique() < 3:
        return False
    series = [("CoLA", "cola", COLA, "o", "-", 2.6),
              ("CoLA, no shedding", "pegasus+upd", LIGHT, "o", "-", 1.6),
              ("Hot set, deletes", "pegasus", G4, "P", "-", 1.6),
              ("CH", "memento", G1, "s", "-", 1.6),
              ("CH + shedding", "memento+shed", G2, "D", "-", 1.6),
              ("D-Choices + tracking", "dchoices", G3, "^", "-", 1.6),
              ("CH-BL + tracking (stale)", "chbl-e0.25", STALE2, "v", "--", 1.4)]
    sweep_fig(m, "rate", lambda r: r / 1000, "db_rate", series, "load (k req/s)", [16, 20, 24],
              "fig_load", "DB requests/s")


# A figure whose data is not complete yet is removed, so the paper shows a
# "pending" box instead of an older figure.
for f in (fig_headline, fig_proxies, fig_writes, fig_saturation, fig_model, fig_csize, fig_load):
    if f() is False:
        for ext in ("pdf", "png"):
            p = os.path.join(FIG, f.__name__ + "." + ext)
            if os.path.exists(p):
                os.remove(p)
        print("pending", f.__name__)
