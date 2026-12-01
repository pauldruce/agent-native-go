# Agentic Workflow Overview

This guide explains how repository documents and Go tooling control agentic workflows by separating **declared intent** from **derived verification**.

## Core Principle: Single Authority per Fact

Each architectural fact lives in one authoritative source; other files reference it or generate views from it.

| Concern | Single Authority | Verification or Consumer |
| :--- | :--- | :--- |
| Agent rules and CLI workflow | [AGENTS.md](../AGENTS.md) | Pre-commit and CI gates; human and AI contributors |
| System, container, and doc policy manifest | [arch.yaml](arch.yaml) | `mise run arch:check`, `mise run arch:map` |
| C4 system narrative and layer intent | [architecture.md](architecture.md) | Anchor checks against `#section` targets in `arch.yaml` |
| Clean Architecture import rules | [.golangci.yml](../.golangci.yml) | `mise run lint` (`depguard`), `depguard_test.go` |
| Rendered architecture diagrams | `docs/diagrams/*.d2` and `.svg` | `mise run arch:render`, SHA/version markers checked by `arch:check` |
| Build, test, and Wire DI impact graphs | Go source AST + `+ci:*` build tags | `mise run ci:plan`, `mise run wire:check`, `mise run test` |

## System Flow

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

- **Fast orientation (`MW-09` Tier 1 `arch:map`/`arch:inspect`, `MW-10` Tier 2)**: Agents follow [AGENTS.md](../AGENTS.md) (`arch:map`, `arch:inspect`, and `gopls`), while `.rgignore` hides `mockery_mocks_test.go` and generated `.svg` files.
- **Boundary and wiring enforcement (`MW-05`, `MW-13`, `MW-15`)**: Internal refactors emit zero `arch:check` noise (`MW-13`), `depguard` enforces layer boundaries (`MW-05`), and `wire:check` detects stale `wire_gen.go` (`MW-15`).
- **Drift prevention (`MW-01`–`MW-04`, `MW-06`–`MW-08`)**: `arch:check` validates entrypoints, watched stdlib I/O (`os/exec`, `net/http`, `net`, `database/sql`), `#section` anchors, `.d2`/`.svg` hashes, and `kebab-case.md` / root doc allowlists.
- **Incremental CI & gate parity (`MW-11`/`MW-12` Tier 1 gate tests & Tier 2 evals, `MW-14`, `MW-16`)**: `ci:plan` skips Go builds on doc-only edits (`MW-14`), `affected` narrows system tests via `+ci:*` directives, and pre-commit mirrors CI gates locally (see [meta-test-walkthrough.md](meta-test-walkthrough.md)).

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
