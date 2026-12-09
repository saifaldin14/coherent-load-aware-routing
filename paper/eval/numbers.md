| macro | value | meaning |
|---|---|---|
| `\numstaleCHBL` | 8.7% | CH-BL as deployed, stale % of reads, core |
| `\numstaleDC` | 30% | D-Choices as deployed, stale %, core |
| `\numstalePKG` | 30% | PKG as deployed, stale %, core |
| `\numstaleCHBLone` | 10% | CH-BL as deployed, 1 proxy |
| `\numstaleDCone` | 33% | D-Choices as deployed, 1 proxy |
| `\numstaleLocalFour` | 2,259 | CH-BL local tracking, stale per million, 4 proxies |
| `\numstaleLocalEight` | 4,171 | CH-BL local tracking, stale per million, 8 proxies |
| `\numstaleCHBLsat` | 36% | CH-BL as deployed, alpha 1.2 |
| `\numstaleDCsat` | 56% | D-Choices as deployed, alpha 1.2 |
| `\numdbCola` | 4,281 | DB reads/s, core, cola |
| `\numpnnCola` | 23 | p99 ms, core, cola |
| `\numdbCH` | 6,014 | DB reads/s, core, memento |
| `\numpnnCH` | 22 | p99 ms, core, memento |
| `\numdbCHBL` | 6,105 | DB reads/s, core, chbl-e0.25 |
| `\numpnnCHBL` | 21 | p99 ms, core, chbl-e0.25 |
| `\numdbCHBLdep` | 5,105 | DB reads/s, core, chbl-e0.25+naive |
| `\numpnnCHBLdep` | 17 | p99 ms, core, chbl-e0.25+naive |
| `\numdbCHBLwhole` | 6,772 | DB reads/s, core, chbl-e0.25+coh |
| `\numpnnCHBLwhole` | 22 | p99 ms, core, chbl-e0.25+coh |
| `\numdbCHshed` | 6,005 | DB reads/s, core, memento+shed |
| `\numpnnCHshed` | 19 | p99 ms, core, memento+shed |
| `\numdbCHBLshed` | 6,066 | DB reads/s, core, chbl-e0.25+shed |
| `\numpnnCHBLshed` | 18 | p99 ms, core, chbl-e0.25+shed |
| `\numcolaVsCH` | 29% | CoLA DB reads below CH, core |
| `\numcolaVsCHBL` | 30% | CoLA DB reads below CH-BL local tracking, core |
| `\numdbBestCoh` | 6,005 | DB reads/s of the best coherent baseline, core (memento+shed) |
| `\numcolaVsBestCoh` | 29% | CoLA DB reads below the best coherent baseline, core |
| `\numpnnMinCoh` | 14 | lowest p99 ms among coherent baselines, core (dchoices+coh2) |
| `\numpnnCoreGap` | 9 | p99 ms CoLA pays over the fastest coherent baseline, core |
| `\numdbAblDel` | 5,499 | DB reads/s, core, pegasus (no shedding) |
| `\numpnnAblDel` | 18 | p99 ms, core, pegasus (no shedding) |
| `\numdbAblUpd` | 4,531 | DB reads/s, core, pegasus+upd (no shedding) |
| `\numpnnAblUpd` | 28 | p99 ms, core, pegasus+upd (no shedding) |
| `\numrhoCola` | 0.86 | max server load / capacity, core, cola |
| `\numhitCola` | 0.76 | hit ratio, core, cola |
| `\numrhoCH` | 1.43 | max server load / capacity, core, memento |
| `\numhitCH` | 0.66 | hit ratio, core, memento |
| `\numrhoCHBLwhole` | 1.10 | max server load / capacity, core, chbl-e0.25+coh |
| `\numhitCHBLwhole` | 0.62 | hit ratio, core, chbl-e0.25+coh |
| `\numwritesVsCHLo` | 23 | min % CoLA below CH across write ratios |
| `\numwritesVsCHHi` | 33 | max % CoLA below CH across write ratios |
| `\numwritesVsCHBLLo` | 16 | min % CoLA below CHBL across write ratios |
| `\numwritesVsCHBLHi` | 31 | max % CoLA below CHBL across write ratios |
| `\numwritesVsCohLo` | 23 | min % CoLA below Coh across write ratios |
| `\numwritesVsCohHi` | 31 | max % CoLA below Coh across write ratios |
| `\numtoSatCola` | 4.5% | timeouts, Sat, cola |
| `\numrhoSatCola` | 0.89 | max load, Sat, cola |
| `\numdbSatCola` | 8,163 | DB reads/s, Sat, cola |
| `\numtoSatCH` | 22.9% | timeouts, Sat, memento |
| `\numrhoSatCH` | 2.77 | max load, Sat, memento |
| `\numdbSatCH` | 8,687 | DB reads/s, Sat, memento |
| `\numtoSatCHBL` | 9.6% | timeouts, Sat, chbl-e0.25 |
| `\numrhoSatCHBL` | 1.19 | max load, Sat, chbl-e0.25 |
| `\numdbSatCHBL` | 9,258 | DB reads/s, Sat, chbl-e0.25 |
| `\numtoSatNoShed` | 32.1% | timeouts, Sat, pegasus+upd |
| `\numrhoSatNoShed` | 2.37 | max load, Sat, pegasus+upd |
| `\numdbSatNoShed` | 8,181 | DB reads/s, Sat, pegasus+upd |
| `\numtoSatCHshed` | 4.2% | timeouts, Sat, memento+shed |
| `\numrhoSatCHshed` | 0.90 | max load, Sat, memento+shed |
| `\numdbSatCHshed` | 8,771 | DB reads/s, Sat, memento+shed |
| `\numtoSatCHBLshed` | 0.1% | timeouts, Sat, chbl-e0.25+shed |
| `\numrhoSatCHBLshed` | 0.87 | max load, Sat, chbl-e0.25+shed |
| `\numdbSatCHBLshed` | 9,922 | DB reads/s, Sat, chbl-e0.25+shed |
| `\numtoLoadCola` | 0.1% | timeouts, Load, cola |
| `\numrhoLoadCola` | 0.87 | max load, Load, cola |
| `\numdbLoadCola` | 5,725 | DB reads/s, Load, cola |
| `\numtoLoadCH` | 9.6% | timeouts, Load, memento |
| `\numrhoLoadCH` | 1.70 | max load, Load, memento |
| `\numdbLoadCH` | 8,273 | DB reads/s, Load, memento |
| `\numtoLoadCHBL` | 7.9% | timeouts, Load, chbl-e0.25 |
| `\numrhoLoadCHBL` | 1.20 | max load, Load, chbl-e0.25 |
| `\numdbLoadCHBL` | 9,094 | DB reads/s, Load, chbl-e0.25 |
| `\numtoLoadNoShed` | 11.2% | timeouts, Load, pegasus+upd |
| `\numrhoLoadNoShed` | 1.47 | max load, Load, pegasus+upd |
| `\numdbLoadNoShed` | 7,721 | DB reads/s, Load, pegasus+upd |
| `\numtoLoadCHshed` | 0.0% | timeouts, Load, memento+shed |
| `\numrhoLoadCHshed` | 0.87 | max load, Load, memento+shed |
| `\numdbLoadCHshed` | 8,020 | DB reads/s, Load, memento+shed |
| `\numtoLoadCHBLshed` | 0.2% | timeouts, Load, chbl-e0.25+shed |
| `\numrhoLoadCHBLshed` | 0.88 | max load, Load, chbl-e0.25+shed |
| `\numdbLoadCHBLshed` | 8,436 | DB reads/s, Load, chbl-e0.25+shed |
| `\nummodelLo` | 0.58 | min measured/predicted stale share, Zipf |
| `\nummodelHi` | 1.00 | max measured/predicted stale share, Zipf |
| `\numtrRdCHBLdep` | 1,199 | trace:c34: CH-BL as deployed, stale/1e6 |
| `\numtrRdCHBL` | 27 | trace:c34: CH-BL local tracking, stale/1e6 |
| `\numtrRdDCdep` | 10,358 | trace:c34: D-Choices as deployed, stale/1e6 |
| `\numtrRdColaVsCH` | 0.1% | trace:c34: absolute difference between CoLA's and CH's DB reads |
| `\numtrRdRhoCola` | 0.85 | trace:c34: CoLA max load |
| `\numtrRdRhoCH` | 1.11 | trace:c34: CH max load |
| `\numtrWrCHBLdep` | 211 | trace:c7: CH-BL as deployed, stale/1e6 |
| `\numtrWrCHBL` | 59 | trace:c7: CH-BL local tracking, stale/1e6 |
| `\numtrWrDCdep` | 16,337 | trace:c7: D-Choices as deployed, stale/1e6 |
| `\numtrWrColaVsCH` | 0.0% | trace:c7: absolute difference between CoLA's and CH's DB reads |
| `\numtrWrRhoCola` | 0.45 | trace:c7: CoLA max load |
| `\numtrWrRhoCH` | 0.47 | trace:c7: CH max load |
| `\numloadVsLo` | 21 | min % CoLA DB requests below the best coherent baseline, 16k-24k |
| `\numloadVsHi` | 25 | max % CoLA DB requests below the best coherent baseline, 16k-24k |
| `\numopsCola` | 2.9 | CoLA cache operations per write, upper bound (deletes + 2 x updates), core |
| `\numzipfAdvLo` | 6 | min % CoLA DB reads below the best coherent baseline, all Zipf configurations |
| `\numzipfAdvHi` | 40 | max % CoLA DB reads below the best coherent baseline, all Zipf configurations |
| `\numpnnGapMax` | 11 | max p99 ms CoLA above the fastest coherent baseline, all Zipf configurations |
| `\nummcRuns` | 24 | runs against real memcached |
| `\nummcReps` | 3 | repetitions per configuration, real memcached |
| `\nummcDepLo` | 11,636 | min stale/1e6, chbl-e0.25+naive, real memcached |
| `\nummcDepHi` | 73,891 | max stale/1e6, chbl-e0.25+naive, real memcached |
| `\nummcLocalLo` | 242 | min stale/1e6, chbl-e0.25, real memcached |
| `\nummcLocalHi` | 1,393 | max stale/1e6, chbl-e0.25, real memcached |
| `\nummcPerScheme` | 6 | runs per scheme, real memcached |
| `\nummcCohStale` | 0 | stale reads of CoLA and CH, all real-memcached runs |
| `\nummcRates` | 3k/10k | offered loads, real memcached |
| `\numrepsMin` | 1 | min repetitions per configuration |
| `\numrepsMax` | 2 | max repetitions per configuration |
