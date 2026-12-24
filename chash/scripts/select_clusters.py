#!/usr/bin/env python3
"""Pick the clusters to replay, by the rule in paper/REGISTRATIONS.md ("Trace runs on
real memcached"): among clusters in the summary whose mean value size times 20,000
requests/s is under 50 MB/s, sort by predicted update-all saving (1 s refill window),
take 8 at evenly spaced ranks from lowest to highest, plus clusters 34 and 7.

Usage: python3 scripts/select_clusters.py [results/paper_survey/survey.csv]
"""
import sys

import pandas as pd

d = pd.read_csv(sys.argv[1] if len(sys.argv) > 1 else "results/paper_survey/survey.csv")
p = d[d.window == 1]
included = (p.reads >= 0.01 * (p.reads + p.writes)) & (p.db_delete >= 0.01 * p.reads)
p = p[included & (p.mean_value_bytes * 20000 < 50e6)].copy()
p["saving"] = 1 - p.db_updall / p.db_delete
p = p.sort_values(["saving", "cluster"]).reset_index(drop=True)
ranks = [round(i * (len(p) - 1) / 7) for i in range(8)]
chosen = list(p.cluster.iloc[ranks])
chosen += [c for c in ("cluster34", "cluster7") if c not in chosen]
print(" ".join(chosen))
for c in chosen:
    r = d[(d.window == 1) & (d.cluster == c)].iloc[0]
    print(f"# {c}: predicted saving {100 * (1 - r.db_updall / r.db_delete):.1f}%", file=sys.stderr)
