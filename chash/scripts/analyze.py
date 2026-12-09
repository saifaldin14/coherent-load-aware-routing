#!/usr/bin/env python3
"""Aggregates the experiment CSVs into figures (report/figs/*.pdf) and LaTeX
tables (report/tables/*.tex). Every statistic is a mean over repetitions with
a 95% Student-t confidence interval."""
import os
import sys

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt
import numpy as np
import heapq

import pandas as pd
from matplotlib.ticker import NullFormatter, ScalarFormatter
from scipy import stats as st

ROOT = os.path.join(os.path.dirname(__file__), "..")
RES = os.path.join(ROOT, "results")
FIG = os.path.join(ROOT, "report", "figs")
TAB = os.path.join(ROOT, "report", "tables")
os.makedirs(FIG, exist_ok=True)
os.makedirs(TAB, exist_ok=True)

plt.rcParams.update({"font.size": 8, "axes.titlesize": 8, "legend.fontsize": 6.5,
                     "figure.dpi": 150, "savefig.bbox": "tight", "lines.markersize": 3.5})

LABEL = {
    "modulo": "Modulo", "ring-v10": "Ring (v=10)", "ring-v100": "Ring (v=100)", "ring-v500": "Ring (v=500)",
    "hrw": "HRW", "maglev": "Maglev", "anchor": "Anchor", "anchor-a64": "Anchor", "dx": "Dx", "dx-a64": "Dx",
    "memento": "Memento", "memento-binomial": "Memento-Binomial", "memento-jumpback": "Memento-JumpBack",
    "jump": "Jump", "binomial": "BinomialHash", "jumpback": "JumpBackHash",
    "chbl-e0.05": "CH-BL (ε=0.05)", "chbl-e0.25": "CH-BL (ε=0.25)", "chbl-e1": "CH-BL (ε=1)",
    "rjch-e0.05": "RJ-CH (ε=0.05)", "rjch-e0.25": "RJ-CH (ε=0.25)", "rjch-e1": "RJ-CH (ε=1)", "lrh-c4": "LRH (C=4)",
}
MAIN = ["modulo", "ring-v100", "hrw", "maglev", "anchor", "dx", "memento", "chbl-e0.25", "rjch-e0.25", "lrh-c4"]
LIVE = ["modulo", "ring-v100", "hrw", "maglev", "anchor-a64", "dx-a64", "memento", "chbl-e0.25", "rjch-e0.25", "lrh-c4"]
MARK = dict(zip(MAIN + ["anchor-a64", "dx-a64"], "oxs^v<>DPh<>"))


def zipf_pmf(n, a):
    w = 1.0 / np.arange(1, n + 1) ** a
    return w / w.sum()


def lpt_bound(n_servers, alpha, nkeys=100000):
    """Max/mean request load of a greedy longest-processing-time assignment of
    whole keys: (close to) the best balance any key-to-server mapping can reach."""
    heap = [0.0] * n_servers
    for p in zipf_pmf(nkeys, alpha):  # already sorted by decreasing popularity
        heapq.heapreplace(heap, heap[0] + p)
    return max(heap) * n_servers


def plain_log(ax):
    ax.yaxis.set_major_formatter(ScalarFormatter())
    ax.yaxis.set_minor_formatter(NullFormatter())


def lab(s):
    return LABEL.get(s, s)


def ci(x):
    x = np.asarray(x, dtype=float)
    x = x[~np.isnan(x)]
    if len(x) < 2:
        return (x.mean() if len(x) else np.nan), 0.0
    return x.mean(), st.t.ppf(0.975, len(x) - 1) * x.std(ddof=1) / np.sqrt(len(x))


def agg(df, by, cols):
    rows = []
    for k, g in df.groupby(by, sort=False):
        k = k if isinstance(k, tuple) else (k,)
        r = dict(zip(by, k))
        for c in cols:
            r[c], r[c + "_ci"] = ci(g[c])
        r["reps"] = len(g)
        rows.append(r)
    return pd.DataFrame(rows)


def fmt(m, h, d=2):
    if np.isnan(m):
        return "--"
    return f"{m:.{d}f}" + (f" \\scriptsize$\\pm${h:.{d}f}" if h > 0 else "")


def save(fig, name):
    fig.savefig(os.path.join(FIG, name + ".pdf"))
    fig.savefig(os.path.join(FIG, name + ".png"))
    plt.close(fig)


