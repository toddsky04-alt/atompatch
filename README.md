<div align="center">

# AtomPatch: Atomic Transactional Code Patching with Pre-Commit AST and Cross-File Propagation Verification for AI Coding Agents

**Zero-Dependency ACID Shadow-Staging Patch Engine, 4-Tier Dual-Gated Resolver & MCP Server for Autonomous Coding Agents**

[![Research Paper (PDF)](https://img.shields.io/badge/Paper-PDF%20(9%20Pages)-b31b1b?style=for-the-badge&logo=adobeacrobatreader&logoColor=white)](paper/atompatch_paper.pdf)
[![arXiv Bundle](https://img.shields.io/badge/arXiv--Ready-LaTeX%20Bundle-0072B2?style=for-the-badge&logo=latex&logoColor=white)](paper/arxiv_bundle.tar.gz)
[![CI](https://img.shields.io/github/actions/workflow/status/toddsky04-alt/atompatch/ci.yml?style=for-the-badge&label=CI)](https://github.com/toddsky04-alt/atompatch/actions/workflows/ci.yml)
[![Release](https://img.shields.io/badge/Release-v0.1.0-009E73?style=for-the-badge)](https://github.com/toddsky04-alt/atompatch/releases)
[![Go](https://img.shields.io/badge/Go-1.24+%20(Zero%20Deps)-00ADD8?style=for-the-badge&logo=go&logoColor=white)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-334155?style=for-the-badge)](LICENSE)

[**Read the Full Paper (PDF)**](paper/atompatch_paper.pdf) · [**LaTeX Source**](paper/main.tex) · [**arXiv Upload Bundle**](paper/arxiv_bundle.tar.gz) · [**Reproducible 4-Study Results**](eval/results/SUMMARY.md) · [**한국어 README**](README.ko.md) · [**한국어 논문 요약**](paper/PAPER.ko.md)

*Companion Research (Paper #1):* [**NoEcho**](https://github.com/toddsky04-alt/noecho) — *Eliminating Quadratic Echo Amplification and Thrashing Loops in Coding Agents via Append-Only Semantic Deltas*

</div>

---

## Research Paper Overview

> **Abstract (Summary):** Strict string-replacement tools reject legitimate LLM patches on minor tab/space indentation, trailing whitespace, or line-number drift; naive fuzzy matchers silently corrupt duplicate boilerplate blocks; and sequential file-by-file writes leave repositories in partially mutated, broken states whenever a mid-refactor edit introduces a syntax error or omits a cross-file caller update—precisely the dirty intermediate states from which recent studies (Anh & Luong, AAMAS 2027) show coding agents achieve only **11.9%–23.9% Recovery@1**. **AtomPatch** models multi-file agent editing as an **ACID write-ahead shadow transaction** gated by three sub-millisecond pre-commit verifiers—a **4-Tier Dual-Gated $(\tau,\delta)$ Resolver**, a **Pre-Commit AST/Syntax Integrity Gate**, and a **Cross-File Symbol & Signature Propagation Gate**—writing zero bytes to disk until every gate passes.

### Formal Theorems & Empirical Highlights (4 Reproducible Studies, 240 Tasks)

| Study | Scope | Key Verified Finding (`eval/results/benchmark_results.json`) |
|---|---|---|
| **Theorem 1–3** | Formal Theory | Proves **Non-Atomic Multi-File Corruption Cascade** ($1-(1-p)^M$ vs. ACID $0$), **Dual-Gate Uniqueness & Hallucination Soundness** ($\sigma \ge \tau \land \Delta\sigma \ge \delta$), and **Pre-Commit Interception Cost & Latency Dominance**. |
| **Study 1** | 180 Tasks (125 Drift + 55 Traps) | Valid drift recovery **20.0% → 100.0%** vs. `Strict StrReplace`; adversarial trap misapplication **100.0% → 0.0%** vs. `Naive Fuzzy (δ=0)`; **100.0% F1** at 0.85 ms latency. |
| **Study 2** | 60 Multi-File Repos (Go / Py / TS) | Corrupted Repo State Rate (CRSR) **75.0% → 0.0%**; Cross-File Propagation **100.0% F1** (30/30); Syntax Interception **100.0%** (15/15); SHA-256 Rollback Integrity **100.0%**; **0.196 ms** mean 3-gate overhead. |
| **Study 3** | Live `go test` / `pytest` + 3 API Tiers | Fault detection **651×–2,272× faster** (`0.036–0.137 ms` vs. `81.8–228.3 ms`); expected two-tier cached repair cost **-34.4% to -89.9% (1.5×–9.9× cheaper)** across Anthropic, OpenAI, and Gemini tiers. |
| **Study 4** | 240-Task Ablation + $(\tau,\delta)$ Grid | 5-Stage Safe Execution: `39.6% → 70.8% → 81.2% → 87.5% → 100.0%`. 24-point heatmap confirms both $\tau$ and $\delta$ are strictly necessary; default $(\tau=0.86, \delta=0.08)$ centers the 100.0% F1 plateau. |

### Paper Figures (Generated Directly from `make eval`)

<p align="center">
  <img src="paper/figures/fig_resolution.png" alt="Study 1: 8-Class Drift Recovery and Adversarial Trap Safety" width="96%" />
  <br />
  <em><b>Figure 2:</b> Empirical verification of Theorem 2 across 180 mutations — AtomPatch recovers 100.0% of drifted edits while maintaining 0.0% misapplication across symmetric duplicates, asymmetric near-duplicates, and hallucinated blocks.</em>
</p>

<p align="center">
  <img src="paper/figures/fig_atomic_propagation.png" alt="Study 2: Multi-File Atomic Integrity and Sub-Millisecond 3-Gate Overhead" width="96%" />
  <br />
  <em><b>Figure 3:</b> Empirical verification of Theorem 1 across 60 live-disk Go, Python, and TypeScript transactions — CRSR drops from 75.0% to 0.0% with 100.0% propagation F1 and 0.158–0.246 ms total overhead.</em>
</p>

<p align="center">
  <img src="paper/figures/fig_interception_cost.png" alt="Study 3: Live Pre-Commit Speedup and Multi-Provider Two-Tier Cached Repair Cost" width="96%" />
  <br />
  <em><b>Figure 4:</b> Empirical verification of Theorem 3 — 651×–2,272× faster fault interception than live <code>go test</code>/<code>pytest</code> execution and 7.0×–9.9× lower expected repair cost under empirical dirty-state Recovery@1 (ρ=0.20).</em>
</p>

<p align="center">
  <img src="paper/figures/fig_pareto_ablation.png" alt="Study 4: 5-Stage Component Ablation and Dual-Gate (tau, delta) F1 Heatmap" width="96%" />
  <br />
  <em><b>Figure 5:</b> 5-stage ablation across all 240 tasks and 24-point dual-gate (τ, δ) F1 heatmap proving why both similarity threshold τ and uniqueness margin δ are essential.</em>
</p>

### Reproduce Every Number, Figure, and the PDF in One Command

```bash
git clone https://github.com/toddsky04-alt/atompatch.git
cd atompatch
go test -race ./...
make paper   # runs Studies 1-4 -> generates vector PDFs/PNGs -> compiles paper/atompatch_paper.pdf & arxiv_bundle.tar.gz
```

---

## Why `atompatch`?

| Capability | Strict `StrReplace` | Naive Fuzzy Patcher | **`atompatch`** |
|---|:---:|:---:|:---:|
| Recovers tab/space indent, trailing WS, stale lines, minor context drift | No | Yes | **Yes (4-Tier Cascade)** |
| **Blocks duplicate/near-duplicate & hallucinated misapplications** | Yes | **No (100% trap corruption)** | **Yes (Dual Gate $\tau, \delta$)** |
| **Structural symbol-scoped edits (`Engine.Apply`, immune to line drift)** | No | No | **Yes (Tier 4 AST/Outline)** |
| **Pre-commit AST / lexical syntax gate (Go, Py, TS/JS, Rust, JSON, C/Java)** | No | No | **Yes (<0.05 ms)** |
| **Pre-commit cross-file dangling-reference & signature-arity propagation gate** | No | No | **Yes (<0.1 ms)** |
| **ACID multi-file all-or-nothing commit + instant SHA-256 `undo`** | No | No | **Yes (0.0% CRSR)** |
| **Zero-dependency static binary + 6-tool stdio MCP server** | N/A | Varies | **Yes (Go stdlib)** |

---

## Live Demo Output (`atompatch demo`)

```text
=== STEP 1: Tier-2 Indentation Adaptation (4-space LLM patch applied cleanly to tab-indented Go file) ===
[atompatch COMMITTED | tx-001-9fd798cd76 | 1 file(s) | 1 op(s) | 0.47 ms]
  ✓ calc.go (lines 4-6, TIER2_INDENT_NORM, sim=1.00)
  (gates: resolve=0.03ms, syntax=0.06ms, propagation=0.06ms | undo: `atompatch undo tx-001-9fd798cd76`)

=== STEP 2: Pre-Commit Cross-File Propagation Gate (Add parameter to ComputeTax without updating checkout.go) ===
!! [atompatch ABORTED: CROSS-FILE PROPAGATION GATE | 0 files written to disk]
   pre-commit propagation gate blocked transaction: 1 broken cross-file reference(s)/arity mismatch(es); 0 files written to disk
   - checkout.go:4: [ARITY_MISMATCH] ComputeTax — call passes 2 arg(s), but updated signature in calc.go expects 3 arg(s)
       return subtotal + ComputeTax(subtotal, 0.08)
   Fix: include the caller updates above in the same atomic tx_multi_edit call.

=== STEP 3: Atomic Multi-File Co-Edit (Definition + Caller updated together -> COMMITTED!) ===
[atompatch COMMITTED | tx-002-2aecda9e75 | 2 file(s) | 2 op(s) | 1.41 ms]
  ✓ calc.go (lines 3-3, TIER1_EXACT, sim=1.00)
  ✓ checkout.go (lines 4-4, TIER1_EXACT, sim=1.00)

=== STEP 4: Instant Atomic Rollback (`atompatch undo`) ===
[atompatch ROLLED BACK | tx-002-2aecda9e75 | restored 2 file(s): calc.go, checkout.go]
```

---

## Quickstart & Agent Integration

### Build & Install

```bash
git clone https://github.com/toddsky04-alt/atompatch.git
cd atompatch
make build        # binary at ./bin/atompatch (or `make install`)
./bin/atompatch demo
```

### One-Command MCP & Skill Integration

```bash
atompatch init --write
```

Or register [`integrations/mcp-config.json`](integrations/mcp-config.json):

```json
{
  "mcpServers": {
    "atompatch": {
      "command": "atompatch",
      "args": ["mcp", "--session", "default"]
    }
  }
}
```

**Exposed MCP Tools (6):** `tx_edit`, `tx_symbol_edit`, `tx_multi_edit`, `tx_verify`, `tx_undo`, `tx_status`.

### CLI Usage

```bash
atompatch apply  --file calc.go --search "return a + b" --replace "return a * b"
atompatch symbol --file svc.go --symbol "Engine.Apply" --search "return 1" --replace "return 42"
atompatch verify --plan refactor.json          # dry-run all 3 pre-commit gates (0 disk writes)
atompatch multi  --plan refactor.json          # atomic multi-file commit
atompatch undo                                 # instant byte-exact rollback of latest tx
atompatch log                                  # transaction history & pre-commit interception counts
```

---

## Citation

If you use **AtomPatch**, its theoretical results, or the 4-study evaluation suite in your research or engineering work, please cite:

```bibtex
@article{atompatch2026,
  title   = {AtomPatch: Atomic Transactional Code Patching with Pre-Commit AST and Cross-File Propagation Verification for AI Coding Agents},
  author  = {{toddsky04-alt (AtomPatch Research)}},
  year    = {2026},
  month   = {December},
  note    = {Software and reproducible evaluation suite available at \url{https://github.com/toddsky04-alt/atompatch}},
  url     = {https://github.com/toddsky04-alt/atompatch}
}
```

## License

MIT — see [LICENSE](LICENSE).
