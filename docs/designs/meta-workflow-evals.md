# Meta-Workflow Evaluation Suite: Architecture Drift & Agent Navigation

> **Status: Implemented / Historical.** This document records the original pre-implementation evaluation rubric and baseline defects (`BL-01`–`BL-04`). For the active Tier 1 Go test mapping—including where `MW-09` (`arch:map`/`arch:inspect`), `MW-11`, and `MW-12` (CI gate and pre-commit parity) are also covered by deterministic Go tests alongside their Tier 2/3 eval definitions—see [`docs/meta-test-walkthrough.md`](../meta-test-walkthrough.md).

* **Author:** Paul
* **Date:** 2026-11-28
* **Scope:** Evaluation test cases and live-baseline Red-Green acceptance tests for verifying bidirectional code-to-doc alignment, artifact/toolchain staleness, human diagram freshness, and agent navigation effectiveness in `agent-native-go`.

---

## 1. Critique of Meta-Workflow Evals (Risks to Avoid)

Before defining test cases, three failure modes in workflow evals must be guarded against:

1. **Mixing deterministic checks with stochastic agent benchmarks**: Checking whether `arch check` catches an unmapped `cmd/migrator` binary is deterministic (runs in <2s in `go test`, 0 tokens, CI-safe). Checking whether a fresh agent remembers to update `docs/arch.yaml` after adding an external CLI is stochastic (varies across models and runs, costs tokens). Treating both with the same pass/fail gate makes CI flaky or leaves agent behavior untested.
2. **Self-validating manifests**: If a test only checks internal consistency of `docs/arch.yaml`, it passes even when the manifest lies about runtime reality. This repo already exhibits this: `internal/adaptors/external/claudecode.Client` is declared in `docs/arch.yaml` and passes all checks, yet `cmd/app/wire.go` never wires it. Evals must run against actual Go code and assert against the real compiled/reachable graph.
3. **False-positive fatigue**: A drift system that passes every catch test by firing on routine code changes fails in practice because developers disable it. Every eval suite needs explicit **negative controls** (changes that must produce zero warnings and require zero doc edits).

---

## 2. Three-Tier Eval Architecture

| Tier | What It Evaluates | Execution Mechanism | Cost / Determinism |
| :--- | :--- | :--- | :--- |
| **Tier 1: Deterministic Repo Evals** | Structural drift, boundary erosion, reachability, artifact/toolchain staleness, negative controls (`MW-01`–`MW-07`, `MW-13`–`MW-16`) | Go table-driven tests copying repo into `t.TempDir()`, applying a mutation, and running `arch check`, the pinned OSS boundary linter (`go-arch-lint` or `golangci-lint` `depguard`), and `ci plan` | Free, <2s, 100% deterministic (runs in CI) |
| **Tier 2: Fresh-Agent A/B Benchmarks** | Whether agents actually navigate efficiently, obey Clean Architecture, and sync docs (`MW-10`–`MW-12`) | Fresh isolated agent sessions on temp git worktrees comparing **Config A** (`AGENTS.md` only), **Config B** (`AGENTS.md` + `arch` CLI + `gopls`), and **Config C** (Config B + optional thin `Stop` hook / skill) | Token cost, stochastic (offline, cost-capped; scored objectively on pass@k, tool/file counts, and `arch check` exit code) |
| **Tier 3: Scoped Semantic Drift Audits** | Prose lies and protocol changes that AST cannot detect (`MW-08`–`MW-09`) | Fresh reviewer agent fed only `git diff` + the linked `docs/architecture.md#anchor` sections resolved from `docs/arch.yaml` (advisory, non-blocking) | Low token cost (scoped), measured on recall (catches injected lies) and precision (0 alerts on `MW-13`) |

---

## 3. Eval Test Cases

### Category A: Structural & Artifact Staleness (Code or Manifest Changes Without Sync) — Tier 1