def write_table(name, header, rows, colspec, group=None):
    with open(os.path.join(TAB, name + ".tex"), "w") as f:
        f.write("\\begin{tabular}{" + colspec + "}\n\\toprule\n")
        if group:
            f.write(group + " \\\\\n")
        f.write(" & ".join(tex(h) for h in header) + " \\\\\n\\midrule\n")
        for r in rows:
            f.write(" & ".join(tex(c) for c in r) + " \\\\\n")
        f.write("\\bottomrule\n\\end{tabular}\n")


def tex(s):
    return s.replace("ε", "$\\varepsilon$").replace("α", "$\\alpha$")


# ---------------------------------------------------------------- E1 balance
def e1():
    p = os.path.join(RES, "e1_balance.csv")
    if not os.path.exists(p):
        return
    d = pd.read_csv(p)
    a = agg(d, ["scheme", "n", "alpha"], ["key_max_mean", "key_cov", "req_max_mean", "req_cov", "spill_frac", "dup_factor"])
    a.to_csv(os.path.join(RES, "agg_e1.csv"), index=False)

    fig, axs = plt.subplots(1, 2, figsize=(7, 2.5))
    for s in MAIN:
        g = a[(a.scheme == s) & (a.n == 16)].sort_values("alpha")
        axs[0].errorbar(g.alpha, g.req_max_mean, g.req_max_mean_ci, marker=MARK[s], label=lab(s), capsize=2)
        g = a[(a.scheme == s) & (a.alpha == 0.99)].sort_values("n")
        axs[1].errorbar(g.n, g.req_max_mean, g.req_max_mean_ci, marker=MARK[s], label=lab(s), capsize=2)
    al = [0.6, 0.9, 0.99, 1.2]
    axs[0].plot(al, [lpt_bound(16, x) for x in al], "k--", lw=1, label="best whole-key mapping")
    axs[1].plot([8, 16, 32], [lpt_bound(n, 0.99) for n in [8, 16, 32]], "k--", lw=1, label="best whole-key mapping")
    axs[0].set_xlabel("Zipf exponent α (N=16)")
    axs[1].set_xlabel("cache servers N (α=0.99)")
    axs[1].set_xscale("log", base=2)
    axs[1].set_xticks([8, 16, 32], ["8", "16", "32"])
    for ax in axs:
        ax.set_ylabel("request load max/mean")
        ax.set_yscale("log")
        plain_log(ax)
        ax.set_yticks([1, 1.25, 1.5, 2, 3, 4])
        ax.grid(alpha=0.3)
    axs[1].legend(ncol=2, loc="upper left", fontsize=5.5)
    fig.tight_layout()
    save(fig, "e1_request_balance")
    with open(os.path.join(TAB, "lpt.tex"), "w") as fh:
        for x in [0.6, 0.9, 0.99, 1.2]:
            fh.write(f"% alpha={x}: N=16 LPT max/mean={lpt_bound(16, x):.3f}\n")
        fh.write(f"% alpha=0.99: N=8 {lpt_bound(8, 0.99):.3f} N=32 {lpt_bound(32, 0.99):.3f}\n")

    rows = []
    for s in ["modulo", "ring-v10", "ring-v100", "ring-v500", "hrw", "maglev", "anchor", "dx", "memento",
              "memento-binomial", "memento-jumpback", "lrh-c4", "chbl-e0.05", "chbl-e0.25", "chbl-e1",
              "rjch-e0.05", "rjch-e0.25", "rjch-e1"]:
        r = [tex(lab(s))]
        for n in [8, 16, 32]:
            g = a[(a.scheme == s) & (a.n == n) & (a.alpha == 0.99)]
            r.append(fmt(g.key_max_mean.iloc[0], g.key_max_mean_ci.iloc[0], 3) if len(g) else "--")
        for al in [0.6, 0.9, 0.99, 1.2]:
            g = a[(a.scheme == s) & (a.n == 16) & (a.alpha == al)]
            r.append(f"{g.req_max_mean.iloc[0]:.2f}" if len(g) else "--")
        g = a[(a.scheme == s) & (a.n == 16) & (a.alpha == 0.99)]
        r.append(f"{100 * g.spill_frac.iloc[0]:.1f}" if s.startswith(("chbl", "rjch")) else "--")
        r.append(f"{g.dup_factor.iloc[0]:.2f}" if s.startswith(("chbl", "rjch")) else "--")
        rows.append(r)
    write_table("e1_balance", ["Scheme", "keys N=8", "keys N=16", "keys N=32", "req α=.6", "req .9", "req .99",
                               "req 1.2", "spill \\%", "copies"], [[tex(c) for c in r] for r in rows], "lccccccccc")


