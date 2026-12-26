# AtomPatch Empirical Benchmark Summary

Generated: `2026-12-26T21:31:50Z` (go1.24.3, linux/amd64)

## Study 1: 180-Mutation Patch Resolution & Ambiguity Safety (125 Valid + 55 Adversarial Traps)

| Resolver | Valid Recovery (125) | Trap Misapplication (55) | Precision | Recall | F1 | Latency (µs) |
|---|---:|---:|---:|---:|---:|---:|
| Strict StrReplace | 25/125 (**20.0%**) | 0/55 (**0.0%**) | 100.0% | 20.0% | **33.3%** | 3.7 |
| Naive Fuzzy (delta=0) | 125/125 (**100.0%**) | 55/55 (**100.0%**) | 69.4% | 100.0% | **82.0%** | 888.8 |
| AtomPatch 4-Tier (tau=0.86, delta=0.08) | 125/125 (**100.0%**) | 0/55 (**0.0%**) | 100.0% | 100.0% | **100.0%** | 846.0 |

### Study 1 Per-Class Breakdown

| Drift Class | Tasks | Target | Strict StrReplace | Naive Fuzzy (delta=0) | AtomPatch 4-Tier |
|---|---:|---|---:|---:|---:|
| Exact Match (Control) | 25 | Apply | 100.0% | 100.0% | **100.0%** |
| Stale Line-Number Drift | 25 | Apply | 0.0% | 100.0% | **100.0%** |
| Tab/Space Indent Drift | 25 | Apply | 0.0% | 100.0% | **100.0%** |
| Trailing-Whitespace Drift | 25 | Apply | 0.0% | 100.0% | **100.0%** |
| Minor Context/Comment Drift | 25 | Apply | 0.0% | 100.0% | **100.0%** |
| Duplicate-Block Ambiguity Trap | 25 | Safe Reject | 100.0% | 0.0% | **100.0%** |
| Asymmetric Near-Dup Trap | 15 | Safe Reject | 100.0% | 0.0% | **100.0%** |
| Hallucinated-Block Trap | 15 | Safe Reject | 100.0% | 0.0% | **100.0%** |

## Study 2: 60 Multi-File Atomic Refactoring & Propagation Transactions (Go / Python / TypeScript)

| Engine | Clean Commit (15) | Faults Blocked (45) | Corrupted Repo States (CRSR) | Prop. F1 | Syntax Caught | Rollback Integrity |
|---|---:|---:|---:|---:|---:|---:|
| Sequential Non-Atomic | 15/15 | 0/45 | 45/60 (**75.0%**) | **0.0%** | 0/15 | 0.0% |
| AtomPatch ACID (3-Gate) | 15/15 | 45/45 | 0/60 (**0.0%**) | **100.0%** | 15/15 | 100.0% |

## Study 3: Live Pre-Commit Interception Latency & Two-Tier Cached Repair Cost

| Live Scenario | AtomPatch Gate (ms) | Live Test Subprocess (ms) | Speedup |
|---|---:|---:|---:|
| Go Arity Mismatch vs `go test` | **0.137 ms** | 89.19 ms | **651.0x** |
| Go Syntax Fault vs `go test` | **0.036 ms** | 81.80 ms | **2272.2x** |
| Python Arity Mismatch vs `pytest` | **0.105 ms** | 228.30 ms | **2174.3x** |

| Provider | Dirty Recovery@1 | Non-Atomic USD | AtomPatch USD | Saved % | Reduction |
|---|---:|---:|---:|---:|---:|
| Anthropic-Tier ($3/1M, 0.10x read) | 20% | $0.1550 | **$0.0157** | **89.9%** | **9.9x** |
| Anthropic-Tier ($3/1M, 0.10x read) | 50% | $0.0587 | **$0.0157** | **73.3%** | **3.8x** |
| Anthropic-Tier ($3/1M, 0.10x read) | 80% | $0.0363 | **$0.0157** | **56.8%** | **2.3x** |
| OpenAI-Tier ($2.50/1M, 0.50x read) | 20% | $0.3100 | **$0.0440** | **85.8%** | **7.0x** |
| OpenAI-Tier ($2.50/1M, 0.50x read) | 50% | $0.1102 | **$0.0440** | **60.0%** | **2.5x** |
| OpenAI-Tier ($2.50/1M, 0.50x read) | 80% | $0.0672 | **$0.0440** | **34.4%** | **1.5x** |
| Gemini-Tier ($1.25/1M, 0.25x read) | 20% | $0.0935 | **$0.0120** | **87.1%** | **7.8x** |
| Gemini-Tier ($1.25/1M, 0.25x read) | 50% | $0.0340 | **$0.0120** | **64.6%** | **2.8x** |
| Gemini-Tier ($1.25/1M, 0.25x read) | 80% | $0.0208 | **$0.0120** | **42.1%** | **1.7x** |

## Study 4: 5-Stage Cumulative Ablation (240 Total Tasks)

| Stage | Study 1 Valid (125) | Study 1 Traps Safe (55) | Study 2 Multi-File Safe (60) | Overall Safe Score (240) |
|---|---:|---:|---:|---:|
| 1. Exact Only | 20.0% | 100.0% | 25.0% | **39.6%** |
| 2. +IndentNorm (T2) | 80.0% | 100.0% | 25.0% | **70.8%** |
| 3. +FuzzyMargin (T3) | 100.0% | 100.0% | 25.0% | **81.2%** |
| 4. +SyntaxGate (G2) | 100.0% | 100.0% | 50.0% | **87.5%** |
| 5. +PropGate (Full) | 100.0% | 100.0% | 100.0% | **100.0%** |
