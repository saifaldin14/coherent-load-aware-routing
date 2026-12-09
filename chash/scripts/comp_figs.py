#!/usr/bin/env python3
"""Part I figures (comparison of key-to-server mappings), read at a glance.

Usage: python3 scripts/comp_figs.py <results dir> <paper dir>
Writes <paper>/eval/figs/fig_{balance,storm,capacity}.pdf (+ .png).

Colours: black = modulo, grey = whole-key consistent schemes,
orange = load-aware (bounded-load) schemes, as in Part II.
"""
import heapq
import logging
import os
import sys

import numpy as np
import pandas as pd

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt

logging.getLogger("fontTools").setLevel(logging.ERROR)
RES = sys.argv[1] if len(sys.argv) > 1 else "results"
OUT = sys.argv[2] if len(sys.argv) > 2 else "../paper"
FIG = os.path.join(OUT, "eval", "figs")
os.makedirs(FIG, exist_ok=True)

plt.rcParams.update({
    "font.family": "sans-serif",
    "font.sans-serif": ["Helvetica Neue", "Helvetica", "Arial", "DejaVu Sans"],
    "font.size": 9, "axes.titlesize": 8, "axes.titleweight": "bold", "axes.titlelocation": "left",
    "axes.spines.top": False, "axes.spines.right": False, "axes.linewidth": 0.7,
    "axes.grid": True, "axes.axisbelow": True, "grid.color": "#ebebeb",
    "xtick.labelsize": 8.5, "ytick.labelsize": 8.5,
    "savefig.bbox": "tight", "savefig.pad_inches": 0.03, "pdf.fonttype": 42,
})
MOD, WHOLE, LOAD, BAND = "#222222", "#8a8a8a", "#E69F00", "#d9d9d9"
WHOLE_SCHEMES = ["modulo", "ring-v100", "hrw", "maglev", "anchor", "dx", "memento", "memento-binomial",
                 "memento-jumpback", "lrh-c4"]


def save(fig, name):
    fig.savefig(os.path.join(FIG, name + ".pdf"))
    fig.savefig(os.path.join(FIG, name + ".png"), dpi=200)
    plt.close(fig)
    print("wrote", name)


def lpt(n_servers, alpha, nkeys=100000):
    p = 1.0 / np.arange(1, nkeys + 1) ** alpha
    p /= p.sum()
    heap = [0.0] * n_servers
    for x in p:
        heapq.heapreplace(heap, heap[0] + x)
    return max(heap) * n_servers


def fig_balance():
    """Whole-key hashing cannot balance skewed requests; bounded loads can."""
    e1 = pd.read_csv(os.path.join(RES, "agg_e1.csv"))
    e1 = e1[e1.n == 16]
    w = e1[e1.scheme.isin(WHOLE_SCHEMES)].groupby("alpha").req_max_mean
    lo, hi = w.min(), w.max()
    bl = e1[e1.scheme == "chbl-e0.25"].set_index("alpha").req_max_mean.sort_index()
    al = np.array(sorted(lo.index))
    fig, ax = plt.subplots(figsize=(3.3, 2.3))
    ax.fill_between(al, lo.values, hi.values, color=BAND, lw=0)
    ax.plot(al, hi.values, color=WHOLE, lw=1.2)
    ax.plot(al, lo.values, color=WHOLE, lw=1.2)
    ax.plot(al, [lpt(16, a) for a in al], color=MOD, lw=1.4, ls="--")
    ax.plot(bl.index, bl.values, color=LOAD, lw=2.4, marker="o", ms=4)
    ax.text(1.215, hi.values[-1] - 0.1, "whole-key\n(10 schemes)", fontsize=7.8, color="#555", va="top")
    ax.text(1.215, lpt(16, 1.2) - 0.05, "best\nwhole-key", fontsize=7.8, color=MOD, va="top")
    ax.text(1.215, bl.values[-1] + 0.05, "CH-BL", fontsize=7.8, color=LOAD, fontweight="bold", va="bottom")
    ax.set_xticks(al)
    ax.set_xlim(0.57, 1.45)
    ax.set_ylim(0.8, 4.9)
    ax.set_xlabel("Zipf α")
    ax.set_title("Max / mean load")
    save(fig, "fig_balance")