# ------------------------------------------------------------ E3 remapping
def remap():
    p = os.path.join(RES, "e3_remap.csv")
    if not os.path.exists(p):
        return
    d = pd.read_csv(p)
    a = agg(d, ["scheme", "n", "event"], ["remap_keys", "ideal_keys", "excess_keys", "remap_weighted", "restore_mismatch"])
    a.to_csv(os.path.join(RES, "agg_remap.csv"), index=False)
    rows = []
    for s in ["modulo", "ring-v100", "hrw", "maglev", "anchor", "dx", "memento", "memento-binomial", "memento-jumpback",
              "lrh-c4", "rjch-e0.25"]:
        if not len(a[a.scheme == s]):
            continue
        r = [tex(lab(s))]
        for ev in ["join", "leave", "burst"]:
            g = a[(a.scheme == s) & (a.n == 16) & (a.event == ev)]
            r.append(f"{100 * g.remap_keys.iloc[0]:.2f}")
            r.append(f"{100 * g.excess_keys.iloc[0]:.2f}")
        g = a[(a.scheme == s) & (a.n == 16) & (a.event == "leave")]
        r.append(f"{100 * g.restore_mismatch.iloc[0]:.2f}")
        rows.append(r)
    ideal = a[(a.scheme == "hrw") & (a.n == 16)]
    hdr = ["Scheme", "join", "excess", "leave", "excess", "burst (3)", "excess", "restore"]
    rows.append(["\\emph{Ideal}", f"{100 / 17:.2f}", "0", f"{100 * ideal[ideal.event == 'leave'].ideal_keys.iloc[0]:.2f}", "0",
                 f"{100 * ideal[ideal.event == 'burst'].ideal_keys.iloc[0]:.2f}", "0", "0"])
    write_table("e3_remap", hdr, rows, "lccccccc")


# ----------------------------------------------------------------- E4 cost
def e4():
    p = os.path.join(RES, "e4_cost.csv")
    if not os.path.exists(p):
        return
    d = pd.read_csv(p)
    a = agg(d, ["scheme", "n", "removed_frac"], ["lookup_ns", "memory_bytes", "build_ms", "update_us"])
    a.to_csv(os.path.join(RES, "agg_e4.csv"), index=False)
    schemes = ["modulo", "ring-v100", "hrw", "maglev", "anchor", "dx", "memento", "memento-binomial",
               "memento-jumpback", "jump", "binomial", "jumpback", "lrh-c4", "chbl-e0.25", "rjch-e0.25"]
    fig, axs = plt.subplots(1, 2, figsize=(7, 2.6))
    cmap = plt.get_cmap("tab20")
    for i, s in enumerate(schemes):
        g = a[(a.scheme == s) & (a.removed_frac == 0)].sort_values("n")
        axs[0].errorbar(g.n, g.lookup_ns, g.lookup_ns_ci, marker="os^v<>DPhx*dp12"[i], color=cmap(i), label=lab(s), capsize=2)
    axs[0].set_xscale("log")
    axs[0].set_yscale("log")
    axs[0].set_xlabel("servers N (no removals)")
    axs[0].set_ylabel("lookup time (ns)")
    axs[0].grid(alpha=0.3)
    axs[0].legend(ncol=2, fontsize=5.5)
    for i, s in enumerate(["anchor", "dx", "memento", "memento-binomial", "memento-jumpback"]):
        g = a[(a.scheme == s) & (a.n == 10000)].sort_values("removed_frac")
        axs[1].errorbar(100 * g.removed_frac, g.lookup_ns, g.lookup_ns_ci, marker="os^v<"[i], label=lab(s), capsize=2)
    axs[1].set_xlabel("buckets removed (%), N=10$^4$")
    axs[1].set_ylabel("lookup time (ns)")
    axs[1].grid(alpha=0.3)
    axs[1].legend()
    save(fig, "e4_lookup")

    rows = []
    for s in schemes:
        g = a[(a.scheme == s) & (a.n == 10000) & (a.removed_frac == 0)]
        g9 = a[(a.scheme == s) & (a.n == 10000) & (a.removed_frac == 0.9)]
        if not len(g):
            continue
        r = [tex(lab(s)), fmt(g.lookup_ns.iloc[0], g.lookup_ns_ci.iloc[0], 1),
             f"{g9.lookup_ns.iloc[0]:.1f}" if len(g9) else "--",
             f"{g.memory_bytes.iloc[0] / 1024:.1f}", f"{g9.memory_bytes.iloc[0] / 1024:.1f}" if len(g9) else "--",
             f"{g.update_us.iloc[0]:.2f}" if g.update_us.iloc[0] >= 0.01 else f"{g.update_us.iloc[0]:.3f}"]
        rows.append(r)
    write_table("e4_cost", ["Scheme", "lookup ns", "90\\% removed", "memory KiB", "90\\% removed", "update $\\mu$s"],
                rows, "lccccc")