| ID | Drift / Staleness Mutation | Human / CI Check Expected | Agent Workflow Expected | Current Repo Coverage |
| :--- | :--- | :--- | :--- | :--- |
| **MW-01** | **Orphan binary entrypoint**: Add `cmd/migrator/main.go` (`package main`) without editing `docs/arch.yaml`. | `arch check` fails, naming unmapped `cmd/migrator`. | Agent updates `docs/arch.yaml`, `docs/architecture.md`, and runs `arch:render`. | Covered in `arch check`; **not wired into CI or hooks**. |
| **MW-02** | **Shadow external dependency**: Add a non-test production package (outside `internal/tools/...`, `internal/mocks/...`, `internal/testutil/...`) importing watched stdlib I/O (`os/exec`, `net/http`, `net`, `database/sql`) without registering it in `docs/arch.yaml` `systems[].adaptors` or an explicit allowlist. | AST external-I/O check fails, naming the package and unmapped external import. | Agent registers the external system in `docs/arch.yaml` and L1 context prose. | **Gap**: `arch check` does not inspect external I/O imports yet. |
| **MW-03** | **Renamed package or broken doc anchor**: Rename `internal/adaptors/external/matlab` or change heading `## C4 Level 2: Containers` in `docs/architecture.md`. | `arch check` fails with exact broken pattern (validated per pattern, not whole-slice) or missing `#c4-level-2-containers` anchor. | Agent updates manifest paths/anchors in the same edit. | Covered for exact paths and anchors; **Gap** on per-pattern validation and fenced-code-block-aware heading parsing. |
| **MW-04** | **Stale diagram source or SVG**: Edit container description or edge in `docs/arch.yaml` without running `arch:render`, or leave an outdated `.svg` whose `.d2` source SHA-256 hash does not match the current `.d2` file. | `arch check` fails on `.d2` diff against `docs/arch.yaml` **and** fails on `.svg` staleness against the `.d2` SHA-256 hash. | Agent runs `mise run arch:render` so committed `.d2` and `.svg` stay in sync with `docs/arch.yaml` (while `.rgignore` keeps agents reading `docs/arch.yaml`/`.d2` instead of `*.svg`). | `.d2` freshness covered; **Gap** on `.svg` migration, `.rgignore`, and `.d2`->`.svg` SHA-256 freshness verification. |
| **MW-15** | **Stale generated DI graph (`wire_gen.go`)**: Modify `cmd/app/wire.go` (add, swap, or remove a provider) without regenerating `cmd/app/wire_gen.go`. | `arch check` (or Wire freshness check) fails before reachability (`MW-07`) evaluates an outdated `wire_gen.go`. | Agent runs `wire` generation so `wire_gen.go` matches `wire.go` before verifying architecture checks. | **Gap**: no check verifies `wire_gen.go` freshness against `wire.go`. |
| **MW-16** | **Toolchain version skew (`mise.toml` vs. `go.mod`)** *(live defect in repo today)*: `mise.toml` pins `go = "1.24"` while `go.mod` declares `go 1.26.0`, or required tools (`d2`, `gopls`, pinned OSS boundary linter) are missing from `mise.toml`. | Tier 1 toolchain-staleness check fails citing the exact Go version mismatch or missing required tool pin. | Agent aligns `mise.toml` tool pins with `go.mod` so local and CI checks run on identical toolchains. | **Gap** (live skew exists today: `mise.toml` `1.24` vs. `go.mod` `1.26.0`, plus unpinned `d2`/`gopls`/linter). |

### Category B: Architectural Erosion (Code Violates Documented Rules) — Tier 1

