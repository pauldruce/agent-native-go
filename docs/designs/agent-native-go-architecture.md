# Agent-Native Go Architecture Maintenance, Verification & Navigation System

* **Author:** Paul
* **Date:** 2026-11-28

## Reviewer Status

| Reviewer | Status |
| --- | --- |
| `egm-design` | completed |
| `egm-codebase-details` | completed |
| `egm-zoom-out` | completed |
| `egm-comprehension` | completed |
| `egm-implementation-readiness` | completed |
| `egm-structural` | completed |
| `egm-inventive-catalyst` | completed |

---

## Overview

This concept defines how a Go repository maintains C4 Level 1 (System Context) and Level 2 (Containers) documentation, verifies bidirectional alignment between code and docs, and equips coding agents to navigate live Level 3/4 implementation details accurately. The target users are human maintainers (reviewing PRs and onboarding to the repo) and coding agents operating across multiple harnesses (such as Antigravity, Claude Code, Codex, and Cursor) plus CI.

The core thesis is **curate intent at L1/L2, derive implementation truth at L3/L4**: humans and a declarative manifest own slow-changing boundaries, actors, external systems, and rationale; a required, pinned `gopls` binary (`gopls mcp` where MCP is supported, `gopls` CLI otherwise, with `rg` strictly for non-Go files or broken-syntax states) owns live symbols, interface implementations, call graphs, and type diagnostics; deterministic CI checks catch structural and staleness drift; and empirical meta-workflow evals (`docs/designs/meta-workflow-evals.md`) determine which optional agent infrastructure (skills, lifecycle hooks, MCP, or scoped semantic review) earns its complexity.

---

## Analysis

All 7 Goldfish lenses independently audited the hypothesis against the live repository (`docs/arch.yaml`, `docs/architecture.md`, `docs/designs/meta-workflow-evals.md`, `AGENTS.md`, `internal/tools/ci/arch/arch.go`, `checkimports.go`, `cmd/app/wire.go`, `mise.toml`, `.github/workflows/ci.yml`). Their findings converge on four core contradictions and five concrete technical blockers.

### 1. Core Contradictions & Inventive Resolutions

#### Contradiction A: Static Manifest Bookkeeping vs. Live Compiler Truth
* **Conflict**: Keeping a human-curated C4 manifest (`docs/arch.yaml`) drifts from runtime reality (`MW-07`: `internal/adaptors/external/claudecode.Client` passes every check today despite never being wired in `cmd/app/wire.go`), while expanding `internal/tools/ci/arch/arch.go` (already 1,054 lines) duplicates `gopls` and breaks on build tags (`wireinject`, OS-tagged files), `go.work`, and root `package main`.
* **Resolution (Extraction + Segmentation)**:
  1. Strip compiler-derivable facts out of `docs/arch.yaml` and `arch.go`. Keep `docs/arch.yaml` focused on human intent, doc anchors, and non-Go edges (subprocess CLIs, `tests/system` directives, build outputs).
  2. Delete custom syntax-only symbol scraping (`inspectDirSymbols` in `arch.go`) and drop `go doc` fallback paths. Pin `gopls` as a required tool in `mise.toml` (`gopls mcp` where supported, `gopls` CLI otherwise; `rg` only for non-Go files and mid-refactor syntax errors) so agents have one unambiguous L3/L4 code-navigation path.
  3. Replace build-tag-blind `shared.LoadModulePackagesAST` in `arch check` with `golang.org/x/tools/go/packages` (already in `go.mod`) or `go list` / `goda` / `deadcode` so entrypoint reachability (`MW-07`) honors `//go:build !wireinject` and `go.work`, paired with a `wire_gen.go` staleness check (`MW-15`).
* **Secondary Trade-offs**: Requires `wire_gen.go` to stay fresh relative to `wire.go` (`MW-15`) before reachability runs; OS-specific reachability must union `linux`/`darwin`/`windows` tags to avoid false dead-code alerts on Linux CI.