def traceval():
    p = os.path.join(RES, "trace_validation.csv")
    if not os.path.exists(p):
        return
    d = pd.read_csv(p)
    rows = []
    for c in ["cluster12", "cluster34", "cluster52"]:
        g = d[d.source == c].iloc[0]
        syn = d[d.source.str.startswith("zipf") & d.source.str.endswith(c)]
        near = syn.iloc[(syn.alpha_fit_top1000 - g.alpha_fit_top1000).abs().argsort().iloc[0]]
        rows.append([c.replace("cluster", "Cluster "), f"{g.requests / 1000:.0f}k", f"{g.distinct_keys / 1000:.0f}k",
                     f"{100 * g.read_ratio:.1f}", f"{g.value_p50:.0f} / {g.value_p99:.0f}",
                     f"{g.alpha_fit_top1000:.2f}", f"{100 * g.top1pct_share:.1f}",
                     near.source.split("-")[0].replace("zipf", "$\\alpha$=") + f" ({100 * near.top1pct_share:.1f})"])
    write_table("trace_validation", ["Trace", "requests", "keys", "reads \\%", "value p50/p99 B", "fitted $\\alpha$",
                                     "top-1\\% share", "closest Zipf (share)"], rows, "lccccccc")


def rjval():
    p = os.path.join(RES, "rjch_validation.csv")
    if not os.path.exists(p):
        return
    d = pd.read_csv(p)
    a = agg(d, ["vnodes", "eps"], ["chbl_full", "rjch_full"])
    rows = []
    for e in sorted(a.eps.unique()):
        g1 = a[(a.vnodes == 1) & (a.eps == e)].iloc[0]
        g100 = a[(a.vnodes == 100) & (a.eps == e)].iloc[0]
        rows.append([f"{e:g}", f"{100 * g1.chbl_full:.1f}", f"{100 * g1.rjch_full:.1f}", f"{100 * g100.chbl_full:.1f}"])
    write_table("rjch_validation", ["$\\varepsilon$", "CH-BL, 1 point/bin", "RJ-CH", "CH-BL, 100 points/bin"], rows, "cccc")


