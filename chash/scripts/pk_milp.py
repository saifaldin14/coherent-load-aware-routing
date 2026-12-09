#!/usr/bin/env python3
"""MILP oracle and LP-rounding bound for the per-key treatment problem.

Reads instances exported by `sim perkey -export DIR` and, for each one,
solves the multiple-choice assignment

    min  sum_k sum_o db_ko x_ko + sum_s p_s
    s.t. sum_o x_ko = 1                          for every key k
         L_s = base_s + sum_ko ops_kos x_ko      for every server s
         p_s >= a_j L_s + b_j                    (convex lower envelope of pen_s)
         x binary

with HiGHS (scipy.optimize.milp), its LP relaxation, and the LP-rounding
algorithm (every fractional key rounded to N, the treatment that is
componentwise cheapest in cache operations, so loads do not increase). All
policies are evaluated with the same cost table (equal read split for R) and
the exact penalty. Output: one CSV row per instance and policy.

Bound (paper appendix): an extreme point of the LP has at most |S| keys with
a fractional assignment (K + |S| equality/load rows), so
    rounding <= OPT_LP + sum_{k in F} r_k  <= OPT_IP + |S| * max_k r_k.
"""
import glob
import json
import math
import os
import sys

import numpy as np
from scipy.optimize import Bounds, LinearConstraint, milp
from scipy.sparse import lil_matrix


def pt(rho, mu, t):
    if rho >= 1:
        return 1.0
    if rho <= 0:
        return 0.0
    return rho * math.exp(-2 * (1 - rho) * mu * t / rho)


def pen(L, mu, cap, timeout, h):
    c = 0.0
    capL = cap * mu
    if L > capL:
        c += (L - capL) * h / (2 - h)
        L = capL
    return c + L * pt(L / mu, mu, timeout)


def envelope(mu, cap, timeout, h, Lmax):
    """Lower convex envelope of pen on [0, Lmax] as tangent lines (a, b)."""
    xs = np.linspace(0, Lmax, 400)
    ys = np.array([pen(x, mu, cap, timeout, h) for x in xs])
    hull = []
    for x, y in zip(xs, ys):  # lower hull (monotone chain)
        while len(hull) >= 2:
            (x1, y1), (x2, y2) = hull[-2], hull[-1]
            if (x2 - x1) * (y - y1) - (y2 - y1) * (x - x1) <= 0:
                hull.pop()
            else:
                break
        hull.append((x, y))
    lines = []
    for (x1, y1), (x2, y2) in zip(hull, hull[1:]):
        a = (y2 - y1) / (x2 - x1)
        lines.append((a, y1 - a * x1))
    return lines


def evaluate(inst, choice_of_key):
    P = inst["params"]
    loads = {int(s): b for s, b in inst["base"].items()}
    db = 0.0
    for k in inst["keys"]:
        o = choice_of_key(k)
        db += o["db"]
        for s, x in o["ops"]:
            loads[int(s)] += x
    for s, L in loads.items():
        db += pen(L, P["mu"], P["shed_cap"], P["timeout"], inst["servers"][str(s)]["Hit"])
    return db


def solve(inst, integral, time_limit=120):
    P = inst["params"]
    keys = inst["keys"]
    servers = sorted(int(s) for s in inst["base"])
    sidx = {s: i for i, s in enumerate(servers)}
    nx = sum(len(k["options"]) for k in keys)
    nS = len(servers)
    # variables: x (nx), L (nS), p (nS)
    nv = nx + 2 * nS
    c = np.zeros(nv)
    rows, lo, hi = [], [], []
    A = lil_matrix((len(keys) + nS + nS * 450, nv))
    r = 0
    col = 0
    owner = []
    for ki, k in enumerate(keys):
        for o in k["options"]:
            c[col] = o["db"]
            A[r, col] = 1
            for s, x in o["ops"]:
                A[len(keys) + sidx[int(s)], col] = x
            owner.append((ki, o))
            col += 1
        lo.append(1)
        hi.append(1)
        r += 1
    for s in servers:  # L_s - sum ops x = base_s
        A[r, nx + sidx[s]] = -1
        lo.append(-inst["base"][str(s)])
        hi.append(-inst["base"][str(s)])
        r += 1
    Lmax = 3 * P["mu"] + max(inst["base"].values())
    for s in servers:
        for a, b in envelope(P["mu"], P["shed_cap"], P["timeout"], inst["servers"][str(s)]["Hit"], Lmax):
            # p_s - a L_s >= b
            A[r, nx + nS + sidx[s]] = 1
            A[r, nx + sidx[s]] = -a
            lo.append(b)
            hi.append(np.inf)
            r += 1
    A = A[:r].tocsr()
    c[nx + nS:] = 1
    integrality = np.zeros(nv)
    if integral:
        integrality[:nx] = 1
    lb = np.zeros(nv)
    ub = np.full(nv, np.inf)
    ub[:nx] = 1
    res = milp(c, constraints=LinearConstraint(A, lo, hi), integrality=integrality, bounds=Bounds(lb, ub),
               options={"time_limit": time_limit, "mip_rel_gap": 1e-4})
    if res.x is None:
        return None
    x = res.x[:nx]
    return res, x, owner