#### Contradiction B: Multi-View Human Readability vs. Single Source of Truth
* **Conflict**: The repo currently maintains **three** diagram toolchains (D2-from-YAML, LikeC4 in `docs/likec4/`, and Mermaid/mmdc in `mise.toml`), **three** copies of layer rules (`checkimports.go` with 14 rules + `TestImports`, `docs/arch.yaml` with 5 rules + `Imports` only, and prose in `docs/architecture.md`), **four** hardcoded binary lists (`docs/arch.yaml`, `build.go`, `plan.go`, `.github/workflows/ci.yml`), and an unindexed stale `CI_CONSIDERATIONS.md`. Drift already exists across all four.
* **Resolution (Single Authority + Generated Projections)**:
  1. Adopt one pinned OSS Go architecture linter (`go-arch-lint` or `golangci-lint` `depguard`) for package-level boundary rules (`MW-05`), drop `layers:` from `docs/arch.yaml`, and retire custom `internal/tools/ci/checkimports/`.
  2. Standardize on **D2 -> committed `.svg`** as the single diagram toolchain (retiring `docs/likec4/` and unused `mermaid-cli`, and pinning `d2` in `mise.toml`).
  3. Solve cross-OS raster non-determinism and agent SVG noise (`MW-04`): verify `.svg` freshness against the `.d2` source SHA-256 hash, and exclude `*.svg` in `.rgignore` so agents read `docs/arch.yaml` and `.d2` instead of verbose SVG XML/base64 font payloads.
  4. Derive compiled binaries in `build.go` and `plan.go` from either `cmd/*` discovery or `docs/arch.yaml` (`role: runtime`) so `MW-06` drift is eliminated by construction.
* **Secondary Trade-offs**: Adopting a third-party boundary linter adds a pinned tool dependency and requires verifying all 14 existing import/test/mock invariants migrate cleanly; SVG text metrics can vary slightly across viewers compared to raster PNGs.

#### Contradiction C: Harness-Agnostic Portability vs. Active Agent Compliance
* **Conflict**: The repo mandates 100% vendor-neutrality (`AGENTS.md`), yet passive `AGENTS.md` instructions fail when agent context grows long (`MW-12`). Conversely, harness-specific `Stop` hooks (`.agents/hooks.json`), skills, and custom MCP servers lock enforcement to one agent harness, inject 1.5k–4k schema tokens per turn (for MCP), risk infinite retry loops on pre-existing drift or missing `d2`, and violate `MW-13`'s `<1s` budget if running `go run` per turn.
* **Resolution (Inversion + Blessing in Disguise + Thin Shim)**:
  1. Keep 100% of logic in the vendor-neutral `internal/tools/ci` CLI with structured diagnostics (`--json`, `Code`, `Severity`, `Subject`, `FixHint` containing the exact command/file edit—never raw eval IDs like `MW-01`).
  2. Put primary enforcement in universal surfaces every harness and human hits: CLI/CI (independent lightweight `arch-check` step), standard `mise` verification commands, and git hooks (`pre-commit`) where appropriate.
  3. Treat any harness-specific agent hook (`.agents/hooks.json` `Stop` hook, Claude Code hooks) or skill (`.agents/skills/arch-sync/SKILL.md`) strictly as an optional, easily added 3-line shim over `arch check`—diff-gated (skips when no Go/doc files changed), capped at 1 retry (`continuationActive` check), and never duplicating rules in prompt prose.
  4. Use `MW-10`–`MW-12` as an **offline one-time experiment** (with an explicit token/cost cap) to verify whether `AGENTS.md` + `arch` CLI + `gopls` + git hooks already hit target compliance or where optional thin agent hooks earn their footprint.
* **Secondary Trade-offs**: Without harness hooks, an agent may not notice doc drift until it runs `mise run check`, commits, or opens a PR; optional harness shims add small harness-specific config files if enabled.

#### Contradiction D: Strict Drift Detection vs. Zero Friction on Routine PRs
* **Conflict**: Adding `docs/` to `ci plan`'s `filterCodeFiles()` would catch broken doc anchors (`MW-03`) and stale diagrams (`MW-04`) in CI, but would violate `MW-14` by triggering Go build/test runners on typo fixes. Meanwhile, naive AST scanning for external I/O (`MW-02`) false-positives on `cobra`, `yaml.v3`, `internal/tools/ci`, and tests, and Tier 3 LLM semantic audits (`MW-08`/`MW-09`) are non-deterministic and noisy if run on every PR.
* **Resolution (Dynamics + Segmentation)**:
  1. Keep `ci plan`'s `has_changes` scoped to Go code, and run `arch check` as a separate sub-second Linux step inside the `plan` stage (or lightweight job triggered on `docs/**` + `**/*.go` + `go.mod`). Both `MW-03`/`MW-04` and `MW-14` pass simultaneously.
  2. Scope `MW-02` strictly to non-test production packages outside `internal/tools/...`, `internal/mocks/...`, and `internal/testutil/...`, watching an explicit list of stdlib I/O packages (`os/exec`, `net/http`, `net`, `database/sql`) plus an explicit waiver/allowlist in `docs/arch.yaml`—do not flag arbitrary third-party utility libraries.
  3. Keep Tier 3 semantic drift audits strictly **advisory (non-blocking)** and trigger them only when `git diff` modifies a boundary surface (`containers[].entrypoint`, `systems[].adaptors`, or a doc referenced in `docs/arch.yaml`), passing only the diff and the specific linked doc section.