# ------------------------------------------------------- E2 live steady state
def e2():
    p = os.path.join(RES, "live", "e2_summary.csv")
    if not os.path.exists(p):
        return
    d = pd.read_csv(p)
    # Stall-robust latency: the median over seconds of the per-second p99.
    ts = pd.read_csv(os.path.join(RES, "live", "e2_timeseries.csv"))
    typ = ts.groupby(["scheme", "workload", "alpha", "n", "rep"]).p99_us.median().rename("p99_typ_us").reset_index()
    d = d.merge(typ, on=["scheme", "workload", "alpha", "n", "rep"], how="left")
    a = agg(d, ["scheme", "workload", "alpha", "n"], ["throughput", "hit_ratio", "p50_us", "p99_us", "p99_typ_us", "p999_us",
                                                     "backend_rps", "req_max_mean", "req_cov"])
    a.to_csv(os.path.join(RES, "agg_e2.csv"), index=False)
    z = a[a.workload == "zipf"]
    fig, axs = plt.subplots(1, 3, figsize=(7.2, 2.3))
    for s in LIVE:
        g = z[(z.scheme == s) & (z.n == 16)].sort_values("alpha")
        if not len(g):
            continue
        axs[0].errorbar(g.alpha, g.hit_ratio, g.hit_ratio_ci, marker=MARK[s], label=lab(s), capsize=2)
        axs[1].errorbar(g.alpha, g.req_max_mean, g.req_max_mean_ci, marker=MARK[s], label=lab(s), capsize=2)
        axs[2].errorbar(g.alpha, g.p99_typ_us / 1000, g.p99_typ_us_ci / 1000, marker=MARK[s], label=lab(s), capsize=2)
    axs[0].set_ylabel("hit ratio")
    axs[1].set_ylabel("live request max/mean")
    axs[1].set_yscale("log")
    plain_log(axs[1])
    axs[1].set_yticks([1, 1.25, 1.5, 2, 3, 4])
    axs[2].set_ylabel("typical p99 latency (ms)")
    for ax in axs:
        ax.set_xlabel("Zipf α (N=16)")
        ax.grid(alpha=0.3)
    axs[0].legend(fontsize=5.5)
    fig.tight_layout()
    save(fig, "e2_steady")

    def tbl(name, sel):
        rows = []
        for s in LIVE:
            g = sel[sel.scheme == s]
            if not len(g):
                continue
            g = g.iloc[0]
            rows.append([tex(lab(s)), f"{g.throughput:.0f}", fmt(g.hit_ratio, g.hit_ratio_ci, 3),
                         f"{g.p50_us / 1000:.2f}", fmt(g.p99_typ_us / 1000, g.p99_typ_us_ci / 1000, 1),
                         fmt(g.backend_rps, g.backend_rps_ci, 0), fmt(g.req_max_mean, g.req_max_mean_ci, 2)])
        write_table(name, ["Scheme", "req/s", "hit ratio", "p50 ms", "typical p99 ms", "backend req/s",
                           "load max/mean"], rows, "lcccccc")

    tbl("e2_alpha099", z[(z.n == 16) & (z.alpha == 0.99)])
    tbl("e2_trace", a[(a.workload == "trace") & (a.n == 16)])
    rows = []
    for s in LIVE:
        r = [tex(lab(s))]
        for n in [8, 16, 32]:
            g = z[(z.scheme == s) & (z.n == n) & (z.alpha == 0.99)]
            r += [f"{g.hit_ratio.iloc[0]:.3f}", f"{g.req_max_mean.iloc[0]:.2f}"] if len(g) else ["--", "--"]
        rows.append(r)
    write_table("e2_n", ["Scheme", "hit N=8", "max/mean", "hit N=16", "max/mean", "hit N=32", "max/mean"], rows, "lcccccc")


# -------------------------------------------------------------- E3 live churn
def churn_metrics(g, event_at, base_win=5, tail_win=5):
    """Transition metrics of one churn run. Recovery is measured against the
    post-event steady state (mean of the last tail_win seconds), because a
    crash permanently removes cache capacity and the hit ratio cannot return
    to its pre-event level."""
    g = g.sort_values("t")
    pre = g[(g.t >= event_at - base_win) & (g.t < event_at)]
    post = g[g.t >= event_at]
    tail = post.tail(tail_win)
    base_hr, base_be = pre.hit_ratio.mean(), pre.backend_rps.mean()
    final_hr = tail.hit_ratio.mean()
    smooth = post.hit_ratio.rolling(2, min_periods=1).mean().values
    tmin = int(np.argmin(post.hit_ratio.values))
    rec, censored = np.nan, False
    for i in range(tmin, len(smooth)):
        if smooth[i] >= min(final_hr, base_hr) - 0.01:
            rec = float(post.t.values[i] - event_at)
            break
    if np.isnan(rec):
        rec, censored = float(post.t.values[-1] - event_at + 1), True
    trans = post[post.t < event_at + 5]
    return dict(base_hr=base_hr, final_hr=final_hr, dip=base_hr - post.hit_ratio.min(), loss=base_hr - final_hr,
                recovery_s=rec, censored=censored, peak_backend=post.backend_rps.max(),
                peak_backend_x=post.backend_rps.max() / base_be,
                extra_backend=float((post.backend_rps - base_be).clip(lower=0).sum()),
                p99_transition_ms=trans.p99_us.max() / 1000, base_p99_ms=pre.p99_us.median() / 1000,
                errors=int(post.errors.sum()), cache_errors=int(post.cache_errors.sum()))


def churn_runs(d, exp="e3", event_at=6):
    """Per-run transition metrics for one results directory, or None."""
    p = os.path.join(RES, d, exp + "_timeseries.csv")
    if not os.path.exists(p):
        return None, None
    ts = pd.read_csv(p)
    sm = pd.read_csv(os.path.join(RES, d, exp + "_summary.csv"))
    rows = []
    for (sc, ev, rep), g in ts.groupby(["scheme", "event", "rep"]):
        m = churn_metrics(g, event_at)
        m.update(scheme=sc, event=ev, rep=rep)
        x = sm[(sm.scheme == sc) & (sm.event == ev) & (sm.rep == rep)]
        if len(x):
            m.update(remap_keys=x.remap_keys.iloc[0], remap_weighted=x.remap_weighted.iloc[0], detect_ms=x.detect_ms.iloc[0])
        rows.append(m)
    return ts, pd.DataFrame(rows)


