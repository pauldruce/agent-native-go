# Agent-Native Go Architecture Maintenance, Verification & Navigation System

> **Status: Implemented / Historical.** This design document captures the architecture and rollout plan as designed on 2026-11-28. The system has been implemented; see [`docs/architecture.md`](../architecture.md), [`docs/arch.yaml`](../arch.yaml), and [`docs/meta-test-walkthrough.md`](../meta-test-walkthrough.md) for current live behavior.

*   **Author**: Paul
*   **Status**: Approved
*   **Date**: 2026-11-28

---

## Overview

This design defines how `agent-native-go` (and Go repositories built from it) maintains C4 Level 1 (System Context) and Level 2 (Containers) architecture documentation, verifies bidirectional alignment between code and docs, and equips coding agents to navigate live Level 3 and Level 4 implementation details.

### Existing Repository & Evaluation Context

*   **Binaries & CLI**: `agent-native-go` ships two Go binaries—`cmd/app` (a multi-mode calculator with in-memory history and staged self-updater wired via Google Wire) and `cmd/worker` (a minimal batch CLI)—plus a vendor-neutral CI CLI at `internal/tools/ci` wrapped by `mise` tasks (e.g., `mise run arch:check`). `mise.toml` also includes a `deps:graph` task that renders dependency graphs with `mermaid-cli` (`mmdc`).
*   **CI Pipeline**: The pipeline runs five stages: `plan` (diff analysis emitting `has_changes`), conditional OS `pre-build-*` (linting, `check:api` `apidiff` on `pkg/`, and affected unit tests), `build-binaries` (Linux cross-compilation for `linux/amd64`, `darwin/arm64`, `darwin/amd64`, and `windows/amd64`), conditional OS `post-build-*` (fidelity system tests linked to binaries via `+ci:depends_on` and `+ci:artifact` source comments), and `ci-gate`.
*   **Division of architectural truth**:
    *   **Curated intent at L1/L2**: Human maintainers and a compact declarative manifest (`docs/arch.yaml`) define slow-changing boundaries, actors, external systems, documentation anchors, and rationale.
    *   **Derived truth at L3/L4**: The Go toolchain, a pinned `gopls` language server, and a pinned open-source Go boundary linter (`golangci-lint` v2 `depguard`) provide live package membership, symbols, call graphs, reachability, and import boundaries.
*   **L3/L4 Go navigation policy**: `gopls` is a required tool pinned in `mise.toml` (`gopls mcp` where MCP is supported, `gopls` CLI otherwise); `rg` is used only for non-Go files or mid-refactor broken-syntax states, with no `go doc` fallback or custom AST symbol scraping.
*   **Enforcement & evaluation taxonomy**: Enforcement lives primarily in vendor-neutral CLI and CI checks, supplemented by opt-in local `pre-commit` git hooks, with harness-specific agent hooks and skills kept as optional wrapper shims. All evaluation cases (`MW-01`–`MW-16`) and live baseline defects (`BL-01`–`BL-04`) are defined in [`meta-workflow-evals.md`](./meta-workflow-evals.md):
    *   **Tier 1**: Deterministic Go `t.TempDir()` mutation tests running in CI (`MW-01`–`MW-07`, `MW-08` structural filename/allowlist checks, `MW-13`–`MW-16`).
    *   **Tier 2**: Offline, cost-capped fresh-agent A/B benchmarks (`MW-10` end-to-end flow tracing, `MW-11` routine feature addition without doc churn, `MW-12` adding a new external CLI backend with doc/diagram sync).
    *   **Tier 3**: Advisory diff-scoped semantic prose audits (`MW-08` prose contradictions, `MW-09` protocol/CLI contract changes).

## The Problem

Architecture documentation in Go repositories drifts over time as structural changes land, and `agent-native-go` exhibits concrete examples of that drift today:

1.  **Declared architecture diverges from live runtime wiring**: `docs/arch.yaml` lists package `internal/adaptors/external/claudecode` and passes every current check, yet `cmd/app/wire.go` never wires `claudecode.Client` (`vibe.New()` calls `NewClaudeDefault()` directly). Broad manual `packages[]` globs also misattribute unwired packages to `app`.
2.  **Unindexed and contradictory prose accumulates**: Root `CI_CONSIDERATIONS.md` sits outside `docs/`, breaks lowercase `kebab-case.md` naming, and claims `internal/tools/ci/root.go` inspects `TEAMCITY_VERSION`/`GITHUB_ACTIONS`, emits `##teamcity`/`$GITHUB_OUTPUT`, and uses `dorny/paths-filter`—contradicting the vendor-neutral CLI and `plan`-based workflows. `docs/architecture.md` also claims `mise run arch:check` runs in CI and enforces `internal/tools`/`mocks`/`testutil` bans that are not wired yet.
3.  **Multiple overlapping sources of truth drift apart**: The repository carries three diagram toolchains (D2-to-PNG, LikeC4 in `docs/likec4/`, and `mermaid-cli` in `mise.toml` used only by `deps:graph`), three copies of layer rules (`internal/tools/ci/checkimports/checkimports.go` with 14 rules including `TestImports`, `docs/arch.yaml` `layers:` with 5 rules covering `Imports` only, and prose in `docs/architecture.md`), and four independent hardcoded lists of compiled binaries (`docs/arch.yaml`, `build.go`, `plan.go`, `.github/workflows/ci.yml` / `.gitlab-ci.yml`).
4.  **Artifact and toolchain staleness go undetected**: `mise.toml` duplicates Go's version with a stale pin (`go = "1.24"` while `go.mod` declares `go 1.26.0`), and `d2`, `gopls`, and a boundary linter are unpinned. Byte-for-byte PNG verification fails across macOS and Linux due to rasterizer and font differences, and no check verifies `cmd/app/wire_gen.go` freshness against `wire.go`.
5.  **Custom AST tooling duplicates `gopls` while missing compiler semantics**: `internal/tools/ci/arch/arch.go` (1,054 lines) scrapes symbols syntactically and uses build-tag-blind AST loading that merges `wire.go` and `wire_gen.go`, breaks on fenced code blocks in Markdown, ignores unknown YAML keys, and masks partial pattern renames.
6.  **Passive agent instructions risk drift across harnesses**: Passive `AGENTS.md` instructions risk missed doc/diagram updates in long sessions (`MW-12` measures this gap), while locking rules into harness-specific hooks or custom MCP servers breaks vendor-neutrality, adds ~1.5k–4k schema tokens per turn, and disappears in CI.
7.  **CI verification risks slowing down doc-only PRs or failing open**: Architecture verification is not wired into CI today; adding `docs/` to `ci plan`'s code filter would trigger Go build/test runners on spelling fixes (`MW-14`); `affected.go` and `plan.go` currently bypass linting/tests on `.golangci.yml`, `mise.toml`, and `internal/tools/...` edits; and current `ci-gate` jobs exit `0` if `plan` fails before emitting outputs.

## Goals

*   **Single L1/L2 source of truth with derived package membership**: Keep `docs/arch.yaml` scoped to C4 L1/L2 intent, doc anchors, and non-Go links so container package membership is derived live from each container's entrypoint import graph rather than maintained manually.
*   **Single fail-closed Go boundary authority**: Replace custom import-checking code and duplicated manifest layer rules with a pinned open-source Go boundary linter covering every production layer, test file, leaf package, mock package, and unregistered internal subtree (`MW-05`).
*   **Single deterministic diagram format**: Standardize on D2-rendered SVGs with machine-verified freshness against `.d2` sources and the pinned `d2` version, hidden from agent text search and collapsed in PR diffs (`MW-04`), while retiring LikeC4 and `mermaid-cli`.
*   **Live compiler-backed L3/L4 navigation and reachability**: Standardize L3/L4 navigation on pinned `gopls`, delete custom AST symbol scraping, verify entrypoint reachability using compiler build-tag rules across compiled targets (`MW-07`), and verify generated Wire code stays in sync with injectors (`MW-15`).
*   **Single Go version authority and lean CI tool setup**: Eliminate Go-version duplication between `mise.toml` and `go.mod` (`MW-16`), pin developer/CI tools to exact versions, and skip installing dev-only tools on CI runners that do not need them.
*   **Fast, fail-closed CI and local enforcement**: Wire architecture verification into CI with zero extra VM allocation, ensure `ci-gate` fails closed if planning or architecture checks fail, skip Go test runners on doc-only PRs on GitHub Actions (`MW-14`), and ensure config, linter, and CI-tool changes always run verification (`MW-13`).
*   **Harness-agnostic agent integration backed by evals**: Keep verification and structured fix hints inside the vendor-neutral CLI; treat harness-specific hooks and skills as optional wrapper shims evaluated via offline Tier 2 A/B benchmarks (`MW-10`–`MW-12`).
*   **End-to-end Red-Green proof on live repo drift**: Verify checks fail **RED** on all four existing repo defects (`BL-01`–`BL-04` in [`meta-workflow-evals.md`](./meta-workflow-evals.md)), remediate to **GREEN**, and retain Tier 1 checks as permanent regression tests with zero permanent waivers.

## Non-Goals

