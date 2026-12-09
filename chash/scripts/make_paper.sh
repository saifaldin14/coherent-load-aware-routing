#!/usr/bin/env bash
# Rebuild every paper number, table and figure from the archived results, then
# the PDFs. With SYNC=1 it first copies the result CSVs and run manifests from
# the cluster front end (baron, via rift).
#   bash scripts/make_paper.sh          # from archived results/paper/
#   SYNC=1 bash scripts/make_paper.sh   # refresh from the cluster first
set -eu
cd "$(dirname "$0")/.."
RES=results/paper
PAPER=../paper
if [ "${SYNC:-0}" = 1 ]; then
  for f in stale_summary stale_extra stale_seconds main_summary main_extra; do
    ssh rift "ssh -n baron 'cat /tmp/chash-paper/res/$f.csv'" > "$RES/$f.csv"
  done
  for f in stale main; do
    ssh rift "ssh -n baron 'cat /tmp/chash-paper/res/${f}_manifest.jsonl 2>/dev/null'" > "$RES/${f}_manifest.jsonl" || true
  done
fi
python3 scripts/test_coh_analyze.py
python3 scripts/coh_analyze.py "$RES" "$PAPER" > /dev/null
python3 scripts/coh_figs.py "$RES" "$PAPER" > /dev/null
python3 scripts/coh_numbers.py "$RES" "$PAPER"
# Part I (comparison of mappings): tables from scripts/analyze.py, then figures and numbers.
python3 scripts/analyze.py > /dev/null
for t in e1_balance:e1 e3_remap:remap e3_all:e3 e4_cost:e4 rjch_validation:rjval e2_alpha099:e2 \
         e2_trace:e2trace e5:e5 e6:e6 netcheck:net e2_n:e2n trace_validation:traces; do
  cp "report/tables/${t%%:*}.tex" "$PAPER/eval/tex/cmp_${t##*:}.tex"
done
python3 scripts/comp_figs.py results "$PAPER" > /dev/null
python3 scripts/comp_numbers.py results "$PAPER"
cd "$PAPER"
for t in vldb appendix; do
  latexmk -pdf -interaction=nonstopmode -quiet "$t.tex" > /dev/null
  grep -q "^!" "$t.log" && { echo "LaTeX error in $t.tex"; exit 1; }
  latexmk -c "$t.tex" > /dev/null 2>&1
done
echo "built $PAPER/vldb.pdf and $PAPER/appendix.pdf"