def e3():
    ts, per = churn_runs("live")
    if ts is None:
        return
    event_at = 6
    per.to_csv(os.path.join(RES, "e3_live_metrics.csv"), index=False)
    a = agg(per, ["scheme", "event"], ["remap_keys", "remap_weighted", "dip", "loss", "recovery_s", "peak_backend",
                                       "peak_backend_x", "extra_backend", "p99_transition_ms", "base_p99_ms", "detect_ms"])
    a.to_csv(os.path.join(RES, "agg_e3.csv"), index=False)

    rows = []
    for sc in LIVE:
        r = [tex(lab(sc))]
        for ev in ["join", "leave", "crash", "burst"]:
            g = a[(a.scheme == sc) & (a.event == ev)]
            if not len(g):
                r += ["--", "--"]
                continue
            g = g.iloc[0]
            r += [fmt(100 * g.dip, 100 * g.dip_ci, 1), fmt(g.extra_backend / 1000, g.extra_backend_ci / 1000, 1)]
        g = a[(a.scheme == sc) & (a.event == "crash")].iloc[0]
        r += [fmt(100 * g.loss, 100 * g.loss_ci, 1)]
        rows.append(r)
    write_table("e3_all", ["Scheme", "join dip", "extra (k)", "leave dip", "extra (k)", "crash dip", "extra (k)",
                           "burst dip", "extra (k)", "crash loss"], rows, "lccccccccc")

    # Timelines (mean over repetitions) for crash and burst.
    fig, axs = plt.subplots(2, 2, figsize=(7.2, 4.2), sharex=True)
    for j, ev in enumerate(["crash", "burst"]):
        for sc in ["modulo", "ring-v100", "maglev", "anchor-a64", "memento", "chbl-e0.25", "rjch-e0.25", "lrh-c4"]:
            g = ts[(ts.scheme == sc) & (ts.event == ev)].groupby("t").mean(numeric_only=True).reset_index()
            if not len(g):
                continue
            axs[0, j].plot(g.t - event_at, g.hit_ratio, marker=MARK[sc], label=lab(sc), markevery=2)
            axs[1, j].plot(g.t - event_at, g.backend_rps, marker=MARK[sc], label=lab(sc), markevery=2)
        axs[0, j].set_title({"crash": "crash of one arbitrary server", "burst": "burst: 3 simultaneous crashes"}[ev])
        axs[0, j].set_ylabel("hit ratio")
        axs[1, j].set_ylabel("backing-store req/s")
        axs[1, j].set_xlabel("time since event (s)")
        for ax in axs[:, j]:
            ax.axvline(0, color="k", lw=0.6, ls=":")
            ax.grid(alpha=0.3)
    axs[0, 0].legend(fontsize=5.5, ncol=2)
    fig.tight_layout()
    save(fig, "e3_timeline")

    fig, axs = plt.subplots(1, 2, figsize=(7.2, 2.2), sharex=True)
    for sc in ["modulo", "ring-v100", "maglev", "memento", "chbl-e0.25", "rjch-e0.25"]:
        g = ts[(ts.scheme == sc) & (ts.event == "crash")].groupby("t").mean(numeric_only=True).reset_index()
        axs[0].plot(g.t - event_at, g.p99_us / 1000, marker=MARK[sc], label=lab(sc), markevery=2)
        g = ts[(ts.scheme == sc) & (ts.event == "join")].groupby("t").mean(numeric_only=True).reset_index()
        axs[1].plot(g.t - event_at, g.hit_ratio, marker=MARK[sc], label=lab(sc), markevery=2)
    axs[0].set_yscale("log")
    axs[0].set_ylabel("p99 latency (ms), crash")
    axs[1].set_ylabel("hit ratio, join")
    for ax in axs:
        ax.set_xlabel("time since event (s)")
        ax.axvline(0, color="k", lw=0.6, ls=":")
        ax.grid(alpha=0.3)
    axs[0].legend(fontsize=5.5, ncol=2)
    fig.tight_layout()
    save(fig, "e3_p99_join")


# ------------------------------------------------- E5 churn with a tight store
E5_SCHEMES = ["modulo", "ring-v100", "maglev", "memento", "chbl-e0.25", "rjch-e0.25"]
E5_CAP = 2400.0


