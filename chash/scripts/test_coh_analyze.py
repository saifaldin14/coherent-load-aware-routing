#!/usr/bin/env python3
"""Regression tests for the analysis scripts (run: python3 scripts/test_coh_analyze.py).

They check the scheme labelling used in every table, and run coh_numbers.py on
a small synthetic result set whose answers are known, so a change in a column
name, a filter or a formula shows up before it reaches the paper.
"""
import csv
import os
import subprocess
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
sys.argv = sys.argv[:1]
import coh_analyze  # noqa: E402

COLS = ["exp", "spec", "workload", "alpha", "rate", "read", "n", "proxies", "event", "rep", "throughput",
        "error_share", "hit", "db_rate", "db_reads", "p50_ms", "p99_ms", "p999_ms", "timeout_share", "bypass_share",
        "failovers_per_s", "invalidations_per_write", "lease_giveup_per_s", "fills_rejected_per_s", "stale",
        "checked", "stale_per_million", "max_rho", "mean_rho", "replicated_keys", "extra_replicas",
        "shedding_servers", "max_lag_ms", "unchecked", "malformed", "write_errors"]


def row(spec, rep, db_reads, stale, checked=100000, proxies=4, read=0.9, timeout=0.0, rho=0.9, p99=20.0):
    r = dict.fromkeys(COLS, 0)
    r.update(exp="stale", spec=spec, workload="zipf", alpha=0.99, rate=20000, read=read, n=16, proxies=proxies,
             event="none", rep=rep, db_reads=db_reads, stale=stale, checked=checked,
             stale_per_million=stale / checked * 1e6, timeout_share=timeout, max_rho=rho, p99_ms=p99, hit=0.7,
             throughput=20000)
    return r


class LabelTest(unittest.TestCase):
    def test_modes(self):
        L = coh_analyze.label
        self.assertEqual(L("chbl-e0.25+naive"), ("CH-BL", "primary-only"))
        self.assertEqual(L("chbl-e0.25"), ("CH-BL", "local tracking"))
        self.assertEqual(L("chbl-e0.25+coh"), ("CH-BL", "whole candidate set"))
        self.assertEqual(L("chbl-e0.25+coh4"), ("CH-BL", "whole candidate set, c=4"))
        self.assertEqual(L("pkg"), ("PKG", "whole candidate set"))
        self.assertEqual(L("cola"), ("CoLA (hot set)", "update + shedding"))
        self.assertEqual(L("memento+shed"), ("CH (no load balancing)", "shedding"))
        self.assertEqual(L("chbl-e0.25+shed"), ("CH-BL", "local tracking + shedding"))
        self.assertEqual(L("memento+upd"), ("CH (no load balancing)", "in-place updates"))


class NumbersTest(unittest.TestCase):
    def test_known_values(self):
        with tempfile.TemporaryDirectory() as tmp:
            res, out = os.path.join(tmp, "res"), os.path.join(tmp, "paper")
            os.makedirs(res)
            rows = [row("cola", 0, 4000, 0), row("cola", 1, 4200, 0),
                    row("memento", 0, 6000, 0), row("memento", 1, 6200, 0),
                    row("chbl-e0.25", 0, 6100, 200), row("chbl-e0.25", 1, 6100, 250),
                    row("chbl-e0.25+naive", 0, 5000, 9000), row("chbl-e0.25+naive", 1, 5000, 8000)]
            with open(os.path.join(res, "stale_summary.csv"), "w", newline="") as fh:
                w = csv.DictWriter(fh, COLS)
                w.writeheader()
                w.writerows(rows)
            subprocess.run([sys.executable, os.path.join(HERE, "coh_numbers.py"), res, out], check=True,
                           capture_output=True)
            text = open(os.path.join(out, "eval", "numbers.tex")).read()
            self.assertIn(r"\newcommand{\numstaleCHBL}{8.5\%\xspace}", text)  # (9000+8000)/2 / 1e5
            self.assertIn(r"\newcommand{\numdbCola}{4,100\xspace}", text)
            self.assertIn(r"\newcommand{\numcolaVsCH}{33\%\xspace}", text)    # 1 - 4100/6100
            self.assertIn(r"\newcommand{\numstaleLocalFour}{2,250\xspace}", text)
            self.assertIn(r"\newcommand{\numrepsMin}{2\xspace}", text)
            # Best coherent-by-design baseline is CH (CH-BL with tracking is measured only);
            # paired per-repeat gaps 33.3 and 32.3 points give a t(1) half-width of 6.8.
            self.assertIn(r"\newcommand{\numnameBestCoh}{CH\xspace}", text)
            self.assertIn(r"\newcommand{\numcolaVsBestCoh}{33\%\xspace}", text)
            self.assertIn(r"\newcommand{\numcolaVsBestCohCI}{7\xspace}", text)
            self.assertIn(r"\newcommand{\numlowRuns}{0\xspace}", text)
            self.assertIn(r"\newcommand{\numstaleCoh}{0\xspace}", text)


if __name__ == "__main__":
    unittest.main(argv=sys.argv[:1], verbosity=1)
