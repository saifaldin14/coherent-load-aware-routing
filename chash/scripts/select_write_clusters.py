#!/usr/bin/env python3
"""Clusters for the write-action runs (paper/REGISTRATIONS.md, "Delete, update or
install on real memcached"): eight at evenly spaced ranks of the simulated saving of
install against delete (empty start, cache of 25% of the data), among summary clusters
whose mean value size times 20,000 requests/s is under 50 MB/s, plus clusters 7 and 12."""
import os

import pandas as pd

R = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "results", "paper_survey")
d = pd.read_csv(os.path.join(R, "explore.csv"))
size = pd.read_csv(os.path.join(R, "survey.csv")).query("window == 1").set_index("cluster").mean_value_bytes
d = d[(d.cache_frac == 0.25) & (d.start == "empty")]
d = d[(d.reads >= 0.01 * (d.reads + d.writes)) & (d.db_delete >= 0.01 * d.reads)]
d = d[d.cluster.map(size) * 20000 < 50e6].copy()
d["saving"] = 100 * (1 - d.db_allocate / d.db_delete)
d = d.sort_values(["saving", "cluster"]).reset_index(drop=True)
chosen = [d.cluster[round(i * (len(d) - 1) / 7)] for i in range(8)]
chosen += [c for c in ("cluster7", "cluster12") if c not in chosen]
print(" ".join(chosen))
