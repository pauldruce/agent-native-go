# Agentic Workflow Overview

This guide explains how repository documents and Go tooling control agentic workflows.

Agents lose reliability when they guess structure or read stale prose. This repository prevents drift through a strict separation between **declared intent** and **derived verification**.

## Core Principle: Single Authority per Fact

Each architectural fact lives in one authoritative source. Other files reference that source or generate views from it.

| Concern | Single Authority | Verification or Consumer |
| :--- | :--- | :--- |
| Agent rules and CLI workflow | [AGENTS.md](../AGENTS.md) | Pre-commit and CI gates; human and AI contributors |
| System, container, and doc policy manifest | [arch.yaml](arch.yaml) | `mise run arch:check`, `mise run arch:map` |
| C4 system narrative and layer intent | [architecture.md](architecture.md) | Anchor checks against `#section` targets in `arch.yaml` |
| Clean Architecture import rules | [.golangci.yml](../.golangci.yml) | `mise run lint` (`depguard`), `depguard_test.go` |
| Rendered architecture diagrams | `docs/diagrams/*.d2` and `.svg` | `mise run arch:render`, SHA/version markers checked by `arch:check` |
| Build, test, and Wire DI impact graphs | Go source AST + `+ci:*` build tags | `mise run ci:plan`, `mise run wire:check`, `mise run test` |

Because `arch.yaml` declares no package lists and no layer graphs, routine code refactoring never forces manual YAML updates.

## System Flow

The diagram below shows how static declarations combine with Go AST analysis during development and CI.

```mermaid
flowchart LR
  archYaml["docs/arch.yaml (Manifest)"] --> archCheck["arch:check"]
  archDoc["docs/architecture.md (Narrative)"] --> archCheck
  d2Files["docs/diagrams/*.d2 and .svg"] --> archCheck
  goSrc --> archCheck
  goSrc["Go AST and +ci:* Directives"] --> orient
  goSrc --> ciPlan["ci:plan and wire:check"]
  archCheck --> gate["Pre-commit and CI Gate"]
  ciPlan --> gate
  lintCheck --> gate
  depRules[".golangci.yml (depguard)"] --> lintCheck["lint (depguard)"]
  goSrc --> lintCheck
  agents["AGENTS.md (Rules)"] --> orient["arch:map and arch:inspect"]
```

## How Agentic Workflows Behave

### 1. Fast Orientation Without Exhaustive Reads (`MW-09`, `MW-10`)

1. Read [AGENTS.md](../AGENTS.md) at session start.
2. Run `mise run arch:map` to obtain container counts, entrypoints, and system test targets.
3. Run `mise run arch:inspect -- <id>` to list owned packages, `files`, `imports`, and documentation excerpts.
4. Query symbol definitions and callers with `mise exec -- gopls ...` instead of grepping mocks or SVGs.

Agents skip `mockery_mocks_test.go` and generated SVG files via `.rgignore`, while `arch:map` and `arch:inspect` surface real entrypoints and production packages.

### 2. Controlled Edits Inside Boundaries (`MW-05`, `MW-13`, `MW-15`)

- **Internal refactoring (`MW-13`)**: Editing or moving packages inside an owned container creates zero `arch:check` errors.
- **Layer enforcement (`MW-05`)**: `.golangci.yml` `depguard` blocks forbidden imports across `entities`, `usecases`, `adaptors`, and isolated leaf helpers (`pkg/`, tools, test helpers), while Go's `_test.go` visibility isolates generated mocks.
- **Wiring sync (`MW-15`)**: Editing `wire.go` without running `mise run wire` fails `mise run wire:check` in pre-commit and CI gates.

### 3. Drift Prevention Across Entrypoints, IO, and Docs (`MW-01`–`MW-04`, `MW-06`–`MW-08`)

`mise run arch:check` reads all Go files in the module and rejects drift before commit:

- New `cmd/*` `package main` files or non-runtime tools require an explicit entrypoint mapping in `docs/arch.yaml`.
- Unapproved external I/O imports (`os/exec`, `net/http`, `net`) outside `external_io_allowlist` or unmapped containers fail validation.
- Renamed `#section` headings in [architecture.md](architecture.md) fail `DOC_ANCHOR` checks.
- Hand-edited `.svg` files or stale `.d2` diagrams fail content hash and `d2` version checks.
- Misnamed Markdown files fail `DOC_POLICY` (`kebab-case.md` under `docs/`, allowlisted root names only).

### 4. Incremental CI Execution (`MW-11`, `MW-12`, `MW-14`, `MW-16`)

- **Doc-only edits (`MW-14`)**: `mise run ci:plan` emits `HasChanges: false` and skips Go compilation and runtime tests while still enforcing `arch:check`.
- **Target-specific diffs**: `affected` walks the Go import graph plus `+ci:depends_on` and `+ci:artifact` directives so unrelated `cmd/*` binaries and system suites do not run.
- **Pre-commit and CI parity (`MW-11`, `MW-12`)**: The Git pre-commit hook checks partial staging, root doc rules, `arch:check`, `lint`, and `wire:check` locally in under two seconds before CI runs.

## Five-Minute Live Demo Script

Run these commands in order from the repository root to demonstrate the full control loop:

1. Show the declared architecture narrative and manifest:
   - Inspect [AGENTS.md](../AGENTS.md) and [arch.yaml](arch.yaml).
2. Orient like a new agent:
   ```sh
   mise run arch:map
   mise run arch:inspect -- app
   ```
   Confirm derived package counts, owned files, and linked doc excerpts.
3. Verify all 11 static invariants and doc policies:
   ```sh
   mise run arch:check
   ```
   Confirm exit status `0` and `[OK]` output.
4. Preview incremental CI impact for your working tree:
   ```sh
   mise run ci:plan
   ```
   Confirm which stages activate based on actual file changes.
5. Run the deterministic meta-workflow evaluation suites:
   ```sh
   go test -v ./internal/tools/ci/arch -run TestCheck_MetaWorkflowEvals
   go test -v ./internal/tools/ci -run TestRunWireAndWireCheck_MW15
   ```
   Read [meta-test-walkthrough.md](meta-test-walkthrough.md) for the full failure-injection test catalog.
