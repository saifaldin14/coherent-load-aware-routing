# Delete, Update or Install? What a Write Should Do to a Look-Aside Cache

Artifact for the paper of the same name (Saif Al-Din Ali, University of Waterloo).

When an application writes to its database, it can delete the cached copy, update it, or install the new value even if there is no copy. The paper compares the three on 54 production cache clusters at Twitter and 40 applications at Meta, shows that a small simulation picks the best one, before deployment or online, gives a protocol that makes installing safe on unmodified memcached, and runs on real memcached. The supplement measures how stale load-aware routers are in front of data that changes, and covers CoLA, a coherent hot-key replication protocol, and a comparison of ten key-to-server mappings.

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
bash scripts/quick_check.sh /tmp/tracetool   # under a minute: the paper's main finding on trace samples
bash scripts/smoke.sh        # supplement, about 3 minutes on one machine: CH-BL with primary-only invalidation is stale, CoLA is coherent
bash scripts/make_paper.sh   # regenerate every number, table and figure from the archived results and build the paper
```

## Licence

The code and documentation are released under the MIT licence (`LICENSE`). The Twitter trace samples in `chash/data/twitter/` come from the Twitter cache traces (twitter/cache-trace), released under CC BY 4.0.
