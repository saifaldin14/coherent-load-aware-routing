# Related work matrix

This table supports the novelty claim of the paper (§9, CLAIMS C22): no published system or document
reports that load-aware routing makes a mutable look-aside cache return stale data, and the coherent
designs for hot keys rely on a programmable switch, static replica sets, or a merge step.

**Search method.** Searches on 8 Dec 2026 and 12 Dec 2026 over OpenAlex (title and abstract search;
2019 onwards on 12 Dec), arXiv and the web, plus the Envoy and HAProxy documentation and issue
trackers. DBLP, Google Scholar and Semantic Scholar refused automated queries and were not searched.
Queries combined bounded load, consistent hashing with bounded loads, power of two choices,
load-aware routing or hot key replication with stale, consistency, coherence, invalidation,
memcached or look-aside cache. Each candidate was classified from its paper or, where marked
"abstract", from its abstract only.

| Work | Key on several servers, chosen by load? | How writes reach the copies | Requires | Difference from CoLA |
|---|---|---|---|---|
| CH-BL (Mirrokni et al., SODA 2018); RJ-CH (Chen et al., AAAI 2021) | Yes: next server below (1+ε) times the average load | Not addressed | — | The paper shows this routing returns stale data on a mutable cache and measures how often |
| Envoy `hash_balance_factor`, HAProxy `hash-balance-factor`; Vimeo (HAProxyConf 2019) | Yes: a server's active or concurrent requests are bounded relative to the average | Not discussed in the documentation; Vimeo uses it for immutable video chunks | — | As above |
| PKG, D-Choices, W-Choices (Nasir et al., ICDE 2015, 2016) | Yes: least loaded of d candidates, per-source estimates | Partial results are merged downstream | A merge step | A look-aside cache has no merge step |
| D-HASH (Bang and Jeon, KSII TIIS 2026) | Yes: reads of promoted hot keys alternate between a primary and an alternate Redis node | Writes go to the primary; the paper states that the alternate may hold outdated data | — | Accepts the staleness the paper quantifies and removes |
| Pegasus (Li et al., OSDI 2020) | Yes: hot keys replicated, load-aware forwarding | Coherence directory with versions in the top-of-rack switch, through which all requests pass | Programmable switch | CoLA uses Pegasus's replica selection but keeps coherence in independent proxies with stock memcached |
| DistCache (Liu et al., FAST 2019) | Yes: power of two choices over two cache layers | Two-phase invalidate-then-update of both copies in the network | In-network caches | No look-aside fills, leases or plan changes |
| CacheFly (Meng et al., IEEE TC 2026; abstract) | Hot-key caches moved between top-of-rack switches | Writes serialized in the switch data plane | Programmable switches | Switch-based, like Pegasus |
| NetCache (SOSP 2017), SwitchKV (NSDI 2016) | Hot keys cached in or routed by the switch | The switch copy is invalidated or updated on a write | Programmable switch | One in-switch copy; no multi-server routing |
| Facebook memcache (NSDI 2013); mcrouter `AllSyncRoute` | Static replicated pools | Leases; deletes broadcast to every host of the pool | — | Static replica sets, not chosen by load |
| Netflix EVCache | Zone replicas | Writes to all zones | — | Static replicas for availability |
| Slicer (OSDI 2016) | Controller-issued, versioned shard assignments | Application level | — | Precedent for CoLA's epoch-ordered plans, for shards rather than cache replicas |
| CoT (Zakhary et al., arXiv 2020; abstract) | Hot keys cached at front-end clients | Not discussed in the abstract | — | Moves hot keys to the clients instead of spreading them over cache servers |
| Logically disaggregated cache (Hombal et al., EuroSys 2026; abstract) | Cache for a primary-backup replicated store | Eventually consistent store | — | Different setting: replicated storage, not look-aside routing |
| Existential consistency (Lu et al., SOSP 2015); Polaris (Meta, 2022) | Session load balancing between cache clusters | Measurement and monitoring of inconsistency | — | No analysis of load-aware key routing |
| IQ leases (Ghandeharizadeh et al., Middleware 2014) | Single cache | I and Q leases, strong consistency | — | Lease protocol for one cache, without load-aware routing |
| Mao et al. (HotNets 2025) | — | Argues that version checks can remove a remote cache's cost benefit | — | CoLA confines version checks to the hot set |
| TLA+ cache models (hardware coherence; cache-invalidation examples) | — | Model checking | — | No published verification of a look-aside protocol with reads from several servers |
