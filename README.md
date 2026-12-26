# How to Read a Cache Trace Before Choosing a Write Policy

Artifact for the paper of the same name (Saif Al-Din Ali and Hanan Mohamed, University of Waterloo).

The paper compares deleting, updating and installing values in look-aside caches. It asks when two reconstructions of the same workload lead to incompatible recommendations, and when the recommended action survives even though the predicted savings do not. It uses traces from 54 Twitter cache clusters and 40 Meta applications, followed by same-window and disjoint-window memcached replays. The offline and online selectors are evaluated alongside the three constant actions. The supplement reports workload-level results, coherent hot-key replication and a comparison of ten key-to-server mappings.

| Path | Contents |
|---|---|
| `paper/vldb.pdf`, `paper/vldb.tex` | the paper |
| `paper/appendix.pdf` | supplement: per-cluster and per-configuration results, CoLA, the mapping comparison |
| `paper/REGISTRATIONS.md` | hypotheses written before each experiment, their outcomes, and the experiments that were discarded |
| `paper/REPRODUCE.md` | how to rerun the smoke test, the correctness checks and the full experiments |
| `paper/CLAIMS.md` | each claim in the paper, the strength of its evidence, and the data or check that supports it |
| `ARTIFACT.md` | artifact guide: environment, what each script regenerates, expected run times |
| `chash/DATA_DICTIONARY.md` | every column of the result files |
| `paper/related_work_matrix.md` | the related-work comparison and how it was searched |
| `paper/spec/` | TLA+ specification of the look-aside protocol and TLC configurations |
| `paper/eval/` | generated number macros, tables and figures |
| `chash/` | Go testbed (cache servers, proxies, controller, benchmark runner), analysis scripts, raw results with checksums |

Quick start (Go 1.24.2; Python 3.12 with `pip install -r chash/requirements.txt`):

```
cd chash
go build -o /tmp/tracetool ./cmd/tracetool
bash scripts/quick_check.sh /tmp/tracetool   # small examples of how write actions differ
python3 scripts/merge_results.py             # build the derived paper_final inputs
python3 scripts/write_numbers.py ../paper    # score the archived simulations and live measurements
bash scripts/smoke.sh        # supplement, about 3 minutes on one machine: CH-BL with primary-only invalidation is stale, CoLA is coherent
bash scripts/make_paper.sh   # regenerate every number, table and figure from the archived results and build the paper
```

## Licence

The code and documentation are released under the MIT licence (`LICENSE`). The Twitter trace samples in `chash/data/twitter/` come from the Twitter cache traces (twitter/cache-trace), released under CC BY 4.0.
