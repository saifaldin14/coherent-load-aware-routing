| macro | value | meaning |
|---|---|---|
| `\numcmpReqLo` | 2.10 | min request max/mean, whole-key schemes, N=16, alpha=0.99 |
| `\numcmpReqHi` | 2.47 | max request max/mean, whole-key schemes, N=16, alpha=0.99 |
| `\numcmpReqSkewLo` | 3.83 | min request max/mean, whole-key schemes, N=16, alpha=1.2 |
| `\numcmpReqSkewHi` | 4.51 | max request max/mean, whole-key schemes, N=16, alpha=1.2 |
| `\numcmpReqBigLo` | 3.2 | min request max/mean, whole-key schemes, N=32, alpha=0.99 |
| `\numcmpReqBigHi` | 3.8 | max request max/mean, whole-key schemes, N=32, alpha=0.99 |
| `\numcmpReqRingTen` | 2.67 | request max/mean, ring v=10, N=16, alpha=0.99 |
| `\numcmpKeyLo` | 1.02 | min key max/mean, N=16, schemes other than ring and LRH |
| `\numcmpKeyHi` | 1.02 | max key max/mean, N=16, schemes other than ring and LRH |
| `\numcmpKeyRing` | 1.12 | key max/mean, ring v=100, N=16 |
| `\numcmpKeyRingTen` | 1.65 | key max/mean, ring v=10, N=16 |
| `\numcmpLPT` | 1.25 | max/mean of a greedy LPT whole-key assignment, N=16, alpha=0.99 |
| `\numcmpLPTSkew` | 3.14 | LPT max/mean, N=16, alpha=1.2 |
| `\numcmpHotShare` | 20% | share of requests for the hottest key, alpha=1.2 |
| `\numcmpSpillTight` | 26% | CH-BL eps=0.05: share of requests not served by the home |
| `\numcmpCopiesTight` | 1.43 | CH-BL eps=0.05: servers per requested key |
| `\numcmpSpill` | 12% | CH-BL eps=0.25: share of requests not served by the home |
| `\numcmpCopies` | 1.14 | CH-BL eps=0.25: servers per requested key |
| `\numcmpSpillLoose` | 2% | CH-BL eps=1: share of requests not served by the home |
| `\numcmpCopiesLoose` | 1.02 | CH-BL eps=1: servers per requested key |
| `\numcmpModRemap` | 94% | keys moved by modulo on a join |
| `\numcmpJoinIdeal` | 5.9% | ideal share moved on a join |
| `\numcmpMaglevExcess` | 0.3% | Maglev excess keys moved on a join |
| `\numcmpLRHJoin` | 9.7% | keys LRH moves on a join |
| `\numcmpDxRestore` | 11% | keys not restored by Dx after undoing a change |
| `\numcmpHitLo` | 0.835 | min hit ratio, whole-key, alpha=0.99, N=16 |
| `\numcmpHitHi` | 0.838 | max hit ratio, whole-key, alpha=0.99, N=16 |
| `\numcmpHitBLLo` | 0.814 | min hit ratio, CH-BL/RJ-CH, alpha=0.99 |
| `\numcmpHitBLHi` | 0.815 | max hit ratio, CH-BL/RJ-CH, alpha=0.99 |
| `\numcmpLiveLo` | 2.10 | min live request max/mean, whole-key, alpha=0.99 |
| `\numcmpLiveHi` | 2.47 | max live request max/mean, whole-key, alpha=0.99 |
| `\numcmpHitCostLo` | 1.6 | min hit-ratio points bounded loads lose vs the best whole-key scheme, alpha>=0.9 |
| `\numcmpHitCostHi` | 2.4 | max hit-ratio points bounded loads lose vs the best whole-key scheme, alpha>=0.9 |
| `\numcmpBackendMoreLo` | 6 | min % more store requests under bounded loads vs the best whole-key scheme, alpha>=0.9 |
| `\numcmpBackendMoreHi` | 19 | max % more store requests under bounded loads vs the best whole-key scheme, alpha>=0.9 |
| `\numcmpMedLat` | 4.4 | median p50 ms, alpha=0.99 |
| `\numcmpModDipLo` | 21 | min hit-ratio dip (points), modulo, any event |
| `\numcmpModDipHi` | 28 | max hit-ratio dip (points), modulo, any event |
| `\numcmpModExtraLo` | 8.7 | min thousand extra store requests, modulo, any event |
| `\numcmpModExtraHi` | 11.7 | max thousand extra store requests, modulo, any event |
| `\numcmpDipJoinLo` | 2 | min hit-ratio dip (points), consistent schemes, join |
| `\numcmpDipJoinHi` | 4 | max hit-ratio dip (points), consistent schemes, join |
| `\numcmpExtraJoinLo` | 0.7 | min thousand extra store requests, consistent schemes, join |
| `\numcmpExtraJoinHi` | 1.6 | max thousand extra store requests, consistent schemes, join |
| `\numcmpDipLeaveLo` | 3 | min hit-ratio dip (points), consistent schemes, leave |
| `\numcmpDipLeaveHi` | 6 | max hit-ratio dip (points), consistent schemes, leave |
| `\numcmpExtraLeaveLo` | 1.5 | min thousand extra store requests, consistent schemes, leave |
| `\numcmpExtraLeaveHi` | 2.5 | max thousand extra store requests, consistent schemes, leave |
| `\numcmpDipCrashLo` | 4 | min hit-ratio dip (points), consistent schemes, crash |
| `\numcmpDipCrashHi` | 6 | max hit-ratio dip (points), consistent schemes, crash |
| `\numcmpExtraCrashLo` | 1.9 | min thousand extra store requests, consistent schemes, crash |
| `\numcmpExtraCrashHi` | 2.6 | max thousand extra store requests, consistent schemes, crash |
| `\numcmpDipBurstLo` | 13 | min hit-ratio dip (points), consistent schemes, burst |
| `\numcmpDipBurstHi` | 19 | max hit-ratio dip (points), consistent schemes, burst |
| `\numcmpExtraBurstLo` | 4.9 | min thousand extra store requests, consistent schemes, burst |
| `\numcmpExtraBurstHi` | 6.0 | max thousand extra store requests, consistent schemes, burst |
| `\numcmpModRecovery` | 11 | s for modulo to recover after a crash |
| `\numcmpDetect` | 1.5 | s from crash to view change (mean) |
| `\numcmpCrashMean` | 5.0 | mean crash dip, consistent schemes (points) |
| `\numcmpLeaveMean` | 3.8 | mean leave dip, consistent schemes (points) |
| `\numcmpModSlow` | 14 | slow seconds (p99>100ms of 16), modulo, crash |
| `\numcmpModWorst` | 1.2 | worst per-second p99 (s), modulo, crash |
| `\numcmpSlowLo` | 1.6 | min slow seconds, consistent, crash |
| `\numcmpSlowHi` | 2.0 | max slow seconds, consistent, crash |
| `\numcmpBurstSlowLo` | 6 | min slow seconds, consistent, burst |
| `\numcmpBurstSlowHi` | 9 | max slow seconds, consistent, burst |
| `\numcmpModBurstSlow` | 16 | slow seconds, modulo, burst |
| `\numcmpUtilLo` | 68 | min % store utilisation before the event, whole-key |
| `\numcmpUtilHi` | 71 | max % store utilisation before the event, whole-key |
| `\numcmpUtilBLLo` | 76 | min % store utilisation before the event, bounded loads |
| `\numcmpUtilBLHi` | 77 | max % store utilisation before the event, bounded loads |
| `\numcmpCapToLo` | 14 | min % timeouts, whole-key, 8k |
| `\numcmpCapToHi` | 18 | max % timeouts, whole-key, 8k |
| `\numcmpCapToBLLo` | 1.2 | min % timeouts, bounded, 8k |
| `\numcmpCapToBLHi` | 2.8 | max % timeouts, bounded, 8k |
| `\numcmpCapHitLo` | 0.68 | min hit ratio, whole-key, 8k |
| `\numcmpCapHitHi` | 0.71 | max hit ratio, whole-key, 8k |
| `\numcmpCapHitBLLo` | 0.80 | min hit ratio, bounded, 8k |
| `\numcmpCapHitBLHi` | 0.81 | max hit ratio, bounded, 8k |
| `\numcmpCapGainLo` | 9 | min hit-ratio points bounded loads gain over whole-key at 8k |
| `\numcmpCapGainHi` | 13 | max hit-ratio points bounded loads gain over whole-key at 8k |
| `\numcmpCapTight` | 0.76 | hit ratio, CH-BL eps=0.05, 8k |
| `\numcmpNsHRW` | 19,300 | lookup ns at N=1e4, hrw |
| `\numcmpNsMod` | 4 | lookup ns at N=1e4, modulo |
| `\numcmpNsJump` | 121 | lookup ns at N=1e4, jump |
| `\numcmpNsJumpBack` | 26 | lookup ns at N=1e4, jumpback |
| `\numcmpNsAnchor` | 6 | lookup ns at N=1e4, anchor |
| `\numcmpNsRing` | 182 | lookup ns at N=1e4, ring-v100 |
| `\numcmpMaglevBuild` | 83 | Maglev rebuild ms at N=1e4 |
| `\numcmpNsSmallMax` | 276 | slowest lookup ns at N<=100 (any scheme; HRW at N=100) |
| `\numcmpRetried` | 78 | steady-state and churn runs that took more than one attempt |
| `\numcmpRetriedRuns` | 550 | steady-state and churn runs |
| `\numcmpRetryLo` | 6 | fewest retried runs of one scheme |
| `\numcmpRetryHi` | 10 | most retried runs of one scheme |