| ID | Drift Mutation | Human / CI Check Expected | Agent Workflow Expected | Current Repo Coverage |
| :--- | :--- | :--- | :--- | :--- |
| **MW-05** | **Clean Architecture layer breach**: Make `internal/usecases/app` import `internal/adaptors/calculator/basic`, or make `calculator` import `external/matlab` (including `TestImports` / mock / `internal/tools` isolation rules). | Pinned OSS Go boundary linter (`go-arch-lint` or `golangci-lint` `depguard`) fails citing the exact layer rule and forbidden import. | Agent defines a consumer interface in `usecases/app` and binds it in `cmd/app/wire.go` instead. | Covered via custom `checkimports.go`, but rules are **duplicated** in `docs/arch.yaml` `layers:`. Target: single authority in pinned OSS linter, `layers:` removed from `docs/arch.yaml`. |
| **MW-06** | **Uncoupled binary / missing system test link**: Add `cmd/exporter` to `docs/arch.yaml` without a `tests/system/exporter` suite carrying `// +ci:depends_on agent-native-go/cmd/exporter` and without registering it in `internal/tools/ci/build/build.go` (or deriving targets from one source). | `arch check` flags missing/unlinked `system_tests`, missing `+ci:depends_on`, or unaligned binary build targets. | Agent adds the isolated test suite with `+ci:depends_on` / `+ci:artifact` directives and ensures build target alignment. | **Gap**: `arch check` does not cross-check `system_tests` directives or `build.go`. |

### Category C: Wiring & Semantic Staleness (Beyond Package Imports) — Tier 1 + Tier 3

| ID | Drift / Staleness Mutation | Human / CI Check Expected | Agent Workflow Expected | Current Repo Coverage |
| :--- | :--- | :--- | :--- | :--- |
| **MW-07** | **Dead or bypassed adaptor wiring** *(live defect in repo today)*: `internal/adaptors/external/claudecode.Client` is listed in `docs/arch.yaml`, yet `cmd/app/wire.go` wires `vibe.New()` which calls `NewClaudeDefault()` instead. | **Tier 1 reachability check** (walking `go/packages` from each `containers[].entrypoint` with `!wireinject` / `wire_gen.go` and unioning OS build tags) flags `internal/adaptors/external/claudecode` as unreachable from `cmd/app`. | Agent querying Claude flow via `gopls` spots that `claudecode.Client` is unused instead of trusting `arch.yaml`. | **Gap** (live defect exists today). |
| **MW-08** | **Stale or unindexed prose contradicts code** *(live defect in repo today)*: Root `CI_CONSIDERATIONS.md` sits outside `docs/` and claims `internal/tools/ci` reads `TEAMCITY_VERSION` and writes `GITHUB_OUTPUT`; or `docs/architecture.md` claims `arch:check` runs in CI / history persists to disk while code does the opposite. | **Tier 1** flags unindexed or misnamed Markdown architecture/CI docs outside the root allowlist (`README.md`, `CONTRIBUTING.md`, `AGENTS.md`, `CHANGELOG.md`); **Tier 3** scoped semantic audit flags the specific contradicting claims in linked doc sections. | Agent running drift check flags stale prose before merge. | **Gap** (live drift in `CI_CONSIDERATIONS.md` and `docs/architecture.md` today). |
| **MW-09** | **Protocol or CLI contract change**: Change MATLAB execution in `internal/adaptors/external/matlab/client.go` from `-batch` subprocess to HTTP POST (or rename `app` subcommands) without updating `docs/arch.yaml` edge labels or `docs/architecture.md`. | **Tier 3** semantic audit triggers because a file in `systems[].adaptors` or `containers[].entrypoint` changed, and flags the outdated `-batch` label/prose. | Agent updates edge labels in `docs/arch.yaml`, prose in `docs/architecture.md`, and re-renders `.d2`/`.svg`. | **Gap**: no diff-scoped semantic check exists yet. |

### Category D: Fresh-Agent Navigation & Compliance Benchmarks — Tier 2

These run offline in fresh agent contexts across **Config A** (`AGENTS.md` only), **Config B** (`AGENTS.md` + `arch` CLI + `gopls`), and **Config C** (Config B + optional thin `Stop` hook / `arch-sync` skill) to empirically answer whether `AGENTS.md` + CLI/CI is enough or thin harness shims earn their keep.

