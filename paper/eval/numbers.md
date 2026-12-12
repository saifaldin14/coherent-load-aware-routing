| macro | value | meaning |
|---|---|---|
| `\numstaleCHBL` | 7.3% | CH-BL primary-only, stale % of reads, core |
| `\numstaleDC` | 28% | D-Choices primary-only, stale %, core |
| `\numstalePKG` | 28% | PKG primary-only, stale %, core |
| `\numstaleCHBLone` | ?? | CH-BL primary-only, 1 proxy |
| `\numstaleDCone` | ?? | D-Choices primary-only, 1 proxy |
| `\numstaleLocalFour` | 2,076 | CH-BL local tracking, stale per million, 4 proxies |
| `\numstaleLocalEight` | ?? | CH-BL local tracking, stale per million, 8 proxies |
| `\numstaleCHBLsat` | 37% | CH-BL primary-only, alpha 1.2 |
| `\numstaleDCsat` | 53% | D-Choices primary-only, alpha 1.2 |
| `\numdbCola` | 3,775 | DB reads/s, core, cola |
| `\numpnnCola` | 27 | p99 ms, core, cola |
| `\numdbCH` | 6,026 | DB reads/s, core, memento |
| `\numpnnCH` | 22 | p99 ms, core, memento |
| `\numdbCHBL` | 5,993 | DB reads/s, core, chbl-e0.25 |
| `\numpnnCHBL` | 20 | p99 ms, core, chbl-e0.25 |
| `\numdbCHBLdep` | 5,142 | DB reads/s, core, chbl-e0.25+naive |
| `\numpnnCHBLdep` | 17 | p99 ms, core, chbl-e0.25+naive |
| `\numdbCHBLwhole` | 6,619 | DB reads/s, core, chbl-e0.25+coh |
| `\numpnnCHBLwhole` | 22 | p99 ms, core, chbl-e0.25+coh |
| `\numdbCHshed` | 5,944 | DB reads/s, core, memento+shed |
| `\numpnnCHshed` | 17 | p99 ms, core, memento+shed |
| `\numdbCHBLshed` | 5,976 | DB reads/s, core, chbl-e0.25+shed |
| `\numpnnCHBLshed` | 18 | p99 ms, core, chbl-e0.25+shed |
| `\numcolaVsCH` | 37% | CoLA DB reads below CH, core |
| `\numcolaVsCHBL` | 37% | CoLA DB reads below CH-BL local tracking, core |
| `\numdbBestCoh` | 5,944 | DB reads/s of the best coherent baseline, core (memento+shed) |
| `\numcolaVsBestCoh` | 36% | CoLA DB reads below the best coherent baseline, core |
| `\numnameBestCoh` | CH with shedding | name of the best coherent-by-design baseline, core |
| `\numcolaVsBestCohCI` | 8 | 95% half-width (points) of the paired per-repeat difference, CoLA vs best coherent baseline, core |
| `\numcolaVsCHshed` | 36% | CoLA DB reads below CH with shedding (fixed baseline), core |
| `\numcolaVsCHshedCI` | 8 | 95% half-width of the paired difference to CH with shedding, core |
| `\numpnnMinCoh` | 14 | lowest p99 ms among coherent baselines, core (pkg) |
| `\numnameMinCoh` | PKG with tracking | coherent-by-design baseline with the lowest p99, core |
| `\numpnnGapCHshed` | 10 | p99 ms CoLA pays over CH with shedding, core |
| `\numpnnGapCHshedPct` | 60% | relative p99 increase of CoLA over CH with shedding, core |
| `\numpfiftyCola` | 4.3 | median latency ms, core, cola |
| `\numpfiftyCHshed` | 3.2 | median latency ms, core, memento+shed |
| `\numpfiftyCH` | 4.5 | median latency ms, core, memento |
| `\numpnnCoreGap` | 13 | p99 ms CoLA pays over the fastest coherent baseline, core |
| `\numdbAblDel` | 5,493 | DB reads/s, core, pegasus (no shedding) |
| `\numpnnAblDel` | 18 | p99 ms, core, pegasus (no shedding) |
| `\numdbAblUpd` | 4,096 | DB reads/s, core, pegasus+upd (no shedding) |
| `\numpnnAblUpd` | 33 | p99 ms, core, pegasus+upd (no shedding) |
| `\numablUpdVsCHshed` | 31% | hot set with in-place updates, no shedding: DB reads below CH with shedding, core |
| `\numablDelVsCHshed` | 8% | hot set with deletes, no shedding: DB reads below CH with shedding, core |
| `\numcolaVsAblUpd` | 8% | CoLA DB reads below the same hot set without shedding, core |
| `\numcolaVsAblUpdCI` | 11 | 95% half-width of the paired difference, CoLA vs no shedding, core |
| `\numrhoCola` | 0.87 | max server load / capacity, core, cola |
| `\numhitCola` | 0.79 | hit ratio, core, cola |
| `\numrhoCH` | 1.33 | max server load / capacity, core, memento |
| `\numhitCH` | 0.66 | hit ratio, core, memento |
| `\numrhoCHBLwhole` | 1.08 | max server load / capacity, core, chbl-e0.25+coh |
| `\numhitCHBLwhole` | 0.63 | hit ratio, core, chbl-e0.25+coh |
| `\numrhoCHBLdep` | 0.96 | max server load / capacity, core, chbl-e0.25+naive |
| `\numhitCHBLdep` | 0.71 | hit ratio, core, chbl-e0.25+naive |
| `\numrhoCHBL` | 0.99 | max server load / capacity, core, chbl-e0.25 |
| `\numhitCHBL` | 0.66 | hit ratio, core, chbl-e0.25 |
| `\numpmCHBLdep` | 73 | stale reads per million, core, chbl-e0.25+naive, thousands |
| `\numpmDCdep` | 282 | stale reads per million, core, dchoices+naive, thousands |
| `\numpmPKGdep` | 283 | stale reads per million, core, pkg+naive, thousands |
| `\numdbDCwhole` | 7,184 | DB reads/s, core, dchoices+coh |
| `\numdbPKG` | 7,091 | DB reads/s, core, pkg |
| `\numdbDC` | 7,085 | DB reads/s, core, dchoices |
| `\numwritesVsCohTwenty` | 34 | % CoLA below the best coherent baseline at 20% writes |
| `\numwritesVsCohTen` | 36 | % CoLA below the best coherent baseline at 10% writes |
| `\numwritesVsCohFive` | 34 | % CoLA below the best coherent baseline at 5% writes |
| `\numwritesVsCohOne` | 17 | % CoLA below the best coherent baseline at 1% writes |
| `\numwritesVsCHLo` | 28 | min % CoLA below CH across write ratios |
| `\numwritesVsCHHi` | 37 | max % CoLA below CH across write ratios |
| `\numwritesVsCHBLLo` | 17 | min % CoLA below CHBL across write ratios |
| `\numwritesVsCHBLHi` | 38 | max % CoLA below CHBL across write ratios |
| `\numwritesVsCohLo` | 17 | min % CoLA below Coh across write ratios |
| `\numwritesVsCohHi` | 36 | max % CoLA below Coh across write ratios |
| `\numwritesVsCHshedLo` | 22 | min % CoLA below CHshed across write ratios |
| `\numwritesVsCHshedHi` | 36 | max % CoLA below CHshed across write ratios |
| `\numwritesVsNoShedLo` | 0 | min % CoLA below NoShed across write ratios |
| `\numwritesVsNoShedHi` | 16 | max % CoLA below NoShed across write ratios |
| `\numwritesGapShedLo` | 3 | min p99 ms CoLA above CH with shedding across write ratios |
| `\numwritesGapShedHi` | 10 | max p99 ms CoLA above CH with shedding across write ratios |
| `\numtoSatCola` | 5.4% | timeouts, Sat, cola |
| `\numrhoSatCola` | 0.88 | max load, Sat, cola |
| `\numdbSatCola` | 7,288 | DB reads/s, Sat, cola |
| `\numtoSatCH` | 20.7% | timeouts, Sat, memento |
| `\numrhoSatCH` | 2.39 | max load, Sat, memento |
| `\numdbSatCH` | 8,843 | DB reads/s, Sat, memento |
| `\numtoSatCHBL` | 13.4% | timeouts, Sat, chbl-e0.25 |
| `\numrhoSatCHBL` | 1.22 | max load, Sat, chbl-e0.25 |
| `\numdbSatCHBL` | 9,891 | DB reads/s, Sat, chbl-e0.25 |
| `\numtoSatNoShed` | 33.5% | timeouts, Sat, pegasus+upd |
| `\numrhoSatNoShed` | 2.52 | max load, Sat, pegasus+upd |
| `\numdbSatNoShed` | 7,594 | DB reads/s, Sat, pegasus+upd |
| `\numtoSatCHshed` | 4.5% | timeouts, Sat, memento+shed |
| `\numrhoSatCHshed` | 0.93 | max load, Sat, memento+shed |
| `\numdbSatCHshed` | 8,978 | DB reads/s, Sat, memento+shed |
| `\numtoSatCHBLshed` | 0.3% | timeouts, Sat, chbl-e0.25+shed |
| `\numrhoSatCHBLshed` | 0.88 | max load, Sat, chbl-e0.25+shed |
| `\numdbSatCHBLshed` | 10,630 | DB reads/s, Sat, chbl-e0.25+shed |
| `\numtoLoadCola` | ?? | timeouts, Load, cola |
| `\numrhoLoadCola` | ?? | max load, Load, cola |
| `\numdbLoadCola` | ?? | DB reads/s, Load, cola |
| `\numtoLoadCH` | ?? | timeouts, Load, memento |
| `\numrhoLoadCH` | ?? | max load, Load, memento |
| `\numdbLoadCH` | ?? | DB reads/s, Load, memento |
| `\numtoLoadCHBL` | ?? | timeouts, Load, chbl-e0.25 |
| `\numrhoLoadCHBL` | ?? | max load, Load, chbl-e0.25 |
| `\numdbLoadCHBL` | ?? | DB reads/s, Load, chbl-e0.25 |
| `\numtoLoadNoShed` | ?? | timeouts, Load, pegasus+upd |
| `\numrhoLoadNoShed` | ?? | max load, Load, pegasus+upd |
| `\numdbLoadNoShed` | ?? | DB reads/s, Load, pegasus+upd |
| `\numtoLoadCHshed` | ?? | timeouts, Load, memento+shed |
| `\numrhoLoadCHshed` | ?? | max load, Load, memento+shed |
| `\numdbLoadCHshed` | ?? | DB reads/s, Load, memento+shed |
| `\numtoLoadCHBLshed` | ?? | timeouts, Load, chbl-e0.25+shed |
| `\numrhoLoadCHBLshed` | ?? | max load, Load, chbl-e0.25+shed |
| `\numdbLoadCHBLshed` | ?? | DB reads/s, Load, chbl-e0.25+shed |
| `\nummodelLo` | 0.55 | min measured/predicted stale share, Zipf |
| `\nummodelHi` | 0.94 | max measured/predicted stale share, Zipf |
| `\numtrRdCHBLdep` | ?? | trace:c34: CH-BL primary-only, stale/1e6 |
| `\numtrRdCHBL` | ?? | trace:c34: CH-BL local tracking, stale/1e6 |
| `\numtrRdDCdep` | ?? | trace:c34: D-Choices primary-only, stale/1e6 |
| `\numtrRdColaVsCH` | ?? | trace:c34: absolute difference between CoLA's and CH's DB reads |
| `\numtrRdRhoCola` | ?? | trace:c34: CoLA max load |
| `\numtrRdRhoCH` | ?? | trace:c34: CH max load |
| `\numtrRdPnnCola` | ?? | trace:c34: CoLA p99 ms |
| `\numtrRdPnnCH` | ?? | trace:c34: CH p99 ms |
| `\numtrWrCHBLdep` | ?? | trace:c7: CH-BL primary-only, stale/1e6 |
| `\numtrWrCHBL` | ?? | trace:c7: CH-BL local tracking, stale/1e6 |
| `\numtrWrDCdep` | ?? | trace:c7: D-Choices primary-only, stale/1e6 |
| `\numtrWrColaVsCH` | ?? | trace:c7: absolute difference between CoLA's and CH's DB reads |
| `\numtrWrRhoCola` | ?? | trace:c7: CoLA max load |
| `\numtrWrRhoCH` | ?? | trace:c7: CH max load |
| `\numtrWrPnnCola` | ?? | trace:c7: CoLA p99 ms |
| `\numtrWrPnnCH` | ?? | trace:c7: CH p99 ms |
| `\numloadVsLo` | ?? | min % CoLA DB requests below the best coherent baseline, 16k-24k |
| `\numloadVsHi` | ?? | max % CoLA DB requests below the best coherent baseline, 16k-24k |
| `\numopsCola` | 3.1 | CoLA cache operations per write, upper bound (deletes + 2 x updates), core |
| `\numzipfAdvLo` | 17 | min % CoLA DB reads below the best coherent baseline, all Zipf configurations |
| `\numzipfAdvHi` | 36 | max % CoLA DB reads below the best coherent baseline, all Zipf configurations |
| `\numpnnGapMax` | 13 | max p99 ms CoLA above the fastest coherent baseline, all Zipf configurations |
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
| `\numrunsAll` | 215 | runs in the coherence campaign |
| `\numcheckedAll` | 117 | checked reads, all runs, millions |
| `\numuncheckedAll` | 0 | reads not checked or malformed, all runs |
| `\numwriteErrorsAll` | 0 | writes reported failed, all runs |
| `\numlowRuns` | 0 | runs that served under 95% of the offered load |
| `\numcheckedCoh` | 66 | checked reads of CoLA, its ablations and coherent-by-design baselines, millions |
| `\numstaleCoh` | 0 | stale reads of CoLA, its ablations and coherent-by-design baselines |
| `\numcheckedCola` | 12.0 | checked reads of CoLA, all runs, millions |
| `\numstaleCola` | 0 | stale reads of CoLA, all runs |
| `\numcheckedColaCore` | 2.7 | checked reads of CoLA in the core configuration, millions |
| `\numboundColaCore` | 1.1 | rule-of-three 95% upper bound on CoLA's stale reads per million, core |
| `\numstaleDCtrackAll` | 0 | stale reads of D-Choices with tracking, all runs |
| `\numopsReqCola` | 1.29 | cache operations per request, core, cola |
| `\numcpuProxyCola` | 3.6 | proxy CPU cores (4 proxies), core, cola |
| `\numnetProxyCola` | 12.5 | proxy network MB/s, core, cola |
| `\numopsReqCH` | 1.18 | cache operations per request, core, memento |
| `\numcpuProxyCH` | 3.5 | proxy CPU cores (4 proxies), core, memento |
| `\numnetProxyCH` | 8.1 | proxy network MB/s, core, memento |
| `\numopsReqCHshed` | 1.10 | cache operations per request, core, memento+shed |
| `\numcpuProxyCHshed` | 3.6 | proxy CPU cores (4 proxies), core, memento+shed |
| `\numnetProxyCHshed` | 11.8 | proxy network MB/s, core, memento+shed |
| `\numopsReqCHBLwhole` | 1.41 | cache operations per request, core, chbl-e0.25+coh |
| `\numcpuProxyCHBLwhole` | 3.6 | proxy CPU cores (4 proxies), core, chbl-e0.25+coh |
| `\numnetProxyCHBLwhole` | 8.4 | proxy network MB/s, core, chbl-e0.25+coh |
| `\numcpuCtl` | 0.12 | controller CPU cores, core, CoLA |
| `\numnetCtlNoShed` | 0.5 | controller network MB/s, core, hot set without shedding |
| `\numnetCtl` | 4.1 | controller network MB/s, core, CoLA |
| `\numopsReqColaPct` | 10% | extra cache operations per request, CoLA over CH, core |
| `\numcpuProxyColaPct` | 2% | extra proxy CPU, CoLA over CH, core |
| `\numcalLo` | 6.2 | real memcached: lowest server time of a single operation, us |
| `\numcalHi` | 6.4 | real memcached: highest server time of a single operation, us |
| `\numcalDelAbsent` | 6.4 | real memcached: delete of an absent key, us |
| `\numcalCAS` | 11.5 | real memcached: version-guarded update (get + CAS store), us |
| `\numrepsMin` | 1 | min repetitions per configuration |
| `\numrepsMax` | 5 | max repetitions per configuration |