*   Building a custom L3/L4 code intelligence server or duplicating `gopls` symbol/type indexing inside `internal/tools/ci`.
*   Maintaining a custom Go layer/import-boundary rule engine or parsing `.golangci.yml` inside `arch.go` once `golangci-lint` `depguard` is in place (`arch check`'s `UNMAPPED_EXTERNAL_IO` checks only C4 external-system registration for watched stdlib I/O).
*   Maintaining multiple C4 diagram toolchains simultaneously (D2 + LikeC4 + Mermaid).
*   Implementing automated CI infrastructure for Tier 3 LLM semantic drift audits (Tier 3 remains a manual fresh-agent review step during rollout and an optional future enhancement; never blocking in CI).
*   Running Tier 2 multi-agent A/B benchmarks inside CI (offline, cost-capped experiment only).
*   Public Go library container support (`role: library`, `UNMAPPED_LIBRARY`) before the repository ships a public `pkg/` library.
*   Dynamic GitLab CI child-pipeline generation for zero-runner doc-only skipping in v1 (tracked in `Future Improvements`).
*   Supporting non-Go languages in the initial verifier implementation.

## Open Questions

None. All architectural decisions have been resolved and incorporated below.

## Critical User Journeys (CUJs)

### CUJ 1: Coding Agent Navigates Live Implementation End-to-End (`MW-10`)

*   **Given**: A fresh coding agent session in any supported harness (Antigravity, Claude Code, Codex, Cursor) with pinned `gopls` and `mise` tools installed and `.rgignore` excluding `*.svg`.
*   **When**: The user asks the agent to trace how `app` executes a MATLAB calculation and identify every unit and system test covering it.
*   **Then**: The agent runs `arch map` / `arch inspect` to locate L1/L2 boundaries, doc anchors, and `tests/system` links, then follows the pinned `gopls` navigation policy to resolve live interfaces, implementations, and call chains through `cmd/app/wire.go` and `wire_gen.go`—targeting the `MW-10` rubric of `<= 6` file reads while skipping `internal/mocks/` and `*.svg`.

### CUJ 2: Routine Internal Refactor, Feature Addition, or Doc Typo Fix (`MW-11`, `MW-13`, `MW-14`)

*   **Given**: A developer or agent adding a `sub` operation to the basic calculator (`MW-11`), refactoring an internal helper (`MW-13`), or fixing a spelling error in `docs/architecture.md` (`MW-14`).
*   **When**: They run local checks (or opt-in `.githooks/pre-commit`) or open a pull request in CI.
*   **Then**: For internal feature work or refactors, `mise run arch:check` (`< 1s` warm target) and `.githooks/pre-commit` (`< 2s` warm target) exit `0` with zero doc-sync warnings and zero required edits to `docs/arch.yaml` or diagrams. For the prose typo fix, `ci plan` returns `has_changes: false` (skipping Go build/test runners on GitHub Actions), while `arch check` validates doc anchors, diagram freshness, and toolchain config inside the Linux `plan` job and reports its verdict to `ci-gate`.

### CUJ 3: Adding a New Binary or External Integration With Bidirectional Sync (`MW-01`, `MW-02`, `MW-04`, `MW-06`, `MW-12`)

*   **Given**: A developer or agent adds a new shipped `package main` binary or a production package importing watched stdlib I/O (`os/exec`, `net/http`, `net`, `database/sql`)—for example, adding a `python` CLI backend (`MW-12`).
*   **When**: They run local checks, `.githooks/pre-commit`, or CI before updating `docs/arch.yaml`, `docs/architecture.md`, `wire_gen.go`, or `.d2`/`.svg` diagrams.
*   **Then**: `arch check` exits non-zero with structured diagnostics pointing to the unmapped binary, unmapped external I/O package, missing `system_tests` directive, or stale `.d2`/`.svg` hash; `depguard` blocks layer breaches, unregistered internal subtrees, and unapproved third-party SDKs; and `mise run wire:check` flags stale `wire_gen.go`. Once synced and re-rendered via `mise run arch:render`, all checks exit `0`.

### CUJ 4: Detecting Organic Wiring, Prose, and Toolchain Staleness (`MW-07`, `MW-08`, `MW-15`, `MW-16`, `BL-01`–`BL-04`)

*   **Given**: The repository contains a declared adaptor package whose client (`claudecode.Client` in `internal/adaptors/external/claudecode`) is unreachable from `cmd/app`, a stale `wire_gen.go`, an unindexed root Markdown doc (`CI_CONSIDERATIONS.md`), missing/stale `.svg` diagrams, or a conflicting `mise.toml` Go pin (`go = "1.24"` vs. `go.mod` `1.26.0`).
*   **When**: Tier 1 checks (`arch check`, `mise run wire:check`) run locally or in CI, complemented by a manual fresh-agent Tier 3 prose audit on boundary docs during rollout.
*   **Then**: Tier 1 fails on unreachable adaptors, stale `wire_gen.go`, disallowed root Markdown docs, stale `.svg` hashes, and conflicting `mise.toml` Go pins (`ci-gate` blocks merge until every check passes); the manual fresh-agent Tier 3 prose audit surfaces contradicting claims in `CI_CONSIDERATIONS.md` and `docs/architecture.md` for human remediation.

## Technical Plan (Architecture)

### 1. Component Boundaries & Single Authorities

Responsibilities are split across six non-overlapping authorities so no boundary rule, binary list, package list, Go version, or symbol catalog is maintained in two places:

```text
+-----------------------------------------------------------------------------+
|                     Human Maintainer / Coding Agent                         |
|  L1/L2 orientation: arch map | arch inspect        L3/L4 code: gopls        |
+------------------------------+-----------------------------------+----------+
                               |                                   |
                               v                                   v
+--------------------------------------------+    +---------------------------+
| docs/arch.yaml (L1/L2 & Non-Go Manifest)   |    | Live Go Module + go.mod   |
| - system, actors, external systems         |    | - Unified in-process AST  |
| - containers (entrypoint + role + tests)   |    |   + stdlib go/build.Ctx   |
| - root_allowlist, external_io_allowlist    |    |   (shared 4 build targets,|
| - zero layers[], zero manual packages[]    |    |    default !wireinject)   |
+---------------------+----------------------+    +-------------+-------------+
                      |                                         |
                      +--------------------+--------------------+
                                           |
         +---------------------------------+----------------------------------+
         |                                 |                                  |
         v                                 v                                  v
+-------------------------+   +---------------------------+   +---------------------------+
| internal/tools/ci/arch  |   | golangci-lint (depguard)  |   | mise run wire:check       |
| - arch render (.d2+.svg)|   | - Fail-closed strict      |   | - Dynamic wireinject pkg  |
| - arch check [--json]   |   |   allow-lists + catch-all |   |   discovery + wire diff   |
|   (11 invariants: L1/L2,|   |   internal/ & cmd/ rules  |   |   (Linux CI step +        |
|    docs, SVG+d2 hash,   |   |   + unregistered-subtree  |   |    wire-pkg pre-commit)   |
|    reachability, C4 I/O,|   |   guards + govet          |   +-------------+-------------+
|    mise.toml hygiene)   |   +-------------+-------------+                 |
+------------+------------+                 |                               |
             |                              |                               |
             +------------------------------+-------------------------------+
                                            |
                                            v
                    +-----------------------------------------------+
                    | Enforcement Surfaces                          |
                    | 1. CI: `plan` runs diff planning + `arch check`|
                    |    in one VM; `build-binaries` & `ci-gate`    |
                    |    fail closed on `plan` + `arch check`       |
                    | 2. Local opt-in: `.githooks/pre-commit`       |
                    | 3. Optional wrapper shims: hooks / skills     |
                    +-----------------------------------------------+
```

| Authority | Owns | Explicitly Does NOT Own |
| :--- | :--- | :--- |
| **`docs/arch.yaml` + `internal/tools/ci/arch`** | C4 L1/L2 topology, doc `#anchor` and naming hygiene, `tests/system` links, D2 -> SVG rendering & SHA-256/`d2`-version freshness, compiler-derived container package membership, reachability, C4 external-I/O registration, static `mise.toml` toolchain hygiene | Go layer/import-boundary matching (`layers:` removed); `.golangci.yml` parsing; manual `containers[].packages[]`; L3/L4 symbol scraping; `wire diff` execution |
| **`.golangci.yml` + pinned `golangci-lint`** | All 14 Clean Architecture, leaf, `pkg/`, `internal/tools/`, `cmd/`, and mock import rules (fail-closed strict allow-lists + catch-all `internal/`/`cmd/` & unregistered-subtree guards) + `govet` | C4 L1/L2 docs, diagram rendering, binary reachability |
| **`mise run wire:check`** | Dynamic discovery of `wireinject` packages and `wire_gen.go` freshness via Google Wire `diff` (using Wire declared in `go.mod` `tool`) | Architecture manifest checks |
| **`internal/tools/ci/doctor`** | Host-machine runtime dependency probing (MATLAB, Claude binaries on `PATH`) | Static repo config linting (`mise.toml`) |
| **Pinned `gopls`** | Live L3/L4 Go navigation per the Overview navigation policy | Non-Go text search |
| **`internal/tools/ci/{plan,affected,build,shared}`** | Unified in-process Go package discovery, layout-agnostic runtime `package main` discovery (zero `docs/arch.yaml` reads), shared 4-target compile matrix, and incremental CI planning | Parsing `docs/arch.yaml` to compile or plan code |

### 2. Minimal `docs/arch.yaml` Schema & Strict Decoding

`docs/arch.yaml` drops both `layers:` and manual `containers[].packages[]` (container package membership is derived directly from each container's `entrypoint` import graph), keeping only human intent, anchors, waivers, and non-Go links:

```yaml
system:
  id: agent-native-go
  name: agent-native-go
  description: Multi-binary Go CLI template with vendor-neutral CI orchestration
  doc: docs/architecture.md#c4-level-1-system-context

diagrams:
  dir: docs/diagrams
  context: c4-context.d2
  containers: c4-containers.d2

docs:
  root_allowlist:
    - README.md
    - CONTRIBUTING.md
    - AGENTS.md
    - CHANGELOG.md

external_io_allowlist: [] # Optional entries: { package: <rel-path>, reason: <text> }

actors: [ ... ]       # id, name, description, context_label, uses[{target, label}]
systems: [ ... ]      # id, name, technology, description, doc, adaptors[]
containers: [ ... ]   # id, name, technology, role (runtime|tooling),
                      # description, entrypoint, doc, system_tests[], uses[{target, label}]
```

*   **Strict YAML decoding with non-short-circuiting checks**: Unknown keys record a `MANIFEST_SCHEMA` diagnostic without aborting manifest-independent checks (`TOOLCHAIN_CONFIG`, `DOC_POLICY`) in the same `arch check` invocation.
*   **Path & pattern syntax**: `entrypoint` accepts an exact module-relative path or `"."` for module root (no `...` wildcard); `adaptors[]` and `system_tests[]` accept exact module-relative paths, `"."`, or `prefix/...` recursive subtrees.

### 3. Unified In-Process Package & Binary Discovery (`internal/tools/ci/shared`)

All CI packages (`arch`, `plan`, `affected`, `build`) share one in-process AST loader without spawning `go list`:

1.  **Single Module Metadata Helper**: Consolidates repo root resolution, `go.mod` parsing (`module` path and `go` version), and module-relative import path normalization (mapping module root `package main` to `"."`).
2.  **Build-Tag-Aware In-Process File Filtering**: Extends the existing AST package loader with Go stdlib `go/build.Context` file matching unioned across the repository's single shared 4-target compile matrix (`linux/amd64`, `darwin/arm64`, `darwin/amd64`, `windows/amd64`) with default `!wireinject` tags. This honors `unix`, OS/arch filename suffixes, and legacy build directives (estimated 10–20ms in-process) while preserving `+ci:depends_on` and `+ci:artifact` comment parsing. `affected` keeps unfiltered file-to-package mapping so edits to `wire.go` or OS-tagged files always schedule the appropriate CI runner.
3.  **Layout-Agnostic Runtime & Tooling Binary Discovery (Zero Doc Coupling)**:
    *   Runtime mains: discovers all `package main` packages outside excluded non-runtime directories without reading `docs/arch.yaml`. Root `"."` binaries take the `go.mod` module basename, zero-binary repos return an empty list without error, and duplicate output basenames fail with an explicit error. Any `role: tooling` binary must live under an excluded directory (e.g., `internal/tools/...`), with `arch check` verifying parity.
    *   Tooling mains: discovers `package main` packages under `internal/tools/...` for `arch check` parity against `role: tooling` containers.

### 4. `internal/tools/ci/arch` CLI

Removing custom symbol scraping, layer matching, manual `packages[]` globs, and `wire diff` leaves `arch` (target ~400–550 LOC) with four commands:

*   **`arch map`**: Outputs C4 L1/L2 topology with live package counts derived from each container's 4-target `entrypoint` reachability graph (excluding unwired packages). Supports `--json`.
*   **`arch inspect`**: Resolves a container ID, system ID, or Go package path to **all** owning containers (or matching adaptors for a system ID), Markdown doc excerpts (ignoring headings inside fenced code blocks and propagating missing-file/anchor errors), internal imports, reverse importers, test files, and `system_tests`. Supports `--json` and caps returned packages at 50 by default.
*   **`arch render`**: Generates deterministic `.d2` sources from `docs/arch.yaml`, verifies the installed `d2` version matches the exact `X.Y.Z` pin in `mise.toml`, renders `.svg` diagrams, and embeds a `.d2` SHA-256 + `d2`-version freshness marker inside each `.svg`. `arch check` verifies `.svg` freshness in pure Go (estimated `< 5ms`) without invoking `d2`, eliminating cross-OS raster variance while catching `d2` version upgrades.
*   **`arch check`**: Runs 11 in-process checks and emits structured diagnostics (`Code`, `Severity`, `Subject`, `Message`, `FixHint`; never internal eval IDs such as `MW-01`):

| # | Diagnostic Code | Eval / Baseline | Invariant Checked |
| :-: | :--- | :--- | :--- |
| 1 | `MANIFEST_SCHEMA` | `MW-03` | Strict YAML decode (no unknown keys); unique IDs across actors, systems, and containers; no duplicate binary basenames. |
| 2 | `EDGE_TARGET` | `MW-03` | Every `uses[].target` resolves to a declared container or system ID. |
| 3 | `UNMAPPED_ENTRYPOINT` | `MW-01` | Every discovered runtime `package main` maps to a `role: runtime` container; every `internal/tools/...` `package main` maps to a `role: tooling` container. |
| 4 | `UNMAPPED_EXTERNAL_IO` | `MW-02` | Checks non-test `.go` files in production packages for watched stdlib I/O (`os/exec`, `net/http`, `net`, `database/sql`), excluding packages in `systems[].adaptors`, `external_io_allowlist`, `internal/mocks/...`, `internal/testutil/...`, or packages owned *exclusively* by `role: tooling`. |
| 5 | `PATTERN_EMPTY` | `MW-03` | Every individual pattern in `entrypoint`, `adaptors[]`, and `system_tests[]` matches at least one live package/directory. |
| 6 | `DOC_ANCHOR` | `MW-03` | Verifies every `doc` file path and `#anchor` (ignoring headings inside fenced code blocks). |
| 7 | `DOC_POLICY` | `MW-08` (Tier 1), `BL-02` | Flags root `*.md` files outside `docs.root_allowlist` and non-`kebab-case.md` files anywhere under `docs/`. |
| 8 | `DIAGRAM_STALE` | `MW-04`, `BL-03` | Committed `.d2` matches generated output and committed `.svg` embeds the matching `.d2` SHA-256 and exact `mise.toml` `d2` version marker. |
| 9 | `SYSTEM_TEST_DIRECTIVE` | `MW-06` | Requires non-empty `system_tests[]` on every `role: runtime` container; scans each directory non-recursively (across all `.go` files regardless of custom build tags) requiring at least one file to declare both `+ci:depends_on` for that container entrypoint and `+ci:artifact` matching `<binaryName>` or `dist/<binaryName>`. |
| 10 | `UNREACHABLE_ADAPTOR` | `MW-07`, `BL-01` | Unioning 4-target build-tag-aware import graphs (`!wireinject`) from every container entrypoint, every package in `systems[].adaptors` is reachable from at least one container referencing that system. Includes a `mise run wire` reminder in `FixHint` when the entrypoint contains a `wireinject` file. |
| 11 | `TOOLCHAIN_CONFIG` | `MW-16`, `BL-04` | Parses `mise.toml` via a standard Go TOML parser and verifies Go reads its version idiomatically from `go.mod` with no conflicting `[tools] go` override, and that `d2`, `gopls` (`"gopls"` or `"go:golang.org/x/tools/gopls"`), and `golangci-lint` are pinned to exact `X.Y.Z` versions. |

### 5. Fail-Closed Go Import Boundaries (`.golangci.yml` + `golangci-lint` v2 `depguard`)

Retire `internal/tools/ci/checkimports/` and enforce all 14 existing import/test/leaf/mock invariants in `.golangci.yml` (`golangci-lint` v2, enabling only `depguard` and `govet`):

*   **Fail-closed allow-lists + native unregistered-subtree guards**:
    *   Named production rules for `internal/entities`, `internal/usecases`, isolated adaptor trees (`calculator`, `updater`, `external`), leaf packages (`basic`, `verifier`), isolated mock trees (`mocks/usecases`, `mocks/adaptors/*`), and `cmd/` use strict allow-lists so module renames fail immediately and existing layers cannot import new sibling adaptors or unapproved third-party SDKs.
    *   Repo-wide catch-all rules for `internal/` and `cmd/` preserve `internal/tools`, `internal/mocks`, and `internal/testutil` isolation across `internal/dependencies` and any future internal packages.
    *   Two native `depguard` strict catch-all rules denying `$all` (`internal-unregistered` and `adaptors-unregistered`) reject any newly added or renamed top-level `internal/*` or `internal/adaptors/*` subtree until registered in `.golangci.yml`—achieving fail-closed subtree coverage natively with zero `.golangci.yml` parsing inside `arch.go`.
*   **Test-file parity**: Production-only rules exclude `internal/mocks` and `internal/testutil`, while test-file rules permit mocks, `testutil`, and `testify` without permitting cross-layer imports. `pkg/` retains a deny rule blocking `internal/`.
*   **Single execution in CI**: `mise run lint` runs `golangci-lint` once per OS runner; `mise run check:imports` stays a standalone local alias (removed from CI's pre-build dependency chain so `depguard` never runs twice).
*   **Dynamic Wire freshness (`MW-15`)**: `mise run wire:check` dynamically discovers every `wireinject` package and runs Google Wire's `diff` command, invoked as a Linux-only step in `pre-build-linux` and in `.githooks/pre-commit` when a staged file lies inside a `wireinject` package directory.

### 6. Zero-Extra-VM CI Topology, Tooling, & Agent Integration

1.  **Zero-Extra-VM Fail-Closed CI (`.github/workflows/ci.yml` & `.gitlab-ci.yml`)**:
    *   **Unified `plan` + `arch check` step**: Compile the CI binary once inside `plan`, emit plan outputs, then run `arch check` and export its pass/fail status without allocating a second Linux VM.
    *   **Platform scope for `MW-14`**: GitHub Actions evaluates `plan` outputs natively in job `if:` conditions, so doc-only PRs skip all Go build/test runners (`MW-14`). On GitLab CI—where `dotenv` outputs cannot drive `rules: if:`—the minimal v1 template replaces its broken `rules:` syntax with fail-closed `script:` early-exit guards (guaranteeing fail-closed `ci-gate` behavior, though still allocating runners); true zero-runner skipping on GitLab CI via generated child pipelines is tracked in `Future Improvements`.
    *   **Config & tool change planning**: `.golangci.yml`, `mise.toml`, `wire.go`, and `internal/tools/...` edits always schedule `pre-build-linux` (and run affected `internal/tools/...` tests) without triggering `build-binaries` or macOS/Windows runners; prose-only `docs/` edits stay `has_changes: false`.
    *   **Failure-state truth table (GitHub Actions & GitLab CI)**:

| Failure Scenario | `pre-build-*` | `build-binaries` & `post-build-*` | `ci-gate` Verdict |
| :--- | :--- | :--- | :--- |
| `plan` crashes before emitting outputs | Skipped | Skipped | **FAIL** (`plan` did not succeed) |
| `arch check` fails, `has_changes == true` | Runs (parallel code feedback) | Skipped (`arch` failed) | **FAIL** (`arch` failed) |
| `arch check` fails, `has_changes == false` | Skipped (0 Go runners on GHA) | Skipped | **FAIL** (`arch` failed) |

    *   Post-build jobs mark discovered binaries executable dynamically instead of hardcoding `app` and `worker`.
2.  **Segmented CI Tool Installation (`mise.toml` + CI)**:
    *   `mise.toml` delegates the Go version to `go.mod` (requires `mise >= 2024.11`) and pins exact `X.Y.Z` versions of `d2`, `gopls`, and `golangci-lint` for a single local `mise install`.
    *   CI disables dev-only tools (`d2`, `gopls`, and `golangci-lint` on non-lint jobs) and pins `jdx/mise-action` by commit SHA with Go build/module caching.
    *   Retire `mermaid-cli` (`mmdc`), `docs/likec4/`, and old `.png` diagrams (retaining `deps:graph` to emit text `.mmd`/`.md` artifacts).
3.  **Opt-In Local Git Hook (`.githooks/pre-commit`)**:
    *   Installed via `mise run hooks:install`. Exits immediately when no Go, doc, or config files are staged, warns on partial staging, runs `arch:check`, scopes `depguard` to staged Go packages (or `./...` on `.golangci.yml` edits), and runs `wire:check` only when a staged file lies inside a `wireinject` package directory.
4.  **Agent Navigation & Optional Wrapper Shims**:
    *   Mark committed SVGs as generated in `.gitattributes` so 50–300 KB base64-font SVGs collapse in PR review diffs.
    *   Exclude `*.svg` in `.rgignore` (plus explicit `AGENTS.md` guidance and optional `.cursorignore`) so agents read `docs/arch.yaml` and `.d2` instead of SVG XML.
    *   Update `AGENTS.md` to enforce the `gopls` navigation policy and standardize `arch` / `mise` commands.
    *   Harness-specific `Stop` hooks and an `arch-sync` skill remain optional wrapper shims over `arch check --json` (diff-gated, max 1 retry), adopted only if offline Tier 2 evals (`MW-10`–`MW-12`) show a compliance gap.

### 7. Live-Baseline Red-Green Verification Gate (`BL-01`–`BL-04`)

Implementation executes a four-step Red-Green gate (detailed in Phase 2 below) before enabling blocking CI:

1.  **Toolchain Alignment (`BL-04` RED -> GREEN) & Cutover**: Prove `TOOLCHAIN_CONFIG` fails RED on `go = "1.24"`, align `mise.toml` + `.golangci.yml` (retiring `checkimports`), and migrate `docs/arch.yaml`'s schema while leaving `BL-01`–`BL-03` intact.
2.  **Live-Baseline RED Proof (`BL-01`–`BL-03`)**: Prove `UNREACHABLE_ADAPTOR` (`claudecode`), `DOC_POLICY` (`CI_CONSIDERATIONS.md`), and `DIAGRAM_STALE` (missing `.svg`) fail RED, paired with a manual fresh-agent Tier 3 prose audit on `CI_CONSIDERATIONS.md` and `docs/architecture.md`.
3.  **GREEN Remediation (`BL-01`–`BL-03`)**: Wire `claudecode.Client` into `cmd/app`, replace root `CI_CONSIDERATIONS.md` with lowercase `docs/ci-setup.md` (preserving TeamCity/GitLab/GitHub setup guidance in a policy-compliant path), render D2 -> `.svg`, retire `docs/likec4/` and `.png` diagrams, and activate fail-closed CI.
4.  **Regression Lock-In**: Retain Tier 1 checks (`MW-01`–`MW-07`, `MW-08` structural checks, `MW-13`–`MW-16`) as deterministic Go tests with zero permanent waivers.

---

## Alternatives Considered

Upstream design brief and earlier trade-off notes are recorded in [`agent-native-go-architecture.md`](./agent-native-go-architecture.md).

### Alternative A: `AGENTS.md` + Inline Mermaid Only (Delete `docs/arch.yaml`, D2, and `internal/tools/ci/arch`)

*   **Pros**: Minimal code footprint; zero custom `arch` package or D2 binary to maintain; inline Mermaid renders natively in GitHub/GitLab Markdown.
*   **Cons**: Gives up deterministic CI verification of C4 L1/L2 doc `#anchor` integrity, unmapped binary entrypoints (`MW-01`), unmapped external I/O (`MW-02`), diagram freshness (`MW-04`), system-test directive cross-checks (`MW-06`), and structured doc-to-package routing (`arch map` / `arch inspect`).
*   **Reason for Rejection**: A Go project template supporting multiple layouts and coding agents requires machine-verifiable bidirectional alignment between L1/L2 docs and live Go packages rather than best-effort manual prose.

### Alternative B: LikeC4 as Primary C4 Model & Renderer (`docs/likec4/`)

*   **Pros**: Supports interactive L1/L2/L3 drill-down views and sequence diagrams from a single C4 DSL.
*   **Cons**: Adds a Node/TypeScript + Vite + Playwright Chromium toolchain (exhibited a stale `.vite/deps` hang and 104 MB browser download during PNG export), duplicates `docs/arch.yaml`, and hardcodes static L3/L4 file links that conflict with live `gopls` navigation.
*   **Reason for Rejection**: Heavy JS/browser toolchain overhead and static L3/L4 duplication outweigh its interactive viewer benefits; `docs/likec4/` is retired.

### Alternative C: D2 -> Committed PNG or Generated Inline Mermaid Instead of D2 -> Committed SVG

*   **Pros**: PNG avoids minor cross-viewer SVG text metric differences; inline Mermaid avoids committing separate diagram files.
*   **Cons**: Published benchmarks (SADU: 70.18% top VLM accuracy, 17.77% on `gpt-4o-mini` due to connector tracking errors; TextFlow on FlowVQA: 82.74%–88.23% via structured text, outperforming end-to-end VLMs reading raw PNGs; see [`diagram-formats-for-agents.md`](../research/diagram-formats-for-agents.md)) show agents reason more accurately over explicit text (`docs/arch.yaml`, `.d2`) than raster images. PNG adds binary git diffs, merge conflicts, and cross-OS rasterizer variance; Mermaid has weaker automatic layout than D2's ELK engine on larger diagrams.
*   **Reason for Rejection**: D2 -> committed `.svg` (with `.d2` SHA-256 + `d2`-version markers, generated diff collapsing, and `.rgignore` excluding `*.svg`) preserves ELK visual quality for humans while keeping agents on `docs/arch.yaml` and `.d2`.

### Alternative D: Custom `arch` MCP Server Instead of CLI-First + `gopls mcp`

*   **Pros**: Exposes structured architecture queries as native MCP tools in MCP-capable agent harnesses.
*   **Cons**: Injects ~1.5k–4k tokens of tool schemas into every turn, duplicates CLI functionality, and does not run in CI or non-MCP harnesses.
*   **Reason for Rejection**: Keeping `arch` CLI-first incurs zero per-turn token overhead and works identically across CI, git hooks, and every agent harness, while `gopls mcp` handles native MCP code intelligence where supported.

### Alternative E: Harness-Specific `Stop` Hooks as Primary Enforcement

*   **Pros**: Intercepts agent turns automatically inside a specific harness when docs or diagrams fall out of sync.
*   **Cons**: Breaks the repository's vendor-neutrality rule, disappears in unsupported harnesses and CI pipelines, risks retry loops on pre-existing drift or missing binaries, and adds per-turn latency.
*   **Reason for Rejection**: Primary enforcement belongs in vendor-neutral CLI/CI and opt-in git hooks (`pre-commit`), leaving harness-specific hooks/skills as optional wrapper shims justified only by Tier 2 eval data (`MW-12`).

### Alternative F: Dual-Path `gopls` + `go doc` / Custom AST Symbol Scraping

*   **Pros**: Works without installing `gopls` on developer or agent machines.
*   **Cons**: Creates an ambiguous navigation matrix, duplicates type-checked Go semantics with brittle syntax-only AST parsing (missing embedded methods, interface satisfaction, build tags, and call graphs), and inflates `arch.go`.
*   **Reason for Rejection**: Pinning `gopls` in `mise.toml` provides a single type-checked L3/L4 navigation path without maintaining redundant AST scraping code.

### Alternative G: Custom Import-Boundary Matcher (`checkimports.go` or `docs/arch.yaml` `layers:`)

*   **Pros**: Zero external linter binary; a single file (`docs/arch.yaml`) could hold both C4 topology and layer rules.
*   **Cons**: Requires maintaining a custom Go import-rule engine indefinitely, provides no native IDE diagnostics/squiggles, and causes rule drift between `checkimports.go` (14 rules with `TestImports`) and `docs/arch.yaml` (5 coarse rules on `Imports` only).
*   **Reason for Rejection**: Delegating package import boundaries to a pinned open-source Go linter eliminates custom rule-engine maintenance and keeps `docs/arch.yaml` scoped to C4 L1/L2 and non-Go topology.

### Alternative H: `go-arch-lint` (`.go-arch-lint.yml`) Instead of `golangci-lint` `depguard`

*   **Pros**: Concise component-graph YAML (~70–90 lines); fail-closed by default; uses repo-relative paths unaffected by `go.mod` module renames; JetBrains IDE plugin available.
*   **Cons**: Global `excludeFiles` (`^.*_test\.go$`) cannot enforce `Imports`-only bans on `internal/mocks/...` and `internal/testutil/...` while keeping `TestImports` enforcement on the other Clean Architecture layer rules without workarounds; adds a separate standalone binary outside standard Go linting (see [`go-architecture-linters.md`](../research/go-architecture-linters.md)).
*   **Reason for Rejection**: `golangci-lint` v2 `depguard` (strict allow-lists + native unregistered-subtree catch-alls) preserves exact `Imports` vs. `TestImports` parity across all 14 rules, integrates into `mise` and standard Go IDEs, and fails on module renames or unregistered subtrees with zero `.golangci.yml` parsing in `arch.go`.

### Alternative I: Deriving Compiled Binaries From `docs/arch.yaml` or `cmd/*`-Only Auto-Discovery

*   **Pros**: Reading `docs/arch.yaml` creates a single binary list; scanning only `cmd/*` avoids stray `main` packages under `examples/` or `scripts/`.
*   **Cons**: Reading `docs/arch.yaml` couples compilation to documentation so malformed YAML breaks `ci build` and `ci plan`; scanning only `cmd/*` breaks support for non-`cmd/*` layouts (such as a root `main.go` or `apps/*`).
*   **Reason for Rejection**: Auto-discovering all `package main` packages outside non-runtime directories decouples builds from docs while supporting non-`cmd/*` layouts, with `arch check` enforcing parity against `docs/arch.yaml`.

### Alternative J: `golang.org/x/tools/go/packages` + `deadcode` Instead of In-Process `go/build.Context`

*   **Pros**: `go/packages` supports `go.work` multi-module workspaces natively; `deadcode` provides symbol-level (method/function) reachability rather than package-level reachability.
*   **Cons**: Spawns external `go list` subprocesses per target (4x invocations in `arch check`), pushing warm local execution past the `1s` target and increasing cold CI startup time; does not parse `+ci:depends_on` comment directives without a second pass; and requires adding an extra `deadcode` tool.
*   **Reason for Rejection**: Single-module repos get estimated 10–20ms in-process loading and unified `+ci:depends_on` parsing via stdlib `go/build.Context`, while keeping `shared`'s loader interface swappable to `go/packages` if `go.work` support is needed later.

### Alternative K: Dedicated Parallel `arch-check` CI Job Instead of Post-Output Step Inside `plan`

*   **Pros**: Separates planning and architecture verification into independent CI job cards with simpler YAML output plumbing.
*   **Cons**: Allocates a second Linux VM runner, performs a second full git checkout (`fetch-depth: 0`), installs Go a second time, and compiles `./internal/tools/ci` a second time on every PR for a check targeting `< 1s` warm execution.
*   **Reason for Rejection**: Running `arch check` inside `plan` after emitting plan outputs (compiling the CI binary once and exporting its pass/fail verdict to `build-binaries` and `ci-gate`) gives parallel `pre-build-*` feedback and fail-closed gating at zero extra VM cost.

### Alternative L: Pinning `gopls` and `golangci-lint` via `go.mod` `tool (...)` Directives Instead of `mise.toml`

*   **Pros**: Uses Go's built-in `tool` mechanism (already used in `go.mod` for `wire`, `goda`, `mockery`, `apidiff`, and `gta`), avoiding per-job tool filtering in CI.
*   **Cons**: Pulling `gopls` and `golangci-lint` into `go.mod` `tool` adds hundreds of transitive module dependencies to `go.mod`/`go.sum`, slows `go mod tidy` and cold builds, and compiles both tools from source rather than using prebuilt binaries.
*   **Reason for Rejection**: `mise.toml` delivers prebuilt binaries for `d2`, `gopls`, and `golangci-lint` without polluting `go.mod`/`go.sum`, while lightweight codegen tool `wire` stays in `go.mod` `tool`.

---

## Non-Functional Requirements

*   **Performance & Latency Targets (`MW-13`, `MW-14`)**:
    *   `arch check`: estimated 10–20ms in-process across the 4 compiled OS/arch targets; target `< 1s` warm and `< 3s` on a warm Go module cache in CI.
    *   `golangci-lint` (`depguard` + `govet` only): target `< 1s` warm, invoked once per OS runner.
    *   `.githooks/pre-commit`: target `< 2s` warm on routine leaf commits (`MW-13`).
*   **Determinism & Cross-OS Portability**:
    *   `arch check` never invokes `d2` and produces identical exit codes on Linux, macOS, and Windows across the shared 4-target build matrix with default `!wireinject` tags.
    *   `internal/tools/ci` remains vendor-neutral (zero `TEAMCITY_*`, `GITHUB_*`, `GITLAB_*`, or `##teamcity` strings).
*   **Offline Operation**:
    *   Once Go modules and pinned tools are cached, all Tier 1 checks (`arch check`, `mise run wire:check`, `golangci-lint`) run offline with no network calls or telemetry.

## Risks & Mitigations

*   **Failure Modes & Coverage Limits**:
    *   *Package-level vs. symbol-level reachability*: `UNREACHABLE_ADAPTOR` checks package import reachability from entrypoints, not symbol-level call graphs; if a package is imported only for a constant while its client is unused, package-level reachability passes. *Mitigation*: Keep external drivers isolated in dedicated packages (`internal/adaptors/external/<name>`).
    *   *`UNMAPPED_EXTERNAL_IO` coverage limits*: Watches 4 direct stdlib I/O packages (`os/exec`, `net/http`, `net`, `database/sql`), which misses `os.StartProcess`, `net/rpc`, and third-party DB/RPC/HTTP SDKs once explicitly allowed in `.golangci.yml`. *Mitigation*: Strict `depguard` allow-lists block unapproved third-party SDKs in `cmd/` and core `internal/` layers; add transitive module-capability scanning if third-party I/O SDKs enter `go.mod`.
    *   *Single-host-OS `golangci-lint` scope*: Local `mise run check:imports` only analyzes files matching the host `GOOS`/`GOARCH` (e.g., macOS developers do not lint `_windows.go`). *Mitigation*: Multi-OS CI runners (`pre-build-{linux,darwin,windows}`) enforce `golangci-lint` on every target OS.
    *   *Custom build tags & `go.work`*: In-process `go/build.Context` evaluates default OS/arch tags (`!wireinject`) and single-module repos; custom tags (`wasm`, plugins) or `go.work` workspaces are outside v1 scope. *Mitigation*: `SYSTEM_TEST_DIRECTIVE` scans `tests/system` comments independently of custom tags; `shared`'s loader boundary allows swapping in `go/packages` if `go.work` is needed later.
    *   *Split-stage Wire freshness*: Running `arch check` in `plan` and `mise run wire:check` in `pre-build-linux` means a stale `wire_gen.go` passes `arch check` in `plan` before failing `pre-build-linux`. *Mitigation*: `affected` maps changed file paths before build-tag filtering so `wire.go` edits always schedule `pre-build-linux`, blocking `ci-gate`.
    *   *Strict `depguard` maintenance*: Adding a new third-party dependency or top-level `internal/*` subtree requires updating `.golangci.yml`, and instantiating this template under a new module name requires a prefix find-and-replace in `.golangci.yml`. *Mitigation*: `golangci-lint` fails with exact file/line diagnostics on module renames or unregistered subtrees; document the update checklist in `AGENTS.md` and `docs/architecture.md`.
    *   *Non-`rg` agent harnesses & SVG diff size*: Some built-in agent file tools ignore `.rgignore`, and D2 SVGs (50–300 KB with embedded base64 fonts) bloat PR diffs. *Mitigation*: Mark SVGs as generated in `.gitattributes`, instruct agents to skip `*.svg` in `AGENTS.md`, and support optional `.cursorignore`.
    *   *Partial git staging in `pre-commit`*: Working-tree checks validate unstaged edits when `git add -p` is used. *Mitigation*: `.githooks/pre-commit` warns when unstaged changes overlap staged paths; CI validates the committed tree authoritatively.
*   **Security & Supply Chain**:
    *   *Tool binary provenance*: Pinning `d2`, `gopls`, and `golangci-lint` via `mise.toml` and invoking `jdx/mise-action` in CI introduces third-party binary supply-chain risk. *Mitigation*: Enforce exact `X.Y.Z` pins (`TOOLCHAIN_CONFIG`), rely on `mise` checksum verification (`mise.lock` optional), pin `jdx/mise-action` by commit SHA in GitHub Actions, and keep `.githooks/pre-commit` opt-in so cloning never auto-executes hooks.
*   **Scalability Limits**:
    *   *Large repos (500–1,000 packages)*: AST loading parses import headers and comments only (skipping function bodies so load time scales with file count rather than statement volume), `go/build.Context` short-circuits on the first matching target so each file is parsed once, `pre-commit` scopes `depguard` to staged packages, and `arch inspect` caps returned packages by default.
    *   *Parallel agent worktrees*: Each `gopls` instance consumes ~1–4 GB RAM on medium-to-large Go repos; multi-agent setups should share workspace modules or cap concurrent `gopls` instances.
    *   *Diagram readability*: D2 ELK auto-layout becomes dense beyond ~20 nodes; C4 L1/L2 diagrams stay bounded to top-level systems and containers while L3/L4 stays in `gopls`.
*   **Offline Eval Cost Caps**:
    *   *Tier 2 benchmark ceiling*: Offline A/B benchmarks (`MW-10`–`MW-12`) are capped at `<= 3` runs per configuration (Config A/B/C) with a cap of `<= $10` or `<= 500k` total tokens per experiment.
*   **Rollout & Rollback**:
    *   *Rollout*: Follows the four-step Red-Green gate (`BL-04` -> `BL-01`–`BL-03` RED -> remediate GREEN -> enable blocking CI) with zero permanent waivers.
    *   *Rollback*: Disabling blocking CI enforcement requires removing the `arch check` step and gate check from `.github/workflows/ci.yml` and `.gitlab-ci.yml`. Because the migration deletes `internal/tools/ci/checkimports/` and `docs/likec4/` and removes `[tools] go`, full rollback uses `git revert` on the migration commits; `mise run check:imports` retains its task name so external CI callers do not break.

---

## Additional Resources

*   Upstream design brief: [`agent-native-go-architecture.md`](./agent-native-go-architecture.md)
*   Meta-workflow evaluation suite & live-baseline Red-Green gate: [`meta-workflow-evals.md`](./meta-workflow-evals.md)
*   Diagram format benchmark research: [`diagram-formats-for-agents.md`](../research/diagram-formats-for-agents.md)
*   Go architecture linter comparison: [`go-architecture-linters.md`](../research/go-architecture-linters.md)

## Future Improvements

*   **Empirical Tier 2 Hook Evaluation (`MW-10`–`MW-12`)**: Run the offline, cost-capped A/B benchmark across Config A (`AGENTS.md` only), Config B (`AGENTS.md` + `arch` CLI + `gopls`), and Config C (Config B + `.githooks/pre-commit` / `Stop` hook / `arch-sync` skill) to decide with data whether optional wrapper shims should ship by default.
*   **GitLab CI Dynamic Child Pipelines (`MW-14` Parity)**: Generate a child pipeline YAML artifact from `plan` (`trigger: include: artifact`) so GitLab CI skips allocating downstream OS runners on doc-only MRs without relying on `script:` early exits.
*   **Public Go Library Container Support (`role: library`)**: When the repository ships public packages under `pkg/`, add `role: library` to `docs/arch.yaml`, a `library` D2 class, `UNMAPPED_LIBRARY`, and align `internal/tools/ci/checkapi/checkapi.go` if non-`pkg/` public libraries are adopted.
*   **Multi-Module (`go.work`) Workspace Support**: Layer `golang.org/x/tools/go/packages` behind `shared`'s loader interface if multi-module `go.work` workspaces are added later.
*   **Automated Advisory Tier 3 CI Commenter**: Package the boundary-scoped semantic drift check (`MW-08` stale prose / `MW-09` protocol or CLI contract changes) as an optional reusable workflow posting non-blocking PR comments when `containers[].entrypoint` or `systems[].adaptors` change.

---

## Detailed Implementation Plan

All changes follow a three-phase execution order so the live-baseline Red-Green acceptance gate (`BL-01`–`BL-04`) is proven against real repo drift before remediation and blocking CI activation.

### Target Files to Create, Modify, or Delete

#### Phase 1: Core Tooling, Boundary Linter Config, and Tier 1 Evals (Keep `BL-01`–`BL-04` Intact for RED Proof)

##### 1. `internal/tools/ci/shared/types.go` & `internal/tools/ci/shared/ast.go` (Modify)
*   **Type / Scope**: Unified in-process Go package, module, target-matrix, Wire-entrypoint, and runtime/tooling binary discovery.
*   **Proposed Changes**:
    *   Define `TargetOSArch{OS, Arch string}`, `GoModInfo{ModulePath, GoVersion string}`, and `RuntimeBinary{Name, RelPath, ImportPath string}`, and add `PackageName string`, `TestFiles []string`, and `HasWireInject bool` to `shared.PackageInfo`.
    *   Define a single `shared.DefaultBuildTargets` slice containing the 4 compiled OS/arch targets (`linux/amd64`, `darwin/arm64`, `darwin/amd64`, `windows/amd64`), reused by both `build.go` and `arch.go`.
    *   Add `FindModuleRoot() string`, `ReadGoMod(root string) (GoModInfo, error)` (via `golang.org/x/mod/modfile`), and `RelImportPath(modPath, importPath string) string` (handling module root `"."`).
    *   Add `LoadModulePackagesForTargets(rootDir string, targets []TargetOSArch) ([]PackageInfo, error)` copying `ctx := build.Default` and overriding `ctx.GOOS = t.OS`, `ctx.GOARCH = t.Arch`, and `ctx.CgoEnabled = false` with short-circuit `break` on the first matching target (parsing each matched file once with `parser.ImportsOnly | parser.ParseComments`), skipping `.`-prefixed, `_`-prefixed, `testdata`, `dist`, and `vendor` directories, preferring non-`_test.go` files for `PackageName` (falling back to `_test.go` only in test-only dirs), recording `HasWireInject` before build-tag filtering, and extracting `+ci:depends_on` / `+ci:artifact` directives. When `targets == nil`, load all `.go` files unfiltered.
    *   Implement `LoadModulePackagesAST(rootDir)` as a 1-line wrapper calling `LoadModulePackagesForTargets(rootDir, nil)` so `affected` and `plan` share one walker and map changed files to owning packages *before* build-tag filtering.
    *   Add `DiscoverRuntimeMains(rootDir string) ([]RuntimeBinary, error)` (loading via `DefaultBuildTargets`) returning sorted `package main` packages outside non-runtime directories (`internal/`, `tests/`, `test/`, `e2e/`, `examples/`, `scripts/`, `tools/`, `hack/`, `benchmarks/`—never reading `docs/arch.yaml`), naming root `"."` after `go.mod` module basename and erroring on duplicate output basenames.
    *   Add `DiscoverToolingMains(rootDir string) ([]string, error)` returning `package main` packages under `internal/tools/...` (loaded via `DefaultBuildTargets`), and `DiscoverWirePackages(rootDir string) ([]string, error)` returning module-relative package paths containing `//go:build wireinject` files.

##### 2. `internal/tools/ci/shared/ast_test.go` (Modify)
*   **Type / Scope**: Unit tests for unified CI discovery helpers.
*   **Proposed Changes**: Add table-driven tests verifying `ReadGoMod`, `RelImportPath` (root `"."` and nested paths), `LoadModulePackagesForTargets` (`wire.go` exclusion, `unix`/`linux`/`darwin`/`windows` and `amd64`/`arm64` matching via `build.Context.MatchFile`, `CgoEnabled: false`, `HasWireInject` detection, `PackageName` precedence, `nil` unfiltered mode), `DiscoverRuntimeMains` (returns `cmd/app`, `cmd/worker`; excludes non-runtime dirs; names root `"."` from module basename; errors on duplicate basenames; returns empty slice on library-only temp repos), `DiscoverToolingMains`, and `DiscoverWirePackages`.

##### 3. `go.mod` & `go.sum` (Modify)
*   **Type / Scope**: Go module dependencies.
*   **Proposed Changes**: Add `github.com/BurntSushi/toml` (zero transitive dependencies, for parsing `mise.toml` in `arch.go`) and run `go mod tidy` after importing `golang.org/x/mod/modfile` in `shared/ast.go` to promote `golang.org/x/mod` from indirect to direct `require`.

##### 4. `.golangci.yml` (Create)
*   **Type / Scope**: Open-source Go import-boundary and static-check config (`golangci-lint` v2).
*   **Proposed Changes**: Configure `version: "2"`, `linters.default: none`, `linters.enable: [depguard, govet]`, and define `depguard` rules matching `checkimports.go`'s 14 rules using `list-mode: strict`, catch-alls, and unregistered-subtree guards (using `**/dir/**` globs and `*_test.go`/`**/*_test.go` patterns rather than positive `"$test"`, and pairing `allow:` with intra-module `deny:` entries because `depguard`'s `$gostd` treats dotless module paths like `agent-native-go/...` as stdlib):
    *   *Public & repo-wide isolation*: `pkg-isolation` (`**/pkg/**`) denies `agent-native-go/internal`; `internal-catchall-tools` (`**/internal/**`, `!**/internal/tools/**`) and `cmd-catchall-tools` (`**/cmd/**`) deny `agent-native-go/internal/tools` across production and test files; `internal-catchall-prod` (`**/internal/**`, `!$test`, `!**/internal/tools/**`, `!**/internal/mocks/**`, `!**/internal/testutil/**`) denies `agent-native-go/internal/mocks` and `agent-native-go/internal/testutil`.
    *   *Unregistered-subtree guards*: `internal-unregistered` (`**/internal/**` excluding declared `internal/{entities,usecases,adaptors,dependencies,mocks,testutil,tools}/**`) and `adaptors-unregistered` (`**/internal/adaptors/**` excluding `calculator`, `updater`, `external`) set `list-mode: strict` with `deny: [{pkg: "$all", desc: "..."}]` so new or renamed subtrees fail until registered.
    *   *Entrypoint & core layers*: `cmd-prod` (`!$test`) allows only `$gostd`, `github.com/google/wire`, and `agent-native-go/internal/{entities,usecases,adaptors,dependencies}` while denying `internal/{mocks,testutil}`; `entities-prod` allows `$gostd` and `agent-native-go/internal/entities` (`entities-prod` and `entities-test` deny `usecases`, `adaptors`, `dependencies`, `cmd`); `usecases-prod` allows `$gostd` and `agent-native-go/internal/{entities,usecases}` (`usecases-test` adds `agent-native-go/internal/mocks/usecases`, `agent-native-go/internal/testutil`, `github.com/stretchr/testify`; both deny `adaptors`, `dependencies`, `cmd`).
    *   *Adaptors & leaves*: `adaptor-calculator-prod` allows `$gostd`, `agent-native-go/internal/entities`, `agent-native-go/internal/adaptors/calculator`, and temporarily `agent-native-go/internal/dependencies` (imported only by `vibe/claude.go` until Phase 2 Step 3 removes it and adds it to `deny:`); `adaptor-updater-prod` allows `$gostd`, `golang.org/x/sys/windows` (used by `filesystem/rename_windows.go`), `agent-native-go/internal/entities`, and `agent-native-go/internal/adaptors/updater`; `adaptor-external-prod` allows `$gostd`, `agent-native-go/internal/{entities,dependencies}`, and `agent-native-go/internal/adaptors/external`; each `adaptor-*` rule denies its sibling adaptors, `usecases`, and `cmd`; `leaf-basic` (`**/internal/adaptors/calculator/basic/**`) denies `scientific`, `matlab`, `vibe` and `leaf-verifier` (`**/internal/adaptors/updater/verifier/**`) denies `filesystem`; `$test` rules match `*_test.go` + `**/*_test.go` and add each adaptor's mock subtree, `agent-native-go/internal/testutil`, and `github.com/stretchr/testify`.
    *   *Mocks isolation*: `mocks-usecases`, `mocks-calculator`, `mocks-updater`, and `mocks-external` each allow only `$gostd`, `github.com/stretchr/testify`, `agent-native-go/internal/entities`, their own mirrored production subtree, and their own mock subtree while denying sibling adaptors, sibling mocks, and `cmd`.

##### 5. `internal/tools/ci/arch/arch.go` (Modify)
*   **Type / Scope**: Architecture CLI (`map`, `inspect`, `render`, `check`), target ~400–550 lines.
*   **Proposed Changes**:
    *   *Cleanup & schema*: Remove `Layer`, `matchingLayers`, `Container.Packages`, `inspectDirSymbols`, `detectPackageName`, and duplicate `findModuleRoot`/`go.mod` helpers (use `shared`); update `Manifest` to drop `Layers` and `Container.Packages`, add `DocsConfig{RootAllowlist []string}` and `ExternalIOAllowlist []ExternalIOAllowEntry{Package, Reason}`, and decode with `KnownFields(true)`.
    *   *Types & JSON contract*: Remove `Layers` from `MapReport`/`InspectReport` and `Interfaces`/`Types` from `PackageSnapshot`; add `Containers []string`, `TotalPackages int`, and `Truncated bool` to `InspectReport`; define `CheckReport{OK bool, Diagnostics []Diagnostic}` (`json:"ok"`, `json:"diagnostics"` initialized to `[]Diagnostic{}` so JSON emits `[]` rather than `null`) with `Diagnostic` tags (`code`, `severity`, `subject`, `message`, `fix_hint`).
    *   *Derived membership & `inspect`*: Derive container package membership via `shared.LoadModulePackagesForTargets(root, shared.DefaultBuildTargets)` rooted at `container.Entrypoint`; update `Inspect` to support `--json`, return all owning containers for shared packages (or matching adaptors for a system ID), add `--limit` (default `50`), ignore Markdown headings inside fenced code blocks (```` ``` ```` and `~~~`), and return `extractDocSection` errors instead of swallowing them.
    *   *Diagram rendering*: Replace `--skip-png` with `--d2-only`; decode the pinned `d2` `X.Y.Z` version from `mise.toml` via `github.com/BurntSushi/toml`, trim leading `v` on the first whitespace token of `d2 --version` to verify exact match, run `d2 --layout=elk --theme=303 --pad=40 <src>.d2 <dst>.svg`, and insert `<!-- arch-d2-sha256: <hex> d2:<version> -->` immediately before `</svg>`.
    *   *Checks & `--json`*: Implement the 11 invariants in §4 (`MANIFEST_SCHEMA` through `TOOLCHAIN_CONFIG`), running manifest-independent checks (`TOOLCHAIN_CONFIG`, `DOC_POLICY`) even when `docs/arch.yaml` fails `MANIFEST_SCHEMA`:
        *   Use unfiltered `shared.LoadModulePackagesAST(root)` when checking `system_tests[]` in `PATTERN_EMPTY` and `SYSTEM_TEST_DIRECTIVE`, accepting `<binaryName>` or `dist/<binaryName>` on `// +ci:artifact`.
        *   Default `docs.root_allowlist` to `["README.md", "CONTRIBUTING.md", "AGENTS.md", "CHANGELOG.md"]` when omitted and validate `docs/` filenames against `^[a-z0-9]+(-[a-z0-9]+)*\.md$` for `DOC_POLICY`.
        *   In `TOOLCHAIN_CONFIG`, emit a diagnostic (never panic) on missing/malformed `mise.toml` and require `settings.idiomatic_version_file_enable_tools` to include `"go"`, no `[tools] go` entry, and exact `^\d+\.\d+\.\d+$` pins on `d2`, `golangci-lint`, and `gopls` (`"gopls"` or `"go:golang.org/x/tools/gopls"`, whether string or `{ version = "..." }` inline table).

##### 6. `internal/tools/ci/arch/arch_test.go` (Modify)
*   **Type / Scope**: Tier 1 deterministic meta-workflow eval suite (`MW-01`–`MW-04`, `MW-06`, `MW-07`, `MW-08` structural checks, `MW-13`, `MW-16`).
*   **Proposed Changes**:
    *   *Manifest-test isolation*: Migrate existing repo-manifest tests (`TestBuildMap_RepoManifest`, `TestInspect_ContainerSystemAndPackage`) to self-contained `t.TempDir()` fixtures so `go test ./internal/tools/ci/...` passes in Phase 1 before Phase 2 migrates live `docs/arch.yaml`.
    *   *Structural & drift mutation tests*: Cover orphan binary (`MW-01`), unmapped stdlib I/O + allowlist waiver (`MW-02`), per-pattern rename + broken anchor + fenced `#` heading (`MW-03`), stale `.d2` + tampered `.svg` SHA-256 + `d2` version bump (`MW-04`), empty `system_tests[]` or missing `+ci:depends_on`/`+ci:artifact` across custom-tagged files (`MW-06`), unwired adaptor reachability across all 4 targets (`MW-07`), disallowed root `.md` and non-`kebab-case.md` under `docs/` (`MW-08` structural checks), routine internal refactor zero-findings (`MW-13`), `KnownFields(true)` non-short-circuiting behavior, derived package counts, and `Inspect` multi-container + `--limit` truncation.
    *   *Toolchain hygiene tests*: Cover `MW-16` including `[tools] go` conflict, multiline array vs. inline-table parsing, partial semver rejection (`"2.9"`), missing `"gopls"` / `"go:golang.org/x/tools/gopls"`, and missing/malformed `mise.toml`.

##### 7. `internal/tools/ci/build/build.go` & `internal/tools/ci/build/build_test.go` (Modify / Create)
*   **Type / Scope**: Cross-compilation CLI and tests.
*   **Proposed Changes**: Replace the hardcoded `app`/`worker` list and local target slice with `shared.DiscoverRuntimeMains(root)` and `shared.DefaultBuildTargets`, extract `CrossCompileInDir(root string) error` (`CrossCompile()` calls `shared.FindModuleRoot()`) setting `cmd.Dir = root` and prefixing module-relative targets with `./` (`"./cmd/app"`, `"."`), and skip cleanly when zero runtime binaries exist. Add `build_test.go` covering discovered binary resolution, duplicate-basename failure, and zero-binary modules.

##### 8. `internal/tools/ci/plan/plan.go` & `internal/tools/ci/plan/plan_test.go` (Modify)
*   **Type / Scope**: Incremental CI planner and tests.
*   **Proposed Changes**:
    *   Replace hardcoded `cmd/app` / `cmd/worker` checks, `"agent-native-go/tests/system"` in `computeIncrementalPlan`, and local `findModuleRoot` with `shared.DiscoverRuntimeMains`, `shared.ReadGoMod`, and `shared.FindModuleRoot`.
    *   Call `affected.CollectAllChangedFilesUnfiltered(baseRef)` in `ComputePlan`, split results into `goOrArtifactFiles` (`.go`, `go.mod`, `go.sum`, `dist/`) and `configFiles` (`.golangci.yml`, `mise.toml`), and return `HasChanges: false` only when both slices are empty (`MW-14`).
    *   Pass `hasConfigChanges`, `modInfo.ModulePath`, and `runtimeMains` into `computeIncrementalPlan`: track `hasToolingOrConfig` separately from `hasUnitTests` when `hasConfigChanges` is true or an affected package lies under `<modPath>/internal/tools`, setting `PreBuildLinux: hasUnitTests || hasToolingOrConfig` without triggering `PreBuildDarwin`, `PreBuildWindows`, or `CompileBinaries`.
    *   Update `TestFilterCodeFiles` and add tests in `plan_test.go` covering `MW-14`, `.golangci.yml` and `mise.toml` edits (including on a root `"."` `package main` fixture), `internal/tools/ci/arch` edits, `wire.go` edits, and dynamic binary detection.

##### 9. `internal/tools/ci/affected/affected.go` & `internal/tools/ci/affected/affected_test.go` (Modify)
*   **Type / Scope**: Affected package analyzer and `test-affected` runner.
*   **Proposed Changes**:
    *   Replace duplicated `git rev-parse --show-toplevel` calls with `shared.FindModuleRoot()`.
    *   Keep absolute paths across `affected.go`: extract `CollectAllChangedFilesUnfiltered(baseRef string) ([]string, error)` (for `plan.go`) while retaining `.go` / `go.mod` / `go.sum` / `dist/` filtering in `CollectAllChangedFiles` (preserving `FindAffectedPackages` and `computeAffectedPackages`).
    *   Update `NewTestCmd` (`test-affected`) to execute tests on affected `internal/tools/...` packages instead of skipping them.
    *   Fix `TestFindAffectedPackages_IncludesModifiedUnstagedFiles` (`affected_test.go:41–46`) to create and restore a temporary unstaged modification (or run against a temp git repo) instead of assuming an already-dirty worktree, and add regression tests for `wire.go` and `internal/tools/ci/arch` edits.

##### 10. `internal/tools/ci/root.go` (Modify — Part 1) & `internal/tools/ci/wirecheck_test.go` (Create)
*   **Type / Scope**: Root `ci` Cobra CLI wiring and `MW-15` unit tests.
*   **Proposed Changes**:
    *   Add `wire` and `wire-check` subcommands calling `shared.DiscoverWirePackages(root)` and executing `go tool github.com/google/wire/cmd/wire` (or `... wire diff`) with `cmd.Dir = root` and `./`-prefixed package paths (`"./cmd/app"`, `"."`), exiting `0` when zero Wire packages exist.
    *   Update `root.go`'s `Long` help text from `(go vet, go test)` to `(golangci-lint, go test)`, keeping `checkimports.NewCmd()` registered until Phase 2 Step 1 verifies `.golangci.yml` parity.
    *   Add `wirecheck_test.go` (`MW-15`) asserting exit `0` on synced `t.TempDir()` `wire.go`/`wire_gen.go` fixtures and non-zero exit with non-empty diff output when out of sync.

#### Phase 2: Live-Baseline RED Gate Execution & Remediation (`BL-04` -> `BL-01`–`BL-03`)

##### Step 1: `BL-04` RED -> GREEN, Boundary Linter Cutover, & Manifest Schema Prep

###### 11. `mise.toml` (Modify)
*   **Type / Scope**: Toolchain configuration and task runner.
*   **Proposed Changes**:
    *   *RED proof & toolchain pins*: Verify `TOOLCHAIN_CONFIG` fails RED on current `go = "1.24"`, then add `[settings] idiomatic_version_file_enable_tools = ["go"]`, remove `[tools] go = "1.24"`, remove `"npm:@mermaid-js/mermaid-cli"`, and pin `d2 = "0.9.0"`, `golangci-lint = "2.9.0"` (minimum v2.9.x for Go 1.26), and `"go:golang.org/x/tools/gopls" = "0.23.0"`.
    *   *Lint & Wire tasks*: Point `lint` at `golangci-lint run ./...`, `check:imports` at `golangci-lint run --enable-only=depguard ./...`, remove duplicate `check:imports` from `ci:pre-build-test` `depends` (keeping `lint` and `check:api`), point `wire` at `go run ./internal/tools/ci wire`, and add `wire:check` (`go run ./internal/tools/ci wire-check`).
    *   *Diagrams, docs & hooks*: Update `deps:graph` (description and `run`) to emit `dist/graphs/deps.{mmd,md}` without `mmdc`, update `arch:render` and `arch:check` descriptions, and add `hooks:install` (`git config core.hooksPath .githooks`).

###### 12. `internal/tools/ci/root.go` (Modify — Part 2), `internal/tools/ci/depguard_test.go` (Create), & `internal/tools/ci/checkimports/{checkimports.go,checkimports_test.go}` (Delete)
*   **Type / Scope**: Retire custom import checker and lock `MW-05` parity under `golangci-lint`.
*   **Proposed Changes**: Verify `mise run check:imports` reproduces all 14 `checkimports.go` rules (plus `internal-unregistered` and `adaptors-unregistered`), remove `checkimports` from `root.go`, delete `internal/tools/ci/checkimports/`, and add `depguard_test.go` (`MW-05`) copying mutated packages into `t.TempDir()` and running `golangci-lint run --enable-only=depguard`.

###### 13. `docs/arch.yaml` (Modify — Step 1 Schema Prep; Step 3 `BL-01` Update)
*   **Type / Scope**: C4 L1/L2 architecture manifest.
*   **Proposed Changes**: In Step 1, remove `layers:` and all `containers[].packages[]` lists, add `docs.root_allowlist` and `external_io_allowlist: []`, and add `internal/dependencies` to `systems[id=host-os].adaptors` (since `resolver.go` runs `os/exec` host `PATH` probes and is already reachable from `cmd/app` via `external/matlab`, preventing false `UNMAPPED_EXTERNAL_IO` failures), while leaving `internal/adaptors/external/claudecode` unwired, `CI_CONSIDERATIONS.md` intact, and `.png`/LikeC4 diagrams intact. In Step 3 (after `BL-01` wiring), remove `internal/adaptors/calculator/vibe` from `systems[id=claude].adaptors`.

##### Step 2: `BL-01`–`BL-03` Live-Baseline RED Proof Checkpoint

*   Run `mise run arch:check -- --json` while `BL-01`–`BL-03` remain unfixed and confirm `UNREACHABLE_ADAPTOR` (`internal/adaptors/external/claudecode`), `DOC_POLICY` (`CI_CONSIDERATIONS.md`), and `DIAGRAM_STALE` (missing `.svg`) fail RED with non-empty `FixHint`s; pair with the manual fresh-agent Tier 3 prose audit on `CI_CONSIDERATIONS.md` and `docs/architecture.md` against `internal/tools/ci/root.go` and `.github/workflows/ci.yml`.

##### Step 3: `BL-01`–`BL-03` GREEN Remediation

###### 14. `internal/adaptors/calculator/calculator.go`, `internal/adaptors/calculator/vibe/{claude.go,vibe.go,vibe_test.go}`, & `.golangci.yml` (Modify)
*   **Type / Scope**: Vibe calculator adaptor decoupling and `BL-01` GREEN remediation.
*   **Proposed Changes**: Delete `NewClaudeDefault`, `NewClaudeWithPath`, `binPath`, and duplicate `os/exec`/`dependencies` execution code from `vibe/claude.go` so `ClaudeEngine` delegates only to injected `ClaudeClient` (returning `fmt.Errorf("claude client not initialized")` when `e.client == nil`); update `vibe.New(claudeClient ClaudeClient) *RouterEngine` for Wire while adding `vibe.NewDefault() *RouterEngine` (passing `nil` to `NewClaude`, mirroring `matlab.NewDefault()`) and updating `calculator.go:44` (`calculator.New()`) to `vibe.NewDefault()`; remove the temporary `agent-native-go/internal/dependencies` entry from `adaptor-calculator-prod` in `.golangci.yml`; and remove the obsolete missing-binary test on `ClaudeEngine` in `vibe_test.go`.

###### 15. `cmd/app/wire.go` & `cmd/app/wire_gen.go` (Modify)
*   **Type / Scope**: Compile-time DI wiring for `cmd/app`.
*   **Proposed Changes**: Import `agent-native-go/internal/adaptors/external/claudecode` in `cmd/app/wire.go`, add `claudecode.NewClient` and `wire.Bind(new(vibe.ClaudeClient), new(*claudecode.Client))` to `CalculatorSet`, and regenerate `cmd/app/wire_gen.go` via `mise run wire`.

###### 16. `CI_CONSIDERATIONS.md` (Delete) & `docs/ci-setup.md` (Create)
*   **Type / Scope**: Multi-platform CI setup documentation (`BL-02` GREEN).
*   **Proposed Changes**: Delete root `CI_CONSIDERATIONS.md` and create lowercase `docs/ci-setup.md` preserving TeamCity Build Chain, agent cache, GitLab CI DAG, and GitHub Actions setup instructions updated to match the vendor-neutral `ci plan --json` + `mise` contract (zero false `TEAMCITY_VERSION`/`GITHUB_ACTIONS`/`##teamcity`/`dorny/paths-filter` claims).

###### 17. `docs/diagrams/c4-{context,containers}.{d2,svg}` (Modify/Create) & `docs/diagrams/c4-{context,containers}.png` (Delete)
*   **Type / Scope**: Committed D2 diagram sources and SVG outputs (`BL-03` GREEN).
*   **Proposed Changes**: Run `mise run arch:render` to regenerate `.d2` sources and `.svg` outputs with embedded `<!-- arch-d2-sha256: <hex> d2:<version> -->` markers; delete `c4-context.png` and `c4-containers.png`.

###### 18. `docs/likec4/model.c4`, `docs/likec4/views.c4`, `docs/likec4/rendered/*.png` (Delete)
*   **Type / Scope**: Retired LikeC4 prototype (`BL-03` GREEN).
*   **Proposed Changes**: Delete the entire `docs/likec4/` directory.

###### 19. `docs/architecture.md` (Modify)
*   **Type / Scope**: Human-facing C4 L1/L2 architecture guide (`BL-03` GREEN).
*   **Proposed Changes**: Update `PNGs` and image links to `SVGs` (`.svg`), align prose to `.golangci.yml` (`depguard`) and CI `arch check`, update `ci` subcommands (`wire`, `wire-check`; drop `check-imports`), document `internal/dependencies` under Host OS binary resolution and remove `vibe` as a direct Claude caller, standardize `mise run arch:inspect -- <target>`, note the `.golangci.yml` module-rename / new-subtree checklist, and link `./ci-setup.md`.

##### Step 4: Regression Lock-In
*   Confirm all Tier 1 checks (`arch_test.go`, `depguard_test.go`, `wirecheck_test.go`, `shared/ast_test.go`, `plan_test.go`, `affected_test.go`, `build_test.go`) remain active under `go test ./internal/tools/ci/...` with zero permanent waivers.

#### Phase 3: CI Pipelines, Git Hooks, Ignore/Diff Attributes, and Agent/Onboarding Docs

##### 20. `.gitignore` (Modify) & `.gitattributes` (Create)
*   **Type / Scope**: Git tracking and PR diff display config.
*   **Proposed Changes**: Update `.gitignore` to replace `!docs/diagrams/*.png` and `!docs/likec4/rendered/*.png` with `!docs/diagrams/*.svg`. Create `.gitattributes` marking `docs/diagrams/*.svg linguist-generated=true` so rendered SVGs collapse in PR diffs.

##### 21. `.rgignore` (Create)
*   **Type / Scope**: Ripgrep search ignore rules for agents.
*   **Proposed Changes**: Ignore `*.svg` so ripgrep-based search tools skip SVG XML and embedded base64 font blocks.

##### 22. `.github/workflows/ci.yml` (Modify)
*   **Type / Scope**: GitHub Actions pipeline.
*   **Proposed Changes**:
    *   Pin `jdx/mise-action@924e7c586e33d7d4bae9c14e26c5d22e2beb6e78 # v5.3.0`, add Go module/build caching (`actions/cache@v4` with cross-OS `GOCACHE: ${{ runner.temp }}/go-build` and `GOMODCACHE: ${{ runner.temp }}/go-mod` keyed on `${{ runner.os }}-go-${{ hashFiles('go.sum') }}`), and set `MISE_NOT_FOUND_AUTO_INSTALL=false` plus `MISE_DISABLE_TOOLS=d2,golangci-lint,go:golang.org/x/tools/gopls` on `plan`, `build-binaries`, and `post-build-*` (`d2,go:golang.org/x/tools/gopls` on `pre-build-*`).
    *   Inside `plan`, move `CI_BASE_REF: ${{ github.base_ref || 'main' }}` onto `Compute CI Execution Plan`, compile `/tmp/ci` once, run `/tmp/ci plan --json > plan.json`, run `/tmp/ci arch check` with `continue-on-error: true`, and declare `arch_ok: ${{ steps.arch.outcome == 'success' }}` in `jobs.plan.outputs`.
    *   Add a Linux-only step running `mise run wire:check` inside `pre-build-linux`.
    *   Gate `build-binaries` on `needs.plan.result == 'success' && needs.plan.outputs.arch_ok == 'true' && needs.plan.outputs.build_binaries == 'true'`.
    *   Update `ci-gate` to require `needs.plan.result == 'success'` and `needs.plan.outputs.arch_ok == 'true'` before allowing `has_changes == 'false'` to pass.
    *   Replace hardcoded binary `chmod` globs in `post-build-linux` and `post-build-darwin` by dynamically setting executable permissions on binaries in `dist/` (excluding `checksums.sha256`).

##### 23. `.gitlab-ci.yml` (Modify)
*   **Type / Scope**: GitLab CI pipeline.
*   **Proposed Changes**:
    *   Set `MISE_NOT_FOUND_AUTO_INSTALL: "false"` and `MISE_DISABLE_TOOLS: "d2,golangci-lint,go:golang.org/x/tools/gopls"` at pipeline level (`"d2,go:golang.org/x/tools/gopls"` on `pre-build:*`).
    *   Inside `plan`, compile `/tmp/ci` once, run `/tmp/ci plan --json`, run `/tmp/ci arch check` capturing exit code into `ARCH_OK=true|false` in `plan.env`, exit `0` so downstream jobs receive `plan.env`, and set `artifacts: when: always`.
    *   Add `pre-build:linux`, `pre-build:darwin`, and `pre-build:windows` to `build:cross-compile`'s `needs:`; replace broken `dotenv`-in-`rules:` syntax with `script:` early-exit guards on `[ "$RUN_..." != "true" ]` (and `[ "$ARCH_OK" != "true" ]` on `build:cross-compile` and `system-test:*`); run `mise run wire:check` in `pre-build:linux`; document in comments that zero-runner skipping requires generated child pipelines (`Future Improvements`).
    *   Change `ci-gate` from `when: always` to `when: on_success` with `needs:` on all upstream jobs (`plan`, `pre-build:*`, `build:cross-compile`, `system-test:*`) and assert `[ "$ARCH_OK" = "true" ] && [ -n "$HAS_CHANGES" ]` in `script:`.
    *   Replace hardcoded binary `chmod` globs in `system-test:linux` and `system-test:darwin` by dynamically setting executable permissions on binaries in `dist/` (excluding `checksums.sha256`).

##### 24. `.githooks/pre-commit` (Create)
*   **Type / Scope**: Opt-in local git pre-commit hook (executable).
*   **Proposed Changes**:
    *   Inspect `git diff --cached --name-only`; exit `0` if no `*.go`, `*.md`, `docs/*`, `go.mod`, `go.sum`, `mise.toml`, or `.golangci.yml` paths are staged, and warn if staged paths also appear in `git diff --name-only`.
    *   Run `mise run arch:check`.
    *   When `.go` files or `.golangci.yml` are staged, resolve package directories via `git diff --cached --name-only --diff-filter=ACMR` filtered to existing dirs (`[ -d "$dir" ]`) and run `golangci-lint run --enable-only=depguard` on those `./$dir` paths (or `./...` if `.golangci.yml` itself is staged).
    *   Run `mise run wire:check` only when a staged directory matches `grep -ql '//go:build wireinject' "$dir"/*.go 2>/dev/null`.

##### 25. `AGENTS.md` (Modify)
*   **Type / Scope**: Agent entry-point instructions.
*   **Proposed Changes**:
    *   Enforce the pinned `gopls` navigation policy (dropping `go doc` fallback), standardize `mise run arch:inspect -- <target>`, update diagram references to `.d2`/`.svg` (instructing agents to skip `*.svg` and read `docs/arch.yaml`/`.d2`), and point `check:imports` at `golangci-lint run --enable-only=depguard ./...`.
    *   Document `mise run wire`, `mise run wire:check`, `mise run hooks:install`, optional wrapper shims, and the `.golangci.yml` module-rename / new-subtree registration checklist.

### Verification Plan

*   **Live-Baseline RED Phase (Phase 2 Steps 1–2)**:
    *   `BL-04`: Run `go run ./internal/tools/ci arch check --json` before editing `mise.toml` and assert `TOOLCHAIN_CONFIG` fires on `go = "1.24"` and missing tool pins.
    *   `BL-01`, `BL-02`, `BL-03`: After aligning `mise.toml`, retiring `checkimports`, and migrating `docs/arch.yaml`'s schema (Step 1), run `mise run arch:check -- --json` and assert `UNREACHABLE_ADAPTOR` (`internal/adaptors/external/claudecode`), `DOC_POLICY` (`CI_CONSIDERATIONS.md`), and `DIAGRAM_STALE` (missing `.svg`) fail RED with non-empty `FixHint`s naming the remediation command or file edit; run the manual fresh-agent Tier 3 prose audit on `CI_CONSIDERATIONS.md` and `docs/architecture.md` against `internal/tools/ci/root.go` and `.github/workflows/ci.yml`.
*   **Compilation & Build (GREEN)**:
    *   `mise run wire` followed by `mise run wire:check` (`MW-15`) exits `0` (and fails when `cmd/app/wire.go` is mutated without regenerating `wire_gen.go`).
    *   `mise run ci:build` cross-compiles discovered binaries (`app`, `worker`) for all 4 targets (`linux/amd64`, `darwin/arm64`, `darwin/amd64`, `windows/amd64`) and writes `dist/checksums.sha256`.
*   **Unit & Tier 1 Meta-Workflow Eval Suite (GREEN)**:
    *   `go test -v ./internal/tools/ci/...` passes all Tier 1 deterministic tests (`MW-01`–`MW-07`, `MW-08` structural checks, `MW-13`, `MW-15`, `MW-16`, `depguard_test.go`, `wirecheck_test.go`, `shared/ast_test.go`, `affected_test.go`, `build_test.go`, `plan_test.go`).
    *   `mise run test:all` passes all unit, integration, and system tests (`cmd/app`, `cmd/worker`, `internal/...`, `tests/system/...`).
*   **Static Analysis, Linting & Architecture Checks (GREEN)**:
    *   `mise run lint` (`golangci-lint run ./...`) exits `0` in `< 1s` warm.
    *   `mise run check:imports` exits `0` and fails (`MW-05` in `depguard_test.go`) when test mutations breach any of the 14 layer/test/leaf/mock rules, rename `go.mod`'s module path, add an unregistered `internal/*` or `internal/adaptors/*` subtree, or import an unapproved third-party SDK in core layers.
    *   `mise run arch:check` exits `0` with zero waivers; `mise run arch:map` and `mise run arch:inspect -- app` show live derived package counts excluding unwired packages.
    *   Vendor-neutrality check: `rg -n 'TEAMCITY_|GITHUB_|GITLAB_|##teamcity' internal/tools/ci` returns zero matches.
*   **Latency, CI Gate & Doc-Only PR Check**:
    *   Verify warm `arch check` (`< 1s`, `MW-13`) and `.githooks/pre-commit` (`< 2s`) on a single-file internal refactor exit `0` without triggering `mise run wire:check`.
    *   Verify `go run ./internal/tools/ci plan --json` returns `"has_changes": false` on a prose-only edit to `docs/architecture.md` (`MW-14`), returns `.builds.pre_build_linux == true` and `.builds.compile_binaries == false` on `.golangci.yml`, `mise.toml`, or `internal/tools/ci/arch` edits (even on root `"."` `package main` fixtures), sets both `.builds.pre_build_linux == true` and `.builds.compile_binaries == true` on `cmd/app/wire.go` edits, and verify `ci-gate` logic via shell harness tests feeding failing `plan` / `arch_ok` / upstream job states into the gate script.
*   **Offline Tier 2 Benchmark (Post-Implementation Follow-Up)**:
    *   Run `MW-10`–`MW-12` across Config A (`AGENTS.md` only), Config B (`AGENTS.md` + `arch` CLI + `gopls`), and Config C (Config B + `.githooks/pre-commit` / `Stop` hook / `arch-sync` skill) on temp worktrees (capped at `<= 3` runs/config, `<= $10` / `<= 500k` tokens) to determine whether optional wrapper shims are warranted.

---

<!-- Provenance: Indicates initial structural drafting via the Elephant-Goldfish Model (EGM). -->

*Drafted with the Elephant-Goldfish Model (EGM)*
