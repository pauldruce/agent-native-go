# ADR: Agent Harness Guards, Overrides & Review Nomination

- **Status**: Accepted
- **Date**: 2026-12-02

## Context

Three findings from `flash_lite` evals (`MW-11`, `MW-12`) and our own self-review shaped this design:

1. **Generated mocks & untested adaptors**: Agents occasionally hand-edited `mockery_mocks_test.go` or omitted unit tests for new adaptors (`internal/adaptors/external/agy`).
2. **Goodhart's Law on mechanical limits**: Rigid line/size limits without escape hatches pushed code into awkward locations (e.g., tucking non-graph checks into `graph.go` to stay under `check.go`'s 600-line cap).
3. **Author sunk-cost bias**: Deterministic linters catch syntax/topology/freshness bugs, but only a fresh-context diff review catches over-decomposition, redundant maps, or silent fail-open logic (such as `strings.ReplaceAll` silently doing nothing if `.mockery.yml` changes).

## Decisions

1. **Two-layer harness**:
   - **Deterministic gates** (`arch:check`, `lint`, `deadcode`, `wire:check`, `mocks:check`, `go test`) enforce hard invariants cheaply on every turn.
   - **Editorial review** ([`docs/review-rubric.md`](./review-rubric.md)) governs taste, deletion, fail-closed edge cases, and cohesion.
2. **Explicit override directives with mandatory reasons**:
   - Tighten `nolintlint` in [`.golangci.yml`](../.golangci.yml) (`require-specific: true`, `require-explanation: true`).
   - Support `// +ci:ignore <CODE> // <reason>` in [`internal/tools/ci/arch/hygiene.go`](../internal/tools/ci/arch/hygiene.go) **only** for soft heuristics (`FILE_SIZE`, `MISSING_TESTS`); hard invariants emit `INVALID_IGNORE`.
3. **Scoped, one-shot review nomination in `stophook`**:
   - [`internal/tools/ci/stophook/stophook.go`](../internal/tools/ci/stophook/stophook.go) scopes `CheckMocks` to `.mockery.yml` and `internal/**/*.go`.
   - Once all deterministic checks pass, `stophook` nominates an editorial review **at most once per diff hash** (`.private/stophook-reviewed.sha`) when any trigger fires:
     - New `//nolint` or `+ci:ignore` directive in added lines
     - Harness/policy edits (`.golangci.yml`, `docs/arch.yaml`, `internal/tools/ci/`, `.agents/`)
     - Large diff (`> 100` non-generated added lines)

## Quick Cheat Sheet

| Need | Command / Syntax |
| :--- | :--- |
| Verify mocks match `.mockery.yml` | `mise run mocks:check` |
| Regenerate mocks | `mise run mocks:generate` |
| Suppress Go linter | `//nolint:<linter> // <reason>` |
| Suppress soft arch rule | `// +ci:ignore FILE_SIZE // <reason>` or `// +ci:ignore MISSING_TESTS // <reason>` |
| Editorial review checklist | [`docs/review-rubric.md`](./review-rubric.md) |

## Evaluation Plan (Measuring Value vs. Token/Time Cost)

To ensure these guards add net value rather than token/latency drag, run an A/B eval against the same task suite (`MW-11`, `MW-12`, plus a small 1-file edit):

1. **Control vs. Treatment**:
   - **Control**: `stophook` with deterministic checks only (no review nomination).
   - **Treatment**: Full `stophook` (scoped `CheckMocks` + one-shot review nomination + `review-rubric.md`).
   - Run 3 trials per task on `flash_lite` (and 1–2 on a frontier model) using `internal/tools/ci/stophook` + transcript logs.
2. **Metrics to record per run**:
   - **Gate pass rate**: % of runs passing `lint`, `arch:check`, `wire:check`, `mocks:check`, `go test ./...` on handoff.
   - **Latency & token overhead**: total tokens, wall-clock duration, and number of stop-hook turns (`ExecutionNum`).
   - **Editorial signal**: count of lines deleted/simplified and real bugs caught during nominated reviews vs. false-positive no-op reviews.
3. **Decision criteria**:
   - **Keep as-is** if review nomination fires on `<= 25%` of small tasks, adds `< 15%` median token/time overhead on nominated tasks, and catches at least 1 real simplification/bug per ~3 nominated runs.
   - **Tune thresholds** if `> 100` added lines triggers too often on boilerplate tests (e.g., raise to `150` or exclude `*_test.go`).
   - **Drop nomination** if nominated reviews consistently produce zero diff reductions while adding `> 25%` token overhead.

## Production Engineering Sources

Patterns adopted here align with published practices from large-scale engineering teams running autonomous coding agents (beyond frontier AI lab blogs):

- **Stripe (*Minions*)**: Interleave deterministic checkpoints (linters, type checks, CI gates) between agentic turns to save tokens and prevent style invention; use directory-scoped rule files (e.g. [`internal/tools/ci/AGENTS.md`](../internal/tools/ci/AGENTS.md)) rather than giant global prompts.
- **Google (*Tricorder* & *Cider*)**: Surface low-false-positive, actionable diagnostics with inline remediation hints (`fix: ...`) at review/hook time, paired with live code-graph indexing (`gopls`, `arch:inspect`).
- **Uber (*uReview*) & Shopify (*River*)**: Catch "invisible copies" (tidy-looking local code that duplicates existing monorepo helpers) and semantic drift via fresh-context architectural review rather than brittle copy-paste linters.

## Sources & References

- Architecture & C4 guide: [`docs/architecture.md`](./architecture.md)
- Agentic workflow overview: [`docs/agentic-workflow-overview.md`](./agentic-workflow-overview.md)
- Meta-workflow evals design: [`docs/designs/meta-workflow-evals.md`](./designs/meta-workflow-evals.md)
- Go architecture linters research: [`docs/research/go-architecture-linters.md`](./research/go-architecture-linters.md)
