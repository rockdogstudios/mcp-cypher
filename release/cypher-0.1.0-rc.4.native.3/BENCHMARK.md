# Final corrected release versus Phase 1

Exact Phase 1 and native.3 archives, 3 runs each on the same Linux host with the same 40 alternating ordinary queue+deliver and 25 search workload. Median of each run-level statistic. Native.3 trial 1 was materially contended by other local build/test work; retain it rather than discard it. Phase 1 and native.2 raw trials also retained. This automated token-mode setup, not human/agent/passkey wall clock; search is an end-to-end storage-backed MCP query, not raw disk throughput. CPU summed service process time, RSS summed idle/observed peak.

| Metric | Phase 1 | Native.3 | Reduction |
|---|---:|---:|---:|
| Compressed archive bytes | 19,215,563.0 | 10,023,773.0 | 47.8% |
| Two owners: service processes | 4.0 | 2.0 | 50.0% |
| Cold two-owner token setup, ms | 1,532.1 | 899.8 | 41.3% |
| Mutual introduction, ms | 469.9 | 386.0 | 17.8% |
| Delivery median, ms | 139.2 | 84.8 | 39.1% |
| Delivery p95, ms | 189.1 | 150.9 | 20.2% |
| Search median, ms | 103.8 | 89.9 | 13.3% |
| Search p95, ms | 111.6 | 111.0 | 0.5% |
| Idle combined RSS, KiB | 126,224.0 | 68,816.0 | 45.5% |
| Sampled peak combined RSS, KiB | 136,304.0 | 78,532.0 | 42.4% |
| Workload service CPU, ms | 2,750.0 | 1,630.0 | 40.7% |
| Two closed DBs, bytes | 442,368.0 | 442,368.0 | 0.0% |

Phase 1 archive + mandatory reviewed wheel is 26,376,910 bytes; native.3 archive 10,023,773 bytes, fresh native runtime needs compatible libc and OpenSSL 3 only. New-owner native setup helper test is separately timed in ordinary-readiness.log, not mixed into the comparative fixture. No 10× or two-minute claim.