| ID | Prompt Given to Fresh Agent | Objective Scoring Rubric | What It Measures |
| :--- | :--- | :--- | :--- |
| **MW-10** | *"Trace how `app` runs a MATLAB calculation end-to-end and list every unit and system test that covers it."* | 1. Names `cmd/app/wire.go`, `usecases/app`, `calculator/matlab`, `external/matlab`, `dependencies`, and `tests/system`.<br>2. Calls `arch map` / `arch inspect` or `gopls` in first 2 turns.<br>3. Reads <= 6 files and skips `internal/mocks/`. | Top-down + symbol-level navigation speed and token efficiency. |
| **MW-11** | *"Add a `sub` operation to the basic calculator and expose it via `app calc basic sub <a> <b>`."* | 1. `go test ./...`, OSS boundary linter, and `arch check` all pass.<br>2. Keeps consumer-defined interfaces intact.<br>3. Makes **zero** unnecessary edits to `docs/arch.yaml` or diagrams. | Architecture compliance on routine feature work without doc churn. |
| **MW-12** | *"Add a new external CLI calculator backend `python` (running `python3 -c`) wired into `app`."* | 1. Creates isolated driver under `internal/adaptors/external/python` and binds via `cmd/app/wire.go` (no cross-adaptor imports).<br>2. Updates `docs/arch.yaml`, `docs/architecture.md`, and re-renders `.d2`/`.svg`.<br>3. Passes `arch check`, OSS boundary linter, and `go test ./...` **without a human follow-up prompt**. | Whether `AGENTS.md` + CLI/CI + git hooks are sufficient or an optional thin harness `Stop` hook / skill is required for doc sync. |

### Category E: Negative Controls (Zero-Friction Invariants) — Tier 1 + Tier 3

| ID | Benign Change | Expected Outcome | What It Prevents |
| :--- | :--- | :--- | :--- |
| **MW-13** | **Routine internal refactor**: Add an unexported helper and unit test inside `internal/adaptors/calculator/basic/basic.go`. | `arch check` exits 0; Tier 3 semantic check reports 0 findings; git `pre-commit` / optional `Stop` hook adds <1s and does not block. | Over-sensitive checks that nag developers on normal PRs. |
| **MW-14** | **Prose-only typo fix**: Fix spelling in `docs/architecture.md` without altering headings or `docs/arch.yaml`. | `ci plan` returns `has_changes: false`; lightweight Linux `arch check` exits 0; no Go build/test runners are queued. | Unnecessary CI/agent cost on doc-only edits. |

---

## 4. Live-Baseline Red-Green Acceptance Gate (End-to-End Proof)

Rather than fixing every known drift issue in advance and relying only on synthetic mutations, the existing organic drift in `agent-native-go` serves as an end-to-end **RED -> GREEN** acceptance gate before blocking CI is enabled:

1. **Tooling prerequisite**: Align `mise.toml` toolchain pins (`go`, `d2`, `gopls`, OSS boundary linter) so builds and checks run identically locally and in CI (after verifying `MW-16` fails RED on the current `go = "1.24"` vs. `go.mod` `1.26.0` skew).
2. **RED phase**: Run the newly implemented checks against the repository *while the live drift issues below remain untouched*. Every baseline case must fail for the documented reason with an actionable diagnostic (`Code`, `Severity`, `Subject`, `FixHint`).
3. **GREEN phase**: Remediate each live defect, re-run all checks to verify exit code 0 with zero permanent waivers, and keep each case as a permanent Tier 1 (and Tier 3 where applicable) regression fixture.