* **Secondary Trade-offs**: Boundary-gated semantic audits will miss behavioral contradictions introduced inside non-boundary internal packages unless an external I/O import changes; explicit I/O allowlists need periodic grooming as new libraries are added.

### 2. Concrete Implementation Defects Found in Current Codebase
1. **`arch.go` correctness bugs**:
   - Markdown heading parser (`verifyDocRef`, `extractDocSection`) ignores fenced code blocks—any `# comment` inside a bash/YAML block truncates `arch inspect` excerpts.
   - `Check()` validates `len(matched) > 0` across whole `packages`/`adaptors` slices instead of per pattern, silently passing when 1 of 2 adaptors is deleted (`MW-03`).
   - `Check()` never validates `uses[].target` referential integrity, `containers[].system_tests` existence, or `+ci:depends_on` directives (`MW-06`).
   - `LoadManifest` omits `KnownFields(true)`, so typos in `docs/arch.yaml` (e.g., `adaptor:` instead of `adaptors:`) are silently ignored.
   - `Inspect()` has no output budget/limit (token explosion on 300–1,000 package repos), stops after the first container match on shared packages (`internal/entities` hides `worker`), and swallows `extractDocSection` errors.
   - `relImportPath` breaks on root-level `package main`, and `findModuleRoot`/`go.mod` parsing are copy-pasted across 4 CI packages.
2. **Existing live drift to use as RED->GREEN acceptance tests (`BL-01`–`BL-04` in `docs/designs/meta-workflow-evals.md`)**:
   - `internal/adaptors/external/claudecode.Client` is dead code relative to `cmd/app/wire.go` (`vibe.New()` calls `NewClaudeDefault()` directly) (`BL-01` / `MW-07`).
   - `CI_CONSIDERATIONS.md` contradicts vendor-neutral `internal/tools/ci` and violates lowercase `kebab-case.md` naming (`BL-02` / `MW-08`).
   - `docs/architecture.md` currently claims `arch:check` runs in CI and that `docs/arch.yaml` enforces the `internal/tools`/`mocks`/`testutil` ban—neither is true yet; diagrams are `.png` and duplicated in `docs/likec4/` (`BL-03` / `MW-04`, `MW-08`).
   - `mise.toml` pins `go = "1.24"` while `go.mod` declares `go 1.26.0`; `d2`, `gopls`, and the OSS boundary linter are unpinned (`BL-04` / `MW-16`).
   - CLI docs conflict (`mise run arch:inspect` in `docs/architecture.md` vs `go run ./internal/tools/ci arch inspect` in `AGENTS.md`).

### 3. Ideal Final Result (IFR)
`docs/arch.yaml` holds only human intent, doc anchors, and non-Go links—zero compiler-derivable symbol lists and zero duplicated Go boundary rules. A pinned OSS Go architecture linter owns package import boundaries. Diagrams (D2 -> `.svg`), reachability checks, and build targets stay aligned to that single source of truth. A required, pinned `gopls` binary (`gopls mcp` where available, `gopls` CLI otherwise) handles all live L3/L4 Go navigation. Fast (<100ms), structured, self-guiding `arch check` runs in CI on both code and doc PRs without waking Go test runners on prose typos. Any agent in any harness stays synchronized using standard CLI/CI and git-hook loops, with optional thin harness shims justified strictly by offline A/B eval data.

---

## Goals vs. Non-Goals

### In-Scope Goals
* Define one canonical source of truth for C4 L1/L2 topology, doc ownership, and non-Go links across arbitrary Go repo layouts, paired with one pinned OSS boundary linter for Go package rules (supporting Clean Architecture as a first-class preset).
* Define the exact division of labor between repo tooling (`arch`, pinned OSS boundary linter, `go/packages`, `goda`/`deadcode`) and `gopls` (LSP / `gopls mcp`) for live L3/L4 navigation.
* Specify deterministic CI verification (`MW-01`–`MW-07`, `MW-13`–`MW-16`) including CI wiring that catches doc and artifact staleness without violating `MW-14`.
* Define the agent integration stack (`AGENTS.md`, CLI/CI + git hooks, optional thin skills/lifecycle hooks, and optional MCP) and the empirical evaluation plan (`MW-10`–`MW-12`) to justify optional layers.
* Establish a Red-Green rollout sequence proving the new checks catch existing live repo drift (`BL-01`–`BL-04`) before remediating and enabling blocking CI checks.

