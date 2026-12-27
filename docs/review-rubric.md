# Codebase Review Rubric

Separates **hard invariants** (enforced mechanically by CI and stop hooks) from **editorial preferences** (checked via fresh-context diff review).

## 1. Hard Invariants (Deterministic Gates)

Never suppress or bypass these:
- **Layer boundaries & subtree registration**: `.golangci.yml` (`depguard`)
- **C4 topology, diagram freshness, doc policy**: `mise run arch:check` (`ENTRYPOINT_UNMAPPED`, `UNMAPPED_EXTERNAL_IO`, `DIAGRAM_STALE`, `DOC_POLICY`, `SYSTEM_TEST_DIRECTIVE`)
- **Generated code parity**: `mise run wire:check` and `mise run mocks:check`
- **No silent error drops or unreachable code**: `errcheck` (`check-blank: true`) and `mise run check:deadcode`
- **Isolated tests**: use `t.TempDir()`, never mutate the live working tree

## 2. Override Policy (Soft Heuristics Only)

Overrides require an explicit justification and automatically nominate the change for editorial review:
- **Go linters**: `//nolint:<linter> // <reason>` (`nolintlint` enforces `require-specific: true` and `require-explanation: true`).
- **Architecture hygiene**: `// +ci:ignore <CODE> // <reason>` — allowed **only** for `FILE_SIZE` and `MISSING_TESTS`. Any other code or a missing `// <reason>` emits `INVALID_IGNORE`.

## 3. Editorial Review Checklist (Fresh-Context Diff Pass)

Review `git diff` without author sunk-cost bias and ask five questions:

1. **Deletion over addition**: What helper functions, intermediate maps, config options, or wrappers can be deleted or collapsed without losing behavior?
2. **Fail-closed edge cases**: Does any string rewrite, fallback, or skip silently succeed when an assumption breaks (e.g., missing template placeholder or unreadable file)?
3. **Cohesion over metric gaming**: Was any code split awkwardly or parked in an unrelated file just to satisfy `FILE_SIZE` or `funlen`? If so, either restore cohesion or use an explicit `// +ci:ignore` with a clear reason.
4. **Override audit**: Is every newly added `//nolint:` or `// +ci:ignore` genuinely warranted, or is it hiding a bug?
5. **Test isolation & signal**: Do new tests avoid touching live repo state, assert real behavior/error paths rather than pass-throughs, keep test bodies straight-line (split distinct behaviours or table-drive rather than `if`/`else`), and use `testify` (`assert`/`require`) rather than `t.Fatal*`/`t.Error*` (enforced by `forbidigo` in `.golangci.yml`)?
6. **Sibling-directory pattern alignment**: Before extending an existing package or test folder, did you inspect the parent directory to match the established layout (e.g., 1 package per `ci` subcommand, `tests/system/<binary>/`)?
7. **No "invisible copies" (helper reuse)**: Does the diff re-implement logic that already exists elsewhere in the repo (e.g., wire checks, file classifiers, AST walkers) instead of calling the shared helper?
