"""Replace the CoLA rows ("cola", "pegasus+upd") of results/paper with the
rerun made with the released prototype (scripts/paper_queue_ttl.sh).

Usage: python3 scripts/merge_ttl_rerun.py <rerun dir> [results/paper]
The replaced rows are kept in <results>/pre_ttl_fix/ for comparison.
"""
import os
import sys

import pandas as pd

SPECS = {"cola", "pegasus+upd"}
FILES = [f"{e}_{k}" for e in ("stale", "main") for k in ("summary", "seconds", "extra")]


def main():
    new_dir = sys.argv[1]
    res = sys.argv[2] if len(sys.argv) > 2 else "results/paper"
    old_dir = os.path.join(res, "pre_ttl_fix")
    os.makedirs(old_dir, exist_ok=True)
    for f in FILES:
        path = os.path.join(res, f + ".csv")
        old = pd.read_csv(path)
        new = pd.read_csv(os.path.join(new_dir, f + ".csv"))
        assert list(new.columns) == list(old.columns), f
        assert set(new["spec"]) <= SPECS, (f, set(new["spec"]))
        hit = old["spec"].isin(SPECS)
        backup = os.path.join(old_dir, f + ".csv")
        if not os.path.exists(backup):
            old[hit].to_csv(backup, index=False)
        merged = pd.concat([old[~hit], new], ignore_index=True)
        merged.to_csv(path, index=False)
        print(f"{f}: replaced {hit.sum()} rows with {len(new)}")
    for e in ("stale", "main"):
        src = os.path.join(new_dir, f"{e}_manifest.jsonl")
        if os.path.exists(src):
            with open(src) as s, open(os.path.join(res, f"{e}_manifest.jsonl"), "a") as d:
                d.write(s.read())


if __name__ == "__main__":
    main()