### Out-of-Scope Non-Goals
* Building a custom L3/L4 code intelligence server or duplicating `gopls` symbol/type indexing inside `internal/tools/ci`.
* Maintaining a custom Go import-rule matcher once the pinned OSS boundary linter is in place.
* Maintaining multiple competing C4 diagram toolchains simultaneously (D2 + LikeC4 + Mermaid).
* Blocking CI merges on non-deterministic Tier 3 LLM semantic drift checks.
* Building permanent CI infrastructure for Tier 2 multi-agent A/B benchmarks (kept as an offline, cost-capped experiment).
* Supporting non-Go languages in the initial verifier implementation.

---

## Alternatives Weighed

1. **`AGENTS.md` + Inline Mermaid Only (Delete `docs/arch.yaml`, D2, and `internal/tools/ci/arch`)**
   * *Proposed by `egm-zoom-out`*: Replace `arch.go`, `docs/arch.yaml`, and D2 artifacts with a ~60-line `docs/architecture.md` containing inline Mermaid C4 blocks, existing `checkimports` (or `go-arch-lint`), `cmd/*` auto-discovery in `build.go`, and `golang.org/x/tools/cmd/deadcode`.
   * *Rejected by author*: Gives up deterministic CI verification of L1/L2 doc anchors, unmapped binaries/external systems, generated diagrams, and machine-readable doc-to-package routing needed for a reusable layout-agnostic agent-native Go project template.

2. **LikeC4 as Primary C4 Model & Renderer (`docs/likec4/`)**
   * *Rejected by author*: Provides interactive L1/L2/L3 drill-down UI and sequence diagrams, but introduces a Node/TS + Vite + Playwright Chromium toolchain (already exhibited a stale `.vite/deps` hang and 104 MB browser download during PNG export), duplicates `docs/arch.yaml`, and hardcodes static L3/L4 links that conflict with live `gopls` navigation. Retire `docs/likec4/` from active maintenance.

3. **D2 -> Committed PNG vs. Generated Inline Mermaid vs. D2 -> Committed SVG**
   * *Published benchmark evidence*: Recent VLM benchmarks (SADU: 70.18% top VLM accuracy on architecture diagrams, 17.77% on smaller models due to edge/connector tracking errors; TextFlow on FlowVQA: 82.74%–88.23% accuracy via structured graph syntax vs. raw pixels) show agents reason far more accurately over explicit text syntax (`docs/arch.yaml`, `.d2`) than raster images.
   * *D2 -> PNG (byte diff or hash metadata)*: **Rejected by author** — Adds binary git diffs, merge conflicts, and headless rasterizer overhead while offering no relationship-comprehension advantage over `.d2`/`arch.yaml`.
   * *Generated inline Mermaid*: **Rejected by author** — Weaker auto-layout than D2's ELK engine on larger diagrams for human readers.
   * *Selected: D2 -> committed `.svg` (with `.rgignore` excluding `*.svg`)*: Preserves ELK layout quality for humans, native GitHub/GitLab display, and text diffs, while `.rgignore` and `AGENTS.md` keep agents reading `docs/arch.yaml` / `.d2` instead of verbose SVG XML/base64 font blocks. Retire unused `mermaid-cli` from `mise.toml`.

4. **Custom `arch` MCP Server vs. CLI-First + `gopls mcp`**
   * *Custom `arch` MCP*: Adds 1.5k–4k tokens of tool schemas to every turn across sessions and locks into MCP-capable harnesses.
   * *CLI-First + optional `gopls mcp`*: Keeps `arch` zero-overhead and universal across all harnesses and CI; only add a thin MCP wrapper if Tier 2 evals prove shell invocation underperforms.

5. **Harness-Specific `Stop` Hooks as Primary Enforcement vs. CLI/CI + Git Hooks + Optional Thin Agent Hooks**
   * *Hooks as primary*: **Rejected by author** — Breaks vendor-neutrality, disappears in unsupported harnesses and CI, and risks retry loops on pre-existing drift.
   * *Selected: CLI/CI primary + git hooks where useful + optional thin agent hooks*: All rules and diagnostics live in the vendor-neutral CLI (`mise` / CI) and optional git hooks (`pre-commit`). Harness-specific agent hooks (e.g., `.agents/hooks.json` `Stop` hook, Claude Code hooks) and skills are strictly optional, zero-logic 3-line shims that call the same CLI—added only where eval data (`MW-12`) or team harness choice warrants them.

