# Changelog

All notable changes to `atompatch` are documented here.

## [0.1.0] - 2026-12-26 (Initial Research & Production Release)

### Added
- **4-Tier Cascade Anchor-Aware Patch Resolver (`internal/matcher`)**: Exact match with multiplicity guard, Tier 2 indentation-adapting normalization (preserving tab/space styles), Tier 3 bounded token-anchored LCS fuzzy matcher gated by both similarity threshold $\tau=0.86$ and uniqueness margin $\delta=0.08$, and Tier 4 structural symbol-scoped targeting (`Engine.Apply`, `compute_tax`).
- **Pre-Commit Syntax Integrity Gate (`internal/syntax`)**: Native Go `go/parser` AST checking, JSON validation, depth-aware Python lexical/structural verifier (including type-annotated block headers), and brace-language lexical state machines for TypeScript, JavaScript, Rust, C/C++, and Java.
- **Cross-File Symbol & Signature Dependency Propagation Gate (`internal/symbols`)**: Detects `DANGLING_REFERENCE` (deleted/renamed symbols) and `ARITY_MISMATCH` (incompatible call argument counts) across untouched workspace files prior to disk commit across Go (`go/ast`), Python, TypeScript/JS, and Rust.
- **Write-Ahead Shadow Transaction Engine & Undo Journal (`internal/tx`)**: Stages $1..M$ file mutations in RAM, enforces all 3 pre-commit gates before touching disk, commits atomically via temp-file+rename, and supports `<1 ms` byte-exact rollback via `atompatch undo`.
- **Zero-Dependency Stdio MCP Server (`internal/mcp`) & CLI (`cmd/atompatch`)**: Exposes 6 MCP tools (`tx_edit`, `tx_symbol_edit`, `tx_multi_edit`, `tx_verify`, `tx_undo`, `tx_status`), one-command `atompatch init --write`, and built-in 4-step `atompatch demo`.
- **9-Page Academic Research Paper & 4-Study Reproducible Benchmark (`paper/`, `cmd/atompatch-bench`, `make paper`)**: 3 formal Theorems + Proofs, 180-task drift/trap study, 60-transaction multi-file study, live `go test`/`pytest` speedup & two-tier cached repair cost study, and 240-task 5-stage ablation + 24-point $(\tau, \delta)$ heatmap.