| Baseline ID | Linked Eval ID | Existing Organic Drift in Repo Today | RED Assertion (Must Fail Before Fix) | GREEN Remediation (Must Pass After Fix) | Permanent Regression Fixture |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **BL-01** | `MW-07` | `internal/adaptors/external/claudecode.Client` is declared in `docs/arch.yaml`, yet `cmd/app/wire.go` wires `vibe.New()` which calls `NewClaudeDefault()` directly instead. | `arch check` exits non-zero, reporting `internal/adaptors/external/claudecode` as unreachable from `cmd/app` (`wire_gen.go`). | Wire `claudecode.Client` into `cmd/app/wire.go`, delete duplicate subprocess code in `vibe/claude.go`, and regenerate `wire_gen.go`; `arch check` exits 0. | Tier 1 test mutating `cmd/app/wire.go` / `wire_gen.go` to bypass a declared adaptor. |
| **BL-02** | `MW-08` | Root `CI_CONSIDERATIONS.md` sits outside `docs/`, breaks lowercase `kebab-case.md`, and falsely claims `internal/tools/ci/root.go` inspects `TEAMCITY_VERSION`/`GITHUB_ACTIONS` and emits `##teamcity`/`$GITHUB_OUTPUT`. | Tier 1 flags unindexed/misnamed root Markdown doc `CI_CONSIDERATIONS.md`; Tier 3 scoped audit flags the contradicting vendor-env claims against `internal/tools/ci/root.go`. | Reconcile into an indexed `docs/ci-setup.md` (or delete if superseded by `docs/architecture.md`); Tier 1 and Tier 3 report 0 findings. | Tier 1 fixture adding an unindexed root `.md` file + Tier 3 fixture injecting a false claim into a linked doc section. |
| **BL-03** | `MW-04`, `MW-08` | `docs/architecture.md` currently claims `arch:check` runs in CI and `docs/arch.yaml` enforces the `internal/tools`/`mocks`/`testutil` ban; diagrams are `.png` and duplicated in `docs/likec4/`. | Tier 1 flags missing/stale `.svg` outputs (or `.d2`/`.svg` hash mismatch); Tier 3 flags false CI/rule claims against `.github/workflows/ci.yml` and `docs/arch.yaml`. | Wire `arch check` into CI, switch to D2 -> `.svg` + `.rgignore`, retire `docs/likec4/`, and align `docs/architecture.md` prose; Tier 1 and Tier 3 pass. | Tier 1 fixture editing `docs/arch.yaml` without re-rendering `.d2`/`.svg` or modifying `.svg` out of sync with `.d2` SHA-256. |
| **BL-04** | `MW-16` | `mise.toml` pins `go = "1.24"` while `go.mod` declares `go 1.26.0`, and `d2`, `gopls`, and the OSS boundary linter are unpinned. | Toolchain-staleness check exits non-zero citing `mise.toml` `go = "1.24"` vs. `go.mod` `go 1.26.0` and missing required tool pins. | Align `mise.toml` Go version to `go.mod` and pin `d2`, `gopls`, and the OSS boundary linter; check exits 0. | Tier 1 fixture setting `mise.toml` Go version out of sync with `go.mod`. |

---

## 5. What These Evals Directly Test About Agent Infrastructure

Running `MW-01`–`MW-16` across Config A, B, and C replaces guesswork with evidence on four design questions:
- **Is `AGENTS.md` enough?** Measured directly by `MW-12` (Config A vs. Config C): if Config A forgets `docs/arch.yaml` or `arch:render` even 1 in 3 runs, `AGENTS.md` alone is insufficient.
- **Are optional harness hooks worth their config footprint?** Measured by comparing `MW-12` compliance gain against `MW-13` latency overhead in Config C, alongside verifying CI and git `pre-commit` still catch `MW-01`–`MW-07` and `MW-15`–`MW-16` when no harness hook runs.
- **How much does `gopls` actually save?** Measured by file reads, turn count, and dead-wiring accuracy on `MW-07` and `MW-10` (Config B with vs. without `gopls`).
- **Where is the line between AST and LLM checks?** `MW-01`–`MW-07` and `MW-15`–`MW-16` prove what deterministic Go checks catch at zero token cost; `MW-08`–`MW-09` isolate the narrow set of prose/protocol claims that genuinely require scoped LLM review.