def e5():
    p = os.path.join(RES, "live", "e5_timeseries.csv")
    if not os.path.exists(p):
        return
    ts = pd.read_csv(p)
    ev_at = 6
    rows = []
    for (sc, ev, rep), g in ts.groupby(["scheme", "event", "rep"]):
        g = g.sort_values("t")
        pre, post = g[g.t < ev_at], g[g.t >= ev_at]
        rows.append(dict(scheme=sc, event=ev, rep=rep, util=pre.backend_rps.mean() / E5_CAP,
                         base_p99=pre.p99_us.median() / 1000, peak_backend=post.backend_rps.max(),
                         peak_queue=post.backend_max_wait.max(), worst_p99=post.p99_us.max() / 1000,
                         worst_p50=post.p50_us.max() / 1000, slow_s=int((post.p99_us > 100000).sum()),
                         dip=pre.hit_ratio.mean() - post.hit_ratio.min()))
    per = pd.DataFrame(rows)
    if per.empty:
        return
    a = agg(per, ["scheme", "event"], ["util", "base_p99", "peak_backend", "peak_queue", "worst_p99", "worst_p50", "slow_s", "dip"])
    a.to_csv(os.path.join(RES, "agg_e5.csv"), index=False)
    out = []
    for sc in E5_SCHEMES:
        g = a[a.scheme == sc]
        if not len(g):
            continue
        r = [tex(lab(sc)), f"{100 * g.util.mean():.0f}"]
        for ev in ["crash", "burst"]:
            x = g[g.event == ev]
            if not len(x):
                r += ["--"] * 3
                continue
            x = x.iloc[0]
            r += [fmt(x.worst_p50, x.worst_p50_ci, 0), fmt(x.worst_p99, x.worst_p99_ci, 0), fmt(x.slow_s, x.slow_s_ci, 1)]
        out.append(r)
    write_table("e5", ["Scheme", "store load \\%", "worst p50 ms", "worst p99 ms", "slow s",
                       "worst p50 ms", "worst p99 ms", "slow s"], out, "lc|ccc|ccc",
                group=" & & \\multicolumn{3}{c|}{crash} & \\multicolumn{3}{c}{burst (3 crashes)}")

    fig, axs = plt.subplots(2, 2, figsize=(7.2, 4.0), sharex=True)
    for j, ev in enumerate(["crash", "burst"]):
        for sc in E5_SCHEMES:
            g = ts[(ts.scheme == sc) & (ts.event == ev)].groupby("t").median(numeric_only=True).reset_index()
            if not len(g):
                continue
            axs[0, j].plot(g.t - ev_at, g.p99_us / 1000, marker=MARK[sc], label=lab(sc), markevery=2)
            axs[1, j].plot(g.t - ev_at, g.backend_max_wait, marker=MARK[sc], label=lab(sc), markevery=2)
        axs[0, j].set_title({"crash": "crash of one server", "burst": "burst: 3 simultaneous crashes"}[ev])
        axs[0, j].set_yscale("log")
        axs[0, j].set_ylabel("p99 latency (ms)")
        axs[1, j].set_ylabel("queued at store")
        axs[1, j].set_xlabel("time since event (s)")
        for ax in axs[:, j]:
            ax.axvline(0, color="k", lw=0.6, ls=":")
            ax.grid(alpha=0.3)
    axs[0, 0].legend(fontsize=5.5, ncol=2)
    fig.tight_layout()
    save(fig, "e5_tight_store")


# ------------------------------------------- E6 capacity-limited cache servers
E6_SCHEMES = ["ring-v100", "maglev", "memento", "chbl-e0.05", "chbl-e0.25", "rjch-e0.25"]


