#!/usr/bin/env bash
# Rebuild every paper number, table and figure from the archived results, then
# the PDFs. With SYNC=1 it first copies the result CSVs and run manifests from
# the cluster front end (baron, via rift).
#   bash scripts/make_paper.sh          # from results/paper_final (merged by merge_results.py)
#   SYNC=1 bash scripts/make_paper.sh   # refresh from the cluster first
# The coherence numbers come from campaign v2 (registered in paper/REGISTRATIONS.md);
# the archived v1 rows stay in results/paper/ and are not used.
set -eu
cd "$(dirname "$0")/.."
RES=results/paper_v2
PAPER=../paper
if [ "${SYNC:-0}" = 1 ]; then
  mkdir -p "$RES"
  for e in stale main; do
    for f in summary extra seconds overhead; do
      ssh rift "ssh -n baron 'cat /tmp/chash-paper/res_v2/${e}_$f.csv 2>/dev/null'" > "$RES/${e}_$f.csv" || true
      [ -s "$RES/${e}_$f.csv" ] || rm -f "$RES/${e}_$f.csv"
    done
    ssh rift "ssh -n baron 'cat /tmp/chash-paper/res_v2/${e}_manifest.jsonl 2>/dev/null'" > "$RES/${e}_manifest.jsonl" || true
    [ -s "$RES/${e}_manifest.jsonl" ] || rm -f "$RES/${e}_manifest.jsonl"
  done
  # Real memcached and store-assigned versions (paper_queue_mc.sh, paper_queue_upd.sh).
  mkdir -p results/paper_mc
  for f in mc_summary mc_extra mc_overhead mc_seconds dbver_summary dbver_extra dbver_overhead dbver_seconds; do
    ssh rift "ssh -n baron 'cat /tmp/chash-paper/res_mc/$f.csv'" > "results/paper_mc/$f.csv"
  done
  for f in mc_manifest.jsonl dbver_manifest.jsonl mccal_cluster.json mccal_cluster.log; do
    ssh rift "ssh -n baron 'cat /tmp/chash-paper/res_mc/$f'" > "results/paper_mc/$f"
  done
fi
if [ "${SYNC:-0}" = 1 ]; then
  # Campaign v3 (protocol fixes, registered in paper/REGISTRATIONS.md).
  mkdir -p results/paper_v3
  for f in stale_summary stale_extra stale_overhead stale_seconds main_summary main_extra main_overhead main_seconds \
           mc_summary mc_extra mc_overhead mc_seconds dbver_summary dbver_extra dbver_overhead dbver_seconds; do
    ssh rift "ssh -n baron 'cat /tmp/chash-paper/res_v3/$f.csv 2>/dev/null'" > "results/paper_v3/$f.csv" || true
    [ -s "results/paper_v3/$f.csv" ] || rm -f "results/paper_v3/$f.csv"
  done
  for f in stale_manifest.jsonl main_manifest.jsonl mc_manifest.jsonl dbver_manifest.jsonl mccal_cluster.json mccal_cluster.log; do
    ssh rift "ssh -n baron 'cat /tmp/chash-paper/res_v3/$f 2>/dev/null'" > "results/paper_v3/$f" || true
    [ -s "results/paper_v3/$f" ] || rm -f "results/paper_v3/$f"
  done
  # 8-proxy rerun, and the update-or-delete campaign (paper_queue_ud.sh).
  for pair in v3p8:stale ud:udz wr:write; do
    dir=results/paper_${pair%:*} exp=${pair#*:}
    mkdir -p $dir
    for f in summary extra overhead seconds; do
      ssh rift "ssh -n baron 'cat /tmp/chash-paper/res_${pair%:*}/${exp}_$f.csv 2>/dev/null'" > $dir/${exp}_$f.csv || true
      [ -s $dir/${exp}_$f.csv ] || rm -f $dir/${exp}_$f.csv
    done
    ssh rift "ssh -n baron 'cat /tmp/chash-paper/res_${pair%:*}/${exp}_manifest.jsonl 2>/dev/null'" > $dir/${exp}_manifest.jsonl || true
    [ -s $dir/${exp}_manifest.jsonl ] || rm -f $dir/${exp}_manifest.jsonl
  done
  mkdir -p results/paper_wait
  for f in stale_summary stale_extra stale_overhead stale_seconds mc_summary mc_extra mc_overhead mc_seconds; do
    ssh rift "ssh -n baron 'cat /tmp/chash-paper/res_wait/$f.csv 2>/dev/null'" > "results/paper_wait/$f.csv" || true
    [ -s "results/paper_wait/$f.csv" ] || rm -f "results/paper_wait/$f.csv"
  done
  for f in stale_manifest.jsonl mc_manifest.jsonl; do
    ssh rift "ssh -n baron 'cat /tmp/chash-paper/res_wait/$f 2>/dev/null'" > "results/paper_wait/$f" || true
    [ -s "results/paper_wait/$f" ] || rm -f "results/paper_wait/$f"
  done
fi
python3 scripts/merge_results.py
RES=results/paper_final
python3 scripts/test_coh_analyze.py
python3 scripts/coh_analyze.py "$RES" "$PAPER" > /dev/null
python3 scripts/coh_figs.py "$RES" "$PAPER" > /dev/null
python3 scripts/coh_numbers.py "$RES" "$PAPER"
python3 scripts/tla_table.py "$PAPER" > /dev/null
# Delete, update or install: simulation, predictions and memcached runs (registered in paper/REGISTRATIONS.md).
python3 scripts/write_numbers.py "$PAPER"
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
