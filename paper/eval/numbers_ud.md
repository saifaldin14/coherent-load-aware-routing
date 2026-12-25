| macro | value | meaning |
|---|---|---|
| `\numsvClusters` | 54 | clusters in the survey |
| `\numsvIncluded` | 52 | clusters in the summary |
| `\numsvTen` | 20 | clusters where update-all saves at least 10% of delete's database reads |
| `\numsvFive` | 27 | clusters where update-all saves under 5% |
| `\numsvHalf` | 12 | clusters where update-all saves at least 40% |
| `\numsvWorse` | 6 | clusters where update-all reads at least 1% more than delete |
| `\numsvWorstMore` | 66\% | largest increase in database reads from update-all |
| `\numsvBest` | 99.9\% | largest saving of update-all |
| `\numsvMedian` | 3.8\% | median saving of update-all over the summary clusters |
| `\numsvHotRatio` | 4\% | median share of update-all's saving that update-hot gets (clusters >= 10%) |
| `\numsvTenTen` | 20 | clusters saving >= 10% with refill window 10 s (-1: no refills) |
| `\numsvFiveTen` | 27 | clusters saving < 5% with refill window 10 |
| `\numsvIncludedTen` | 52 | clusters in the summary with window 10 |
| `\numsvTenAll` | 22 | clusters saving >= 10% with refill window -1 s (-1: no refills) |
| `\numsvFiveAll` | 25 | clusters saving < 5% with refill window -1 |
| `\numsvIncludedAll` | 52 | clusters in the summary with window -1 |
| `\numsvRefillClusters` | 22 | clusters where refills are at least 1% of requests |
| `\numrdTen` | ?? | pending: read-since-stored rule |
| `\numrdWorse` | ?? | pending: read-since-stored rule |
| `\numrdWorstMore` | ?? | pending: read-since-stored rule |
| `\numrdMedian` | ?? | pending: read-since-stored rule |
| `\numrdShare` | ?? | pending: read-since-stored rule |
| `\numrdHarmLeft` | ?? | pending: read-since-stored rule |
| `\numtrRunClusters` | 10 | clusters replayed on real memcached |
| `\numtrRegWithin` | ?? | reg: clusters within 10 points of the prediction |
| `\numtrRegMaxGap` | ?? | reg: largest gap, points |
| `\numtrRegMax` | ?? | reg: largest measured saving |
| `\numtrRegMin` | ?? | reg: smallest measured saving |
| `\numtrRegTen` | ?? | reg: clusters saving at least 10% |
| `\numtrNoWaitWithin` | ?? | nw: clusters within 10 points of the prediction |
| `\numtrNoWaitMaxGap` | ?? | nw: largest gap, points |
| `\numtrNoWaitMax` | ?? | nw: largest measured saving |
| `\numtrNoWaitMin` | ?? | nw: smallest measured saving |
| `\numtrNoWaitTen` | ?? | nw: clusters saving at least 10% |
| `\numtrBothWaitWithin` | ?? | w: clusters within 10 points of the prediction |
| `\numtrBothWaitMaxGap` | ?? | w: largest gap, points |
| `\numtrBothWaitMax` | ?? | w: largest measured saving |
| `\numtrBothWaitMin` | ?? | w: smallest measured saving |
| `\numtrBothWaitTen` | ?? | w: clusters saving at least 10% |
| `\numtrWaitMax` | ?? | largest saving from waiting on leases alone (delete) |
| `\numtrWaitTen` | ?? | clusters where waiting alone saves at least 10% |
| `\numtrMaxHitDrop` | ?? | largest read hit ratio drop of update-all, points |
| `\numudzUpdCore` | ?? | pending: core |
| `\numudzShedCore` | ?? | pending: core |
| `\numudzColaCore` | ?? | pending: core |
| `\numudzUpdWOne` | ?? | pending: wOne |
| `\numudzShedWOne` | ?? | pending: wOne |
| `\numudzColaWOne` | ?? | pending: wOne |
| `\numudzUpdWFive` | ?? | pending: wFive |
| `\numudzShedWFive` | ?? | pending: wFive |
| `\numudzColaWFive` | ?? | pending: wFive |
| `\numudzUpdWTwenty` | ?? | pending: wTwenty |
| `\numudzShedWTwenty` | ?? | pending: wTwenty |
| `\numudzColaWTwenty` | ?? | pending: wTwenty |
| `\numudzUpdSat` | ?? | pending: sat |
| `\numudzShedSat` | ?? | pending: sat |
| `\numudzColaSat` | ?? | pending: sat |
| `\numudzUpdLoad` | ?? | pending: load |
| `\numudzShedLoad` | ?? | pending: load |
| `\numudzColaLoad` | ?? | pending: load |
| `\numcapPnnLow` | 2.2\,s--2.5\,s | p99 at 1,000 gets/s under a 2.6% CPU quota (8 and 64 connections) |
| `\numcapSatLow` | 733 | saturation get hits/s under a 2.6% quota |
| `\numcapPnnHigh` | 17\,ms--18\,ms | p99 at 1,000 gets/s under a 5% CPU quota (8 and 64 connections) |
| `\numcapSatHigh` | 1,502 | saturation get hits/s under a 5% quota |
| `\nummccDataMB` | 90 | paper_mc/mc_overhead.csv: data held by the cache servers, MB (CH, alpha 0.99) |
| `\numemuDataMB` | 63 | paper_final/stale_overhead.csv: data held by the cache servers, MB (CH, alpha 0.99) |