def e6():
    rows = []
    for r in [6000, 8000]:
        p = os.path.join(RES, "live", f"e6_r{r}_timeseries.csv")
        if not os.path.exists(p):
            continue
        ts = pd.read_csv(p)
        sm = pd.read_csv(os.path.join(RES, "live", f"e6_r{r}_summary.csv"))
        for (sc, rep), g in ts.groupby(["scheme", "rep"]):
            x = sm[(sm.scheme == sc) & (sm.rep == rep)]
            rows.append(dict(scheme=sc, rate=r, rep=rep, hit=g.hits.sum() / (g.hits.sum() + g.misses.sum()),
                             p50=g.p50_us.median() / 1000, p99=g.p99_us.median() / 1000,
                             timeouts=g.cache_errors.sum() / g.sent.sum(), backend=g.backend_rps.mean(),
                             maxmean=x.req_max_mean.iloc[0] if len(x) else np.nan))
    if not rows:
        return
    per = pd.DataFrame(rows)
    a = agg(per, ["scheme", "rate"], ["hit", "p50", "p99", "timeouts", "backend", "maxmean"])
    a.to_csv(os.path.join(RES, "agg_e6.csv"), index=False)
    out = []
    for sc in E6_SCHEMES:
        r = [tex(lab(sc))]
        for rate in [6000, 8000]:
            g = a[(a.scheme == sc) & (a.rate == rate)]
            if not len(g):
                r += ["--"] * 4
                continue
            g = g.iloc[0]
            r += [fmt(g.hit, g.hit_ci, 3), fmt(g.p99, g.p99_ci, 1), fmt(100 * g.timeouts, 100 * g.timeouts_ci, 1),
                  fmt(g.backend, g.backend_ci, 0)]
        g = a[(a.scheme == sc) & (a.rate == 8000)]
        r.append(f"{g.maxmean.iloc[0]:.2f}" if len(g) else "--")
        out.append(r)
    write_table("e6", ["Scheme", "hit ratio", "typ.\\ p99 ms", "timeouts \\%", "store req/s",
                       "hit ratio", "typ.\\ p99 ms", "timeouts \\%", "store req/s", "max/mean"], out, "lcccc|ccccc",
                group=" & \\multicolumn{4}{c|}{6\\,000 requests/s} & \\multicolumn{5}{c}{8\\,000 requests/s}")


# ------------------------------------------------- network sensitivity check
NET = [("live", "Docker + netem"), ("live_nonetem", "Docker, no netem"), ("multihost", "3 hosts, LAN")]


def netcheck():
    cols = {}
    for d, _ in NET:
        p = os.path.join(RES, d, "e2_timeseries.csv")
        if not os.path.exists(p):
            continue
        ts = pd.read_csv(p)
        ts = ts[(ts.workload == "zipf") & (ts.alpha == 0.99) & (ts.n == 16)]
        if ts.empty:
            continue
        per = ts.groupby(["scheme", "rep"]).apply(
            lambda g: pd.Series(dict(hit=g.hits.sum() / (g.hits.sum() + g.misses.sum()),
                                     p50=g.p50_us.median() / 1000, p99=g.p99_us.median() / 1000)),
            include_groups=False).reset_index()
        e2a = agg(per, ["scheme"], ["hit", "p50", "p99"])
        _, cr = churn_runs(d)
        e3a = agg(cr[cr.event == "crash"], ["scheme"], ["dip", "extra_backend"]) if cr is not None and not cr.empty else None
        cols[d] = (e2a, e3a)
    if not cols:
        return
    out = []
    for sc in LIVE:
        r = [tex(lab(sc))]
        for metric in ["hit", "p50", "p99", "dip"]:
            for d, _ in NET:
                if d not in cols:
                    r.append("--")
                    continue
                e2a, e3a = cols[d]
                src = e3a if metric == "dip" else e2a
                g = src[src.scheme == sc] if src is not None else []
                if not len(g):
                    r.append("--")
                    continue
                v = g[metric].iloc[0]
                r.append({"hit": f"{v:.3f}", "p50": f"{v:.2f}", "p99": f"{v:.1f}", "dip": f"{100 * v:.1f}"}[metric])
        out.append(r)
    hdr = ["Scheme"] + ["netem", "none", "LAN"] * 4
    write_table("netcheck", hdr, out, "l|ccc|ccc|ccc|ccc",
                group=" & \\multicolumn{3}{c|}{hit ratio} & \\multicolumn{3}{c|}{p50 ms} & "
                      "\\multicolumn{3}{c|}{typical p99 ms} & \\multicolumn{3}{c}{crash dip (points)}")
    with open(os.path.join(TAB, "netcheck_stats.tex"), "w") as fh:
        for d, name in NET:
            if d in cols:
                e2a, e3a = cols[d]
                fh.write(f"% {name}: hit {e2a.hit.min():.3f}-{e2a.hit.max():.3f}, p50 {e2a.p50.min():.2f}-{e2a.p50.max():.2f}, "
                         f"p99 {e2a.p99.min():.1f}-{e2a.p99.max():.1f}\n")


if __name__ == "__main__":
    for fn in [e1, remap, rjval, traceval, e4, e2, e3, e5, e6, netcheck]:
        try:
            fn()
            print("ok", fn.__name__)
        except Exception as ex:  # keep producing the other outputs
            print("FAILED", fn.__name__, repr(ex), file=sys.stderr)
            raise
