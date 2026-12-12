# Coherent Load-Aware Routing for Look-Aside Caches

Artifact for the paper *Consistent Hashing for Look-Aside Caches: An Experimental Comparison and Coherent Load-Aware Routing* (Saif Al-Din Ali, University of Waterloo).

The paper compares ten key-to-server mappings end to end in a live cache, shows that load-aware routers (bounded-load hashing as in Envoy and HAProxy, D-Choices, PKG) serve stale data in front of a mutable database, and presents CoLA, which spreads only an agreed hot set and keeps its copies coherent.

| Path | Contents |
|---|---|
| `paper/vldb.pdf`, `paper/vldb.tex` | the paper |
| `paper/appendix.pdf` | per-configuration result tables with 95% confidence intervals |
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
bash scripts/smoke.sh        # about 3 minutes on one machine: CH-BL with primary-only invalidation is stale, CoLA is coherent
bash scripts/make_paper.sh   # regenerate every number, table and figure from results/paper_v2 and build the paper
```

## Licence

The code and documentation are released under the MIT licence (`LICENSE`). The Twitter trace samples in `chash/data/twitter/` come from the Twitter cache traces (twitter/cache-trace), released under CC BY 4.0.
