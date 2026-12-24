| macro | value | meaning |
|---|---|---|
| `\numstaleCHBL` | 6.6% | CH-BL primary-only, stale % of reads, core |
| `\numstaleDC` | 28% | D-Choices primary-only, stale %, core |
| `\numstalePKG` | 28% | PKG primary-only, stale %, core |
| `\numstaleCHBLone` | 7% | CH-BL primary-only, 1 proxy |
| `\numstaleDCone` | 28% | D-Choices primary-only, 1 proxy |
| `\numstaleLocalFour` | 1,903 | CH-BL local tracking, stale per million, 4 proxies |
| `\numstaleLocalEight` | 3,749 | CH-BL local tracking, stale per million, 8 proxies |
| `\numstaleCHBLsat` | 29% | CH-BL primary-only, alpha 1.2 |
| `\numstaleDCsat` | 49% | D-Choices primary-only, alpha 1.2 |
| `\numdbCola` | 3,894 | DB reads/s, core, cola |
| `\numpnnCola` | 28 | p99 ms, core, cola |
| `\numdbCH` | 6,036 | DB reads/s, core, memento |
| `\numpnnCH` | 22 | p99 ms, core, memento |
| `\numdbCHBL` | 5,971 | DB reads/s, core, chbl-e0.25 |
| `\numpnnCHBL` | 20 | p99 ms, core, chbl-e0.25 |
| `\numdbCHBLdep` | 5,162 | DB reads/s, core, chbl-e0.25+naive |
| `\numpnnCHBLdep` | 16 | p99 ms, core, chbl-e0.25+naive |
| `\numdbCHBLwhole` | 6,598 | DB reads/s, core, chbl-e0.25+coh |
| `\numpnnCHBLwhole` | 22 | p99 ms, core, chbl-e0.25+coh |
| `\numdbCHshed` | 5,912 | DB reads/s, core, memento+shed |
| `\numpnnCHshed` | 17 | p99 ms, core, memento+shed |
| `\numdbCHBLshed` | 5,943 | DB reads/s, core, chbl-e0.25+shed |
| `\numpnnCHBLshed` | 18 | p99 ms, core, chbl-e0.25+shed |
| `\numcolaVsCH` | 35% | CoLA DB reads below CH, core |
| `\numcolaVsCHBL` | 35% | CoLA DB reads below CH-BL local tracking, core |
| `\numdbBestCoh` | 3,945 | DB reads/s of the best coherent baseline, core (memento+upd+shed) |
| `\numcolaVsBestCoh` | 1% | CoLA DB reads below the best coherent baseline, core |
| `\numnameBestCoh` | CH with in-place updates and shedding | name of the best coherent-by-design baseline, core |
| `\numcolaVsBestCohCI` | 5 | 95% half-width (points) of the paired per-repeat difference, CoLA vs best coherent baseline, core |
| `\numcolaVsCHshed` | 34% | CoLA DB reads below CH with shedding (fixed baseline), core |
| `\numcolaVsCHshedCI` | 3 | 95% half-width of the paired difference to CH with shedding, core |
| `\numpnnMinCoh` | 15 | lowest p99 ms among coherent baselines, core (pkg) |
| `\numnameMinCoh` | PKG with tracking | coherent-by-design baseline with the lowest p99, core |
| `\numpnnGapCHshed` | 12 | p99 ms CoLA pays over CH with shedding, core |
| `\numpnnGapCHshedPct` | 71% | relative p99 increase of CoLA over CH with shedding, core |
| `\numpfiftyCola` | 4.4 | median latency ms, core, cola |
| `\numpfiftyCHshed` | 3.3 | median latency ms, core, memento+shed |
| `\numpfiftyCH` | 4.8 | median latency ms, core, memento |
| `\numpnnCoreGap` | 14 | p99 ms CoLA pays over the fastest coherent baseline, core |
| `\numdbAblDel` | 5,501 | DB reads/s, core, pegasus (no shedding) |
| `\numpnnAblDel` | 20 | p99 ms, core, pegasus (no shedding) |
| `\numdbAblUpd` | 4,192 | DB reads/s, core, pegasus+upd (no shedding) |
| `\numpnnAblUpd` | 34 | p99 ms, core, pegasus+upd (no shedding) |
| `\numablUpdVsCHshed` | 29% | hot set with in-place updates, no shedding: DB reads below CH with shedding, core |
| `\numablDelVsCHshed` | 7% | hot set with deletes, no shedding: DB reads below CH with shedding, core |
| `\numcolaVsAblUpd` | 7% | CoLA DB reads below the same hot set without shedding, core |
| `\numcolaVsAblUpdCI` | 5 | 95% half-width of the paired difference, CoLA vs no shedding, core |
| `\numrhoCola` | 0.87 | max server load / capacity, core, cola |
| `\numhitCola` | 0.78 | hit ratio, core, cola |
| `\numrhoCH` | 1.31 | max server load / capacity, core, memento |
| `\numhitCH` | 0.66 | hit ratio, core, memento |
| `\numrhoCHBLwhole` | 1.08 | max server load / capacity, core, chbl-e0.25+coh |
| `\numhitCHBLwhole` | 0.63 | hit ratio, core, chbl-e0.25+coh |
| `\numrhoCHBLdep` | 0.95 | max server load / capacity, core, chbl-e0.25+naive |
| `\numhitCHBLdep` | 0.71 | hit ratio, core, chbl-e0.25+naive |
| `\numrhoCHBL` | 0.99 | max server load / capacity, core, chbl-e0.25 |
| `\numhitCHBL` | 0.66 | hit ratio, core, chbl-e0.25 |
| `\numpmCHBLdep` | 66 | stale reads per million, core, chbl-e0.25+naive, thousands |
| `\numpmDCdep` | 280 | stale reads per million, core, dchoices+naive, thousands |
| `\numpmPKGdep` | 280 | stale reads per million, core, pkg+naive, thousands |
| `\numdbDCwhole` | 7,212 | DB reads/s, core, dchoices+coh |
| `\numdbPKG` | 7,111 | DB reads/s, core, pkg |
| `\numdbDC` | 7,113 | DB reads/s, core, dchoices |
| `\numwritesVsCohTwenty` | 7 | % CoLA below the best coherent baseline at 20% writes |
| `\numwritesVsCohTen` | 1 | % CoLA below the best coherent baseline at 10% writes |
| `\numwritesVsCohFive` | 8 | % CoLA below the best coherent baseline at 5% writes |
| `\numwritesVsCohOne` | 14 | % CoLA below the best coherent baseline at 1% writes |
| `\numwritesVsCHLo` | 26 | min % CoLA below CH across write ratios |
| `\numwritesVsCHHi` | 36 | max % CoLA below CH across write ratios |
| `\numwritesVsCHBLLo` | 17 | min % CoLA below CHBL across write ratios |
| `\numwritesVsCHBLHi` | 39 | max % CoLA below CHBL across write ratios |
| `\numwritesVsCohLo` | 1 | min % CoLA below Coh across write ratios |
| `\numwritesVsCohHi` | 14 | max % CoLA below Coh across write ratios |
| `\numwritesVsCHshedLo` | 21 | min % CoLA below CHshed across write ratios |
| `\numwritesVsCHshedHi` | 36 | max % CoLA below CHshed across write ratios |
| `\numwritesVsNoShedLo` | 0 | min % CoLA below NoShed across write ratios |
| `\numwritesVsNoShedHi` | 18 | max % CoLA below NoShed across write ratios |
| `\numwritesGapShedLo` | 3 | min p99 ms CoLA above CH with shedding across write ratios |
| `\numwritesGapShedHi` | 12 | max p99 ms CoLA above CH with shedding across write ratios |
| `\numtoSatCola` | 4.6% | timeouts, Sat, cola |
| `\numrhoSatCola` | 0.87 | max load, Sat, cola |
| `\numdbSatCola` | 6,985 | DB reads/s, Sat, cola |
| `\numtoSatCH` | 20.9% | timeouts, Sat, memento |
| `\numrhoSatCH` | 2.44 | max load, Sat, memento |
| `\numdbSatCH` | 8,776 | DB reads/s, Sat, memento |
| `\numtoSatCHBL` | 9.2% | timeouts, Sat, chbl-e0.25 |
| `\numrhoSatCHBL` | 1.21 | max load, Sat, chbl-e0.25 |
| `\numdbSatCHBL` | 9,128 | DB reads/s, Sat, chbl-e0.25 |
| `\numtoSatNoShed` | 31.1% | timeouts, Sat, pegasus+upd |
| `\numrhoSatNoShed` | 2.37 | max load, Sat, pegasus+upd |
| `\numdbSatNoShed` | 7,720 | DB reads/s, Sat, pegasus+upd |
| `\numtoSatCHshed` | 4.3% | timeouts, Sat, memento+shed |
| `\numrhoSatCHshed` | 0.90 | max load, Sat, memento+shed |
| `\numdbSatCHshed` | 8,919 | DB reads/s, Sat, memento+shed |
| `\numtoSatCHBLshed` | 0.3% | timeouts, Sat, chbl-e0.25+shed |
| `\numrhoSatCHBLshed` | 0.87 | max load, Sat, chbl-e0.25+shed |
| `\numdbSatCHBLshed` | 9,803 | DB reads/s, Sat, chbl-e0.25+shed |
| `\numtoLoadCola` | 0.2% | timeouts, Load, cola |
| `\numrhoLoadCola` | 0.87 | max load, Load, cola |
| `\numdbLoadCola` | 5,313 | DB reads/s, Load, cola |
| `\numtoLoadCH` | 9.2% | timeouts, Load, memento |
| `\numrhoLoadCH` | 1.56 | max load, Load, memento |
| `\numdbLoadCH` | 8,413 | DB reads/s, Load, memento |
| `\numtoLoadCHBL` | 7.3% | timeouts, Load, chbl-e0.25 |
| `\numrhoLoadCHBL` | 1.17 | max load, Load, chbl-e0.25 |
| `\numdbLoadCHBL` | 8,947 | DB reads/s, Load, chbl-e0.25 |
| `\numtoLoadNoShed` | 10.6% | timeouts, Load, pegasus+upd |
| `\numrhoLoadNoShed` | 1.51 | max load, Load, pegasus+upd |
| `\numdbLoadNoShed` | 7,327 | DB reads/s, Load, pegasus+upd |
| `\numtoLoadCHshed` | 0.1% | timeouts, Load, memento+shed |
| `\numrhoLoadCHshed` | 0.87 | max load, Load, memento+shed |
| `\numdbLoadCHshed` | 8,054 | DB reads/s, Load, memento+shed |
| `\numtoLoadCHBLshed` | 0.2% | timeouts, Load, chbl-e0.25+shed |
| `\numrhoLoadCHBLshed` | 0.88 | max load, Load, chbl-e0.25+shed |
| `\numdbLoadCHBLshed` | 8,249 | DB reads/s, Load, chbl-e0.25+shed |
| `\nummodelLo` | 0.54 | min measured/predicted stale share, Zipf |
| `\nummodelHi` | 0.94 | max measured/predicted stale share, Zipf |
| `\nummodelTrLo` | 2 | min measured stale share as % of sigma, traces |
| `\nummodelTrHi` | 5 | max measured stale share as % of sigma, traces |
| `\numtrRdCHBLdep` | 1,323 | trace:c34: CH-BL primary-only, stale/1e6 |
| `\numtrRdCHBL` | 15 | trace:c34: CH-BL local tracking, stale/1e6 |
| `\numtrRdDCdep` | 12,791 | trace:c34: D-Choices primary-only, stale/1e6 |
| `\numtrRdColaVsCH` | 0.6% | trace:c34: absolute difference between CoLA's and CH's DB reads |
| `\numtrRdRhoCola` | 0.85 | trace:c34: CoLA max load |
| `\numtrRdRhoCH` | 1.09 | trace:c34: CH max load |
| `\numtrRdPnnCola` | 19.9 | trace:c34: CoLA p99 ms |
| `\numtrRdPnnCH` | 20.9 | trace:c34: CH p99 ms |
| `\numtrWrCHBLdep` | 233 | trace:c7: CH-BL primary-only, stale/1e6 |
| `\numtrWrCHBL` | 57 | trace:c7: CH-BL local tracking, stale/1e6 |
| `\numtrWrDCdep` | 15,807 | trace:c7: D-Choices primary-only, stale/1e6 |
| `\numtrWrColaVsCH` | 0.3% | trace:c7: absolute difference between CoLA's and CH's DB reads |
| `\numtrWrRhoCola` | 0.46 | trace:c7: CoLA max load |
| `\numtrWrRhoCH` | 0.48 | trace:c7: CH max load |
| `\numtrWrPnnCola` | 20.1 | trace:c7: CoLA p99 ms |
| `\numtrWrPnnCH` | 10.7 | trace:c7: CH p99 ms |
| `\numtrUpdVsCH` | 0.1% | largest absolute difference between CH + updates' and CH's DB reads over the two traces |
| `\numloadVsLo` | 2 | min % CoLA DB requests below the best coherent baseline, 16k-24k |
| `\numloadVsHi` | 11 | max % CoLA DB requests below the best coherent baseline, 16k-24k |
| `\numopsCola` | 3.2 | CoLA cache operations per write, upper bound (deletes + 2 x updates), core |
| `\numzipfAdvLo` | -3 | min % CoLA DB reads below the best coherent baseline, all Zipf configurations |
| `\numzipfAdvHi` | 38 | max % CoLA DB reads below the best coherent baseline, all Zipf configurations |
| `\numpnnGapMax` | 14 | max p99 ms CoLA above the fastest coherent baseline, all Zipf configurations |
| `\nummcRuns` | 24 | runs against real memcached |
| `\nummcReps` | 3 | repetitions per configuration, real memcached |
| `\nummcDepLo` | 12,279 | min stale/1e6, chbl-e0.25+naive, real memcached |
| `\nummcDepHi` | 62,313 | max stale/1e6, chbl-e0.25+naive, real memcached |
| `\nummcLocalLo` | 222 | min stale/1e6, chbl-e0.25, real memcached |
| `\nummcLocalHi` | 1,562 | max stale/1e6, chbl-e0.25, real memcached |
| `\nummcPerScheme` | 6 | runs per scheme, real memcached |
| `\nummcCohStale` | 0 | stale reads of CoLA and CH, all real-memcached runs |
| `\nummcCohChecked` | 703 | checked reads of CoLA and CH, real memcached, thousands |
| `\nummcUnchecked` | 0 | unchecked or malformed reads, real memcached |
| `\nummcWriteErrors` | 3 | failed writes, real memcached |
| `\nummcRates` | 3k/10k | offered loads, real memcached |
| `\numrunsAll` | 1,000 | runs in the coherence campaign |
| `\numcheckedAll` | 546 | checked reads, all runs, millions |
| `\numuncheckedAll` | 0 | reads not checked or malformed, all runs |
| `\numwriteErrorsAll` | 15 | writes reported failed, all runs |
| `\numlowRuns` | 0 | runs that served under 95% of the offered load |
| `\numcheckedCoh` | 360 | checked reads of CoLA, its ablations and coherent-by-design baselines, millions |
| `\numstaleCoh` | 0 | stale reads of CoLA, its ablations and coherent-by-design baselines |
| `\numcheckedCola` | 43.3 | checked reads of CoLA, all runs, millions |
| `\numstaleCola` | 0 | stale reads of CoLA, all runs |
| `\numcheckedColaCore` | 5.4 | checked reads of CoLA in the core configuration, millions |
| `\numboundColaCore` | 0.6 | rule-of-three 95% upper bound on CoLA's stale reads per million, core |
| `\numstaleDCtrackAll` | 0 | stale reads of D-Choices with tracking, all runs |
| `\numopsReqCola` | 1.29 | cache operations per request, core, cola |
| `\numcpuProxyCola` | 3.7 | proxy CPU cores (4 proxies), core, cola |
| `\numnetProxyCola` | 13.0 | proxy network MB/s, core, cola |
| `\numopsReqCH` | 1.18 | cache operations per request, core, memento |
| `\numcpuProxyCH` | 3.6 | proxy CPU cores (4 proxies), core, memento |
| `\numnetProxyCH` | 8.7 | proxy network MB/s, core, memento |
| `\numopsReqCHshed` | 1.11 | cache operations per request, core, memento+shed |
| `\numcpuProxyCHshed` | 3.6 | proxy CPU cores (4 proxies), core, memento+shed |
| `\numnetProxyCHshed` | 12.4 | proxy network MB/s, core, memento+shed |
| `\numopsReqCHBLwhole` | 1.41 | cache operations per request, core, chbl-e0.25+coh |
| `\numcpuProxyCHBLwhole` | 3.6 | proxy CPU cores (4 proxies), core, chbl-e0.25+coh |
| `\numnetProxyCHBLwhole` | 8.9 | proxy network MB/s, core, chbl-e0.25+coh |
| `\numcpuCtl` | 0.12 | controller CPU cores, core, CoLA |
| `\numrssProxyCola` | 478 | proxy resident memory MB (sum of 4), core, cola |
| `\numrssProxyCH` | 384 | proxy resident memory MB (sum of 4), core, memento |
| `\numrssProxyUpd` | 358 | proxy resident memory MB (sum of 4), core, memento+upd |
| `\numnetProxyUpd` | 9.5 | proxy network MB/s, core, memento+upd |
| `\numpnnColaVsUpdPct` | -3% | relative p99 change of CoLA over CH with in-place updates, core |
| `\numnetCtlNoShed` | 0.5 | controller network MB/s, core, hot set without shedding |
| `\numnetCtl` | 3.9 | controller network MB/s, core, CoLA |
| `\numopsReqColaPct` | 10% | extra cache operations per request, CoLA over CH, core |
| `\numcpuProxyColaPct` | 0% | extra proxy CPU, CoLA over CH, core |
| `\numcalLo` | 6.2 | real memcached: lowest server time of a single operation, us |
| `\numcalHi` | 6.4 | real memcached: highest server time of a single operation, us |
| `\numcalDelAbsent` | 6.4 | real memcached: delete of an absent key, us |
| `\numcalCAS` | 11.5 | real memcached: version-guarded update (get + CAS store), us |
| `\numcolaVsUpd` | 19% | CoLA DB reads below CH with in-place updates, core (paired mean) |
| `\numcolaVsUpdCI` | 4 | 95% half-width, CoLA vs CH with in-place updates, core |
| `\numupdVsCHshed` | 18% | CH with in-place updates: DB reads below CH with shedding, core |
| `\numupdVsCHshedCI` | 3 | 95% half-width, CH with in-place updates vs CH with shedding, core |
| `\numdbUpd` | 4,825 | DB reads/s, core, memento+upd |
| `\numpnnUpd` | 29 | p99 ms, core, memento+upd |
| `\numtoUpd` | 5.1% | cache timeouts per read, core, memento+upd |
| `\numtoCola` | 1.5% | cache timeouts per read, core, cola |
| `\numcolaVsUpdLo` | 18 | min over alpha 0.99 configurations: colaVsUpd |
| `\numcolaVsUpdHi` | 27 | max over alpha 0.99 configurations: colaVsUpd |
| `\numtoUpdLo` | 2.9 | min over alpha 0.99 configurations: toUpd |
| `\numtoUpdHi` | 10.4 | max over alpha 0.99 configurations: toUpd |
| `\numtoColaLo` | 0.2 | min over alpha 0.99 configurations: toCola |
| `\numtoColaHi` | 1.5 | max over alpha 0.99 configurations: toCola |
| `\numreplVsUpdOne` | 17 | % DB reads of CoLA without shedding below CH with in-place updates, One % writes |
| `\numreplVsUpdFive` | 23 | % DB reads of CoLA without shedding below CH with in-place updates, Five % writes |
| `\numreplVsUpdTen` | 13 | % DB reads of CoLA without shedding below CH with in-place updates, Ten % writes |
| `\numreplVsUpdTwenty` | 0 | % DB reads of CoLA without shedding below CH with in-place updates, Twenty % writes |
| `\numtoSatUpd` | 22.5% | timeouts, Sat, memento+upd |
| `\numdbSatUpd` | 7,217 | DB reads/s, Sat, memento+upd |
| `\numpnnSatUpd` | 37 | p99 ms, Sat, memento+upd |
| `\numpnnSatCola` | 28 | p99 ms, Sat, cola |
| `\numcolaVsUpdSat` | 3 | % CoLA DB reads below CH with in-place updates, Sat |
| `\numcolaVsUpdSatCI` | 5 | 95% half-width, Sat |
| `\numtoLoadUpd` | 10.4% | timeouts, Load, memento+upd |
| `\numdbLoadUpd` | 7,314 | DB reads/s, Load, memento+upd |
| `\numpnnLoadUpd` | 36 | p99 ms, Load, memento+upd |
| `\numpnnLoadCola` | 21 | p99 ms, Load, cola |
| `\numcolaVsUpdLoad` | 27 | % CoLA DB reads below CH with in-place updates, Load |
| `\numcolaVsUpdLoadCI` | 4 | 95% half-width, Load |
| `\numcolaVsUSLo` | 1 | min % CoLA below CH with updates and shedding, alpha 0.99 configurations |
| `\numcolaVsUSHi` | 14 | max % CoLA below CH with updates and shedding, alpha 0.99 configurations |
| `\numcolaVsUS` | 1 | % CoLA below CH with updates and shedding, core (paired mean) |
| `\numcolaVsUSCI` | 5 | 95% half-width, CoLA vs CH with updates and shedding, core |
| `\numcolaVsUSSat` | -3 | % CoLA below CH with updates and shedding, alpha 1.2 |
| `\numcolaVsUSSatCI` | 7 | 95% half-width, alpha 1.2 |
| `\numusVsUpd` | 18 | % CH with updates and shedding below CH with updates, core |
| `\numusVsUpdCI` | 3 | 95% half-width |
| `\numdbUS` | 3,945 | DB reads/s, core, memento+upd+shed |
| `\numpnnUS` | 19 | p99 ms, core, memento+upd+shed |
| `\numtoUS` | 0.1% | timeouts, core, memento+upd+shed |
| `\numtoSatUS` | 4.3% | timeouts, alpha 1.2, memento+upd+shed |
| `\numpnnSatUS` | 23 | p99 ms, alpha 1.2, memento+upd+shed |
| `\numpnnGapUSLo` | 0 | min p99 ms CoLA above CH with updates and shedding |
| `\numpnnGapUSHi` | 10 | max p99 ms CoLA above CH with updates and shedding |
| `\numloadVsUSLo` | 2 | min % CoLA DB requests below CH with updates and shedding, load sweep |
| `\numloadVsUSHi` | 11 | max % CoLA DB requests below CH with updates and shedding, load sweep |
| `\numrepsUpd` | 10 | runs of CH with in-place updates, core |
| `\numcolaVsUSMaxCI` | 4 | 95% half-width of the largest CoLA gain over CH + updates + shedding |
| `\numcolaVsUSMaxWhere` | 1% writes | configuration of the largest CoLA gain over CH + updates + shedding |
| `\numusShareOfCola` | 98% | share of CoLA's DB-read reduction from CH achieved by CH + updates + shedding, core |
| `\numpnnColaVsUSPct` | 51% | relative p99 increase of CoLA over CH + updates + shedding, core |
| `\numcpuProxyUS` | 3.8 | proxy CPU cores, core, memento+upd+shed |
| `\numrssProxyUS` | 436 | proxy memory MB, core, memento+upd+shed |
| `\numnetProxyUS` | 12.9 | proxy network MB/s, core, memento+upd+shed |
| `\numopsReqUS` | 1.11 | cache ops per request, core, memento+upd+shed |
| `\nummccRuns` | 275 | runs on real memcached (cluster) |
| `\nummccLow` | 0 | real-memcached runs below 95% of offered load |
| `\nummccWriteErrors` | 0 | failed writes, real memcached (cluster) |
| `\nummccCheckedCoh` | 123 | checked reads of coherent schemes on real memcached, millions |
| `\nummccStaleCoh` | 0 | stale reads of coherent schemes on real memcached |
| `\nummccRhoMax` | 0.37 | largest server load / capacity on real memcached |
| `\nummccStaleCHBL` | 7.1% | CH-BL primary-only stale share, real memcached, alpha 0.99 |
| `\nummccStaleTrack` | 1,884 | CH-BL per-proxy tracking stale per million, real memcached, alpha 0.99 (mean over write ratios) |
| `\nummccStaleCHBLsat` | 30% | CH-BL primary-only stale share, real memcached, alpha 1.2 |
| `\nummccColaVsUpdTwenty` | -0.1 | real memcached: % CoLA DB reads below CH with in-place updates (Twenty) |
| `\nummccColaVsUpdTwentyCI` | 0.3 | real memcached: 95% half-width (Twenty) |
| `\nummccUpdVsCHTwenty` | 52 | real memcached: % CH with in-place updates below CH (Twenty) |
| `\nummccColaVsUpdTen` | 0.0 | real memcached: % CoLA DB reads below CH with in-place updates (Ten) |
| `\nummccColaVsUpdTenCI` | 0.3 | real memcached: 95% half-width (Ten) |
| `\nummccUpdVsCHTen` | 44 | real memcached: % CH with in-place updates below CH (Ten) |
| `\nummccColaVsUpdFive` | 0.0 | real memcached: % CoLA DB reads below CH with in-place updates (Five) |
| `\nummccColaVsUpdFiveCI` | 0.3 | real memcached: 95% half-width (Five) |
| `\nummccUpdVsCHFive` | 32 | real memcached: % CH with in-place updates below CH (Five) |
| `\nummccColaVsUpdOne` | 0.1 | real memcached: % CoLA DB reads below CH with in-place updates (One) |
| `\nummccColaVsUpdOneCI` | 0.3 | real memcached: 95% half-width (One) |
| `\nummccUpdVsCHOne` | 10 | real memcached: % CH with in-place updates below CH (One) |
| `\nummccColaVsUpdSat` | -4.3 | real memcached: % CoLA DB reads below CH with in-place updates (Sat) |
| `\nummccColaVsUpdSatCI` | 1.8 | real memcached: 95% half-width (Sat) |
| `\nummccColaMoreSat` | 4.3 | real memcached alpha 1.2: % more DB reads of CoLA than CH with updates |
| `\nummccUpdVsCHSat` | 91 | real memcached: % CH with in-place updates below CH (Sat) |
| `\nummccColaVsUpdLo` | -0.1 | real memcached alpha 0.99: min % CoLA below CH with updates |
| `\nummccUpdVsWaitTwenty` | 39 | real memcached: % CH with updates below CH with lease waiting (Twenty) |
| `\nummccUpdVsWaitTwentyCI` | 0.4 | 95% half-width (Twenty) |
| `\nummccWaitVsCHTwenty` | 22 | real memcached: % CH with waiting below CH (Twenty) |
| `\nummccUpdVsWaitTen` | 26 | real memcached: % CH with updates below CH with lease waiting (Ten) |
| `\nummccUpdVsWaitTenCI` | 0.4 | 95% half-width (Ten) |
| `\nummccWaitVsCHTen` | 23 | real memcached: % CH with waiting below CH (Ten) |
| `\nummccUpdVsWaitFive` | 16 | real memcached: % CH with updates below CH with lease waiting (Five) |
| `\nummccUpdVsWaitFiveCI` | 0.6 | 95% half-width (Five) |
| `\nummccWaitVsCHFive` | 19 | real memcached: % CH with waiting below CH (Five) |
| `\nummccUpdVsWaitOne` | 3.6 | real memcached: % CH with updates below CH with lease waiting (One) |
| `\nummccUpdVsWaitOneCI` | 0.4 | 95% half-width (One) |
| `\nummccWaitVsCHOne` | 7 | real memcached: % CH with waiting below CH (One) |
| `\nummccUpdVsWaitSat` | 81 | real memcached: % CH with updates below CH with lease waiting (Sat) |
| `\nummccUpdVsWaitSatCI` | 0.3 | 95% half-width (Sat) |
| `\nummccWaitVsCHSat` | 52 | real memcached: % CH with waiting below CH (Sat) |
| `\nummccPnnWaitTen` | 9.8 | real memcached: p99 ms CH with waiting (Ten) |
| `\nummccPnnUpdTen` | 6.6 | real memcached: p99 ms CH with updates (Ten) |
| `\nummccPnnWaitSat` | 29.5 | real memcached: p99 ms CH with waiting (Sat) |
| `\nummccPnnUpdSat` | 6.8 | real memcached: p99 ms CH with updates (Sat) |
| `\numemuWaitMoreLo` | 4 | emulated: min % more DB reads of CH with waiting than CH |
| `\numemuWaitMoreHi` | 10 | emulated: max % more DB reads of CH with waiting than CH |
| `\numemuWaitPnnLo` | 2.1 | emulated: min p99 ratio CH with waiting / CH |
| `\numemuWaitPnnHi` | 3.2 | emulated: max p99 ratio CH with waiting / CH |
| `\nummccColaVsUpdHi` | 0.1 | real memcached alpha 0.99: max % CoLA below CH with updates |
| `\nummccPnnColaLo` | 8.2 | real memcached: min p99 ms, Cola |
| `\nummccPnnColaHi` | 10.6 | real memcached: max p99 ms, Cola |
| `\nummccPnnUpdLo` | 6.5 | real memcached: min p99 ms, Upd |
| `\nummccPnnUpdHi` | 6.8 | real memcached: max p99 ms, Upd |
| `\nummccPnnCHLo` | 6.3 | real memcached: min p99 ms, CH |
| `\nummccPnnCHHi` | 6.6 | real memcached: max p99 ms, CH |
| `\nummccGiveupCH` | 1,054 | real memcached: lease give-ups/s, CH, 10% writes |
| `\nummccGiveupUpd` | 1.4 | real memcached: lease give-ups/s, CH with updates, 10% writes |
| `\nummccPnnShed` | 10.6 | real memcached: p99 ms, CH with shedding, 10% writes |
| `\nummccPnnUSLo` | 8.2 | real memcached: min p99 ms, CH with updates and shedding |
| `\nummccPnnUSHi` | 9.9 | real memcached: max p99 ms, CH with updates and shedding |
| `\nummccPnnCHten` | 6.4 | real memcached: p99 ms, CH, 10% writes |
| `\numcalcLo` | 12 | cluster memcached: lowest single-operation server time, us |
| `\numcalcHi` | 13 | cluster memcached: highest single-operation server time, us |
| `\numcalcCAS` | 26 | cluster memcached: version-guarded update, us |
| `\numdbverStale` | 0 | stale reads with store-assigned versions |
| `\numdbverCola` | 3,853 | CoLA DB reads/s with store-assigned versions, core |
| `\numdbverRuns` | 15 | runs with store-assigned versions |
| `\numrepsMin` | 5 | min repetitions per configuration |
| `\numrepsMax` | 10 | max repetitions per configuration |