6. **Dual-Path `gopls` + `go doc` / Custom AST Symbol Scraping Fallback**
   * *Rejected by author*: Maintaining a `go doc` fallback and custom `inspectDirSymbols` AST scraping creates an ambiguous navigation matrix and duplicates type-checked semantics `gopls` already provides. Pinning `gopls` in `mise.toml` (using `gopls mcp` when available and `gopls` CLI otherwise, with `rg` strictly for non-Go files and broken-syntax edits) removes that overlap.

7. **Custom Import-Boundary Matcher (`docs/arch.yaml` `layers:` or Hardcoded `checkimports.go`)**
   * *Rejected by author*: Maintaining a custom Go import-rule matcher (whether driven by `docs/arch.yaml` or hardcoded in `internal/tools/ci/checkimports/checkimports.go`) duplicates mature OSS Go architecture linters (`go-arch-lint` or `golangci-lint` `depguard`) that provide fail-closed rules, community maintenance, and IDE support. Drop `layers:` from `docs/arch.yaml` and retire custom `checkimports.go` in favor of a pinned OSS linter (specific choice between `go-arch-lint` vs. `golangci-lint` `depguard` to be finalized in `/egm-draft`, ensuring `docs/arch.yaml` stays cleanly scoped to C4 L1/L2, doc anchors, non-Go links, reachability, and D2/SVG freshness).

---

## Key Decisions & Staging for Next Steps

### Resolved Decisions
* **L3/L4 Go Navigation Policy**: `gopls` is a required tool pinned in `mise.toml` (`gopls mcp` where supported, `gopls` CLI otherwise; `rg` only for non-Go files or mid-refactor broken syntax). Custom AST symbol scraping (`inspectDirSymbols`) and `go doc` fallback paths are dropped.
* **Scope Altitude**: Keep `docs/arch.yaml` + a slimmed-down `internal/tools/ci/arch` CLI (~250–400 lines) backed by `go/packages` + `deadcode`/`goda` for layout-agnostic C4 L1/L2 verification, doc routing, non-Go links, and diagram generation.
* **Single Diagram Format**: Standardize on **D2 -> committed `.svg`** (with `.d2` SHA-256 freshness verification and `.rgignore` excluding `*.svg` so agents read `docs/arch.yaml` / `.d2` instead of SVG XML). Pin `d2` in `mise.toml`; retire `docs/likec4/` and unused `mermaid-cli`. Research recorded in `docs/research/diagram-formats-for-agents.md`.
* **Single Boundary Rule Authority**: Adopt an OSS Go architecture linter (`go-arch-lint` or `golangci-lint` `depguard`) pinned in `mise.toml`, drop `layers:` from `docs/arch.yaml`, and retire custom `internal/tools/ci/checkimports/`. Research recorded in `docs/research/go-architecture-linters.md`.
* **Target Agent Harnesses & Enforcement Layer**: CLI/CI is the primary universal enforcement layer, supplemented by git hooks (`pre-commit`) where appropriate. Harness-specific agent hooks (`.agents/hooks.json`, Claude Code hooks) and skills are strictly optional, easily added zero-logic shims over the same CLI—never the sole source of rules.
* **Rollout & Verification Sequence (Red-Green Proof on Live Defects)**:
  1. Verify `BL-04` (`MW-16`) catches the current `mise.toml` (`1.24`) vs. `go.mod` (`1.26.0`) skew, then align `mise.toml` toolchain pins (`go`, `d2`, `gopls`, OSS linter) so local and CI runs are reproducible.
  2. Intentionally leave the remaining live drift defects (`BL-01`: `claudecode.Client` unwired in `cmd/app/wire.go`; `BL-02`: stale `CI_CONSIDERATIONS.md`; `BL-03`: stale `docs/architecture.md` CI/rule claims and `.png`/LikeC4 artifacts) intact while implementing `arch check` and scoped drift checks, then run the system against them as live **RED** acceptance tests.
  3. Remediate all defects (**GREEN**), capture them as permanent Tier 1/Tier 3 regression fixtures (`MW-04`, `MW-07`, `MW-08`, `MW-15`, `MW-16`), and enable blocking CI enforcement with zero permanent waivers.

### Remaining Technical Detail for `/egm-draft`
* Pick the exact OSS boundary linter (`go-arch-lint` vs. `golangci-lint` `depguard`) and verify all 14 existing import/test/mock invariants migrate cleanly.