def fig_storm():
    """With a tight store, a crash under modulo means seconds of overload."""
    ts = pd.read_csv(os.path.join(RES, "live", "e5_timeseries.csv"))
    lines = [("modulo", "Modulo", MOD), ("memento", "Memento", WHOLE), ("chbl-e0.25", "CH-BL", LOAD)]
    fig, axs = plt.subplots(1, 2, figsize=(6.6, 2.2), sharey=True, gridspec_kw={"wspace": 0.08})
    for ax, (ev, title) in zip(axs, [("crash", "1 crash"), ("burst", "3 crashes")]):
        for sc, name, c in lines:
            g = ts[(ts.scheme == sc) & (ts.event == ev)].groupby("t").p99_us.median() / 1000
            x = g.index.values - 6
            ax.plot(x, g.values, color=c, lw=2.0 if sc != "memento" else 1.8, label=name)
        ax.axvline(0, color="#bbbbbb", lw=0.8, ls=":")
        ax.axhline(100, color="#bbbbbb", lw=0.8)
        ax.set_yscale("log")
        ax.set_title(title)
        ax.set_xlabel("s after event")
        ax.set_xlim(-5, 15.5)
        ax.set_yticks([10, 30, 100, 300, 1000])
        ax.set_yticklabels(["10", "30", "100", "300", "1000"])
        ax.minorticks_off()
    axs[0].legend(frameon=False, fontsize=7.8, loc="center right", bbox_to_anchor=(1.0, 0.5))
    axs[0].set_ylabel("p99 (ms)")
    save(fig, "fig_storm")


def fig_capacity():
    """When cache servers have finite capacity, bounded loads avoid overload."""
    e6 = pd.read_csv(os.path.join(RES, "agg_e6.csv"))
    whole = e6[e6.scheme.isin(["ring-v100", "maglev", "memento"])].groupby("rate")
    bl = e6[e6.scheme == "chbl-e0.25"].set_index("rate")
    rates = sorted(e6.rate.unique())
    fig, axs = plt.subplots(1, 2, figsize=(3.4, 2.3), gridspec_kw={"wspace": 0.38})
    w, gap = 0.3, 0.06  # bar width and the gap between the two bars of a group
    panels = [(axs[0], "timeouts", "Timeouts (%)", 100, lambda v: f"{v:.0f}" if v >= 10 else f"{v:.1f}", (0, 20)),
              (axs[1], "hit", "Hit ratio", 1, lambda v: f"{v:.2f}", (0.5, 0.93))]
    for ax, col, title, scale, fmt, lim in panels:
        xs = np.arange(len(rates))
        for off, vals, c, name in ((-(w + gap) / 2, whole[col].mean().loc[rates].values * scale, WHOLE, "whole-key"),
                                   ((w + gap) / 2, bl[col].loc[rates].values * scale, LOAD, "CH-BL")):
            ax.bar(xs + off, vals, w, color=c, label=name)
            for x, v in zip(xs + off, vals):
                ax.text(x, v + 0.012 * (lim[1] - lim[0]), fmt(v), ha="center", va="bottom", fontsize=6.6)
        ax.set_xticks(xs)
        ax.set_xticklabels([f"{r/1000:.0f}k req/s" for r in rates], fontsize=7.8)
        ax.set_xlim(-0.6, len(rates) - 0.4)
        ax.set_ylim(*lim)
        ax.set_title(title)
        ax.grid(axis="x", visible=False)
        ax.tick_params(axis="y", labelsize=7.8)
    axs[0].set_yticks([0, 5, 10, 15, 20])
    axs[1].set_yticks([0.5, 0.6, 0.7, 0.8, 0.9])
    h, l = axs[0].get_legend_handles_labels()
    fig.legend(h, l, loc="lower center", bbox_to_anchor=(0.5, 0.98), ncol=2, frameon=False, fontsize=7.5,
               handlelength=1.2, columnspacing=1.5)
    save(fig, "fig_capacity")


for f in (fig_balance, fig_storm, fig_capacity):
    f()