def main():
    d = sys.argv[1] if len(sys.argv) > 1 else "/tmp/pkx"
    out = sys.argv[2] if len(sys.argv) > 2 else "results/perkey_milp.csv"
    rows = []
    for path in sorted(glob.glob(os.path.join(d, "*.json"))):
        inst = json.load(open(path))
        P = inst["params"]
        tail = inst["tail_db"]
        byh = {k["h"]: {o["c"]: o for o in k["options"]} for k in inst["keys"]}
        res = {}
        for pol, ch in inst["choices"].items():
            res[pol] = evaluate(inst, lambda k: byh[k["h"]][ch[k["h"]]])
        lp = solve(inst, integral=False)
        ip = solve(inst, integral=True)
        lp_obj = lp[0].fun if lp else math.nan
        ip_obj = ip[0].fun if ip else math.nan
        # LP rounding: integral keys keep their option, fractional keys -> N.
        nfrac, frac_r = 0, 0.0
        if lp:
            _, x, owner = lp
            pick = {}
            best = {}
            for (ki, o), v in zip(owner, x):
                best.setdefault(ki, []).append((v, o))
            for ki, opts in best.items():
                v, o = max(opts, key=lambda t: t[0])
                if v > 1 - 1e-6:
                    pick[ki] = o
                else:
                    nfrac += 1
                    frac_r += inst["keys"][ki]["r"]
                    pick[ki] = next(oo for _, oo in opts if oo["c"].startswith("N"))
            pos = {id(kk): i for i, kk in enumerate(inst["keys"])}
            res["lp-round"] = evaluate(inst, lambda k: pick[pos[id(k)]])
            # Empirical variant: fractional keys take their largest LP option.
            pick2 = {ki: max(opts, key=lambda t: t[0])[1] for ki, opts in best.items()}
            res["lp-argmax"] = evaluate(inst, lambda k: pick2[pos[id(k)]])
        if ip:
            _, x, owner = ip
            pick = {}
            for (ki, o), v in zip(owner, x):
                if v > 0.5:
                    pick[ki] = o
            pos = {id(kk): i for i, kk in enumerate(inst["keys"])}
            res["milp"] = evaluate(inst, lambda k: pick[pos[id(k)]])
        maxr = max(k["r"] for k in inst["keys"])
        for pol, v in res.items():
            rows.append(dict(alpha=P["alpha"], alpha_w=P["alpha_w"], rho=P["rho"], read=P["read"], **{"lambda": P["lambda"]},
                             rep=int(P["rep"]), policy=pol, hot_db=v, db=v + tail, lp_bound=lp_obj + tail, milp_obj=ip_obj + tail,
                             n_frac=nfrac, frac_r=frac_r, bound_add=len(inst["base"]) * maxr))
        print(os.path.basename(path), "pk", round(res.get("pk", math.nan) + tail), "milp", round(res.get("milp", math.nan) + tail),
              "lp", round(lp_obj + tail), "round", round(res.get("lp-round", math.nan) + tail), "nfrac", nfrac, flush=True)
    import csv
    os.makedirs(os.path.dirname(out) or ".", exist_ok=True)
    with open(out, "w", newline="") as fh:
        w = csv.DictWriter(fh, fieldnames=list(rows[0].keys()))
        w.writeheader()
        w.writerows(rows)


if __name__ == "__main__":
    main()
