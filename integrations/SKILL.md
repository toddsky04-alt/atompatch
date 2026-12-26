---
name: atompatch
description: Atomic transactional code patching with pre-commit AST syntax and cross-file dependency propagation verification.
---

# AtomPatch Agent Protocol

Use `atompatch` MCP tools (or CLI) for safe, zero-corruption code editing:

1. **Single-file edits:** Call `tx_edit` (or `tx_symbol_edit` with `target_symbol` to avoid line-number drift).
2. **Multi-file refactors:** ALWAYS bundle API/signature edits and all cross-file caller updates in ONE `tx_multi_edit` call.
3. **Zero-corruption recovery:** If `ABORTED_SYNTAX`, `ABORTED_PROPAGATION`, or `ABORTED_MATCH` is returned, **0 bytes were written to disk** — apply the reported candidate lines or broken caller locations and retry cleanly.
4. **Instant undo:** Run `tx_undo` to restore exact byte-for-byte pre-images of the latest transaction in `<1 ms`.
