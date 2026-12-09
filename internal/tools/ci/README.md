# CI Orchestrator (`internal/tools/ci`)

Vendor-neutral Go CLI (`ci`) backing local `mise` tasks, pre-commit hooks, agent stop-hooks, and CI pipelines.

## Package Layout

Each cohesive domain command group lives in its own `internal/tools/ci/<pkg>` package exporting `NewCmd() *cobra.Command` (with nested verb subcommands rather than hollow wrapper packages) and co-located `*_test.go` tests:

| Package | CLI Command(s) | Responsibility |
| :--- | :--- | :--- |
| `affected` | `ci affected`, `ci affected test` | AST + git-diff impact analysis and unit test execution (`-race`) |
| `arch` | `ci arch <map\|inspect\|render\|check>` | C4 manifest, doc links/policy, D2/SVG freshness, reachability, file sizes |
| `build` | `ci build` | Cross-compile runtime `package main` binaries to `dist/` |
| `checkapi` | `ci check-api` | Detect breaking public API changes under `pkg/` |
| `codegen` | `ci codegen <clean\|mocks-check>` | Clean header-verified generated files; verify `mockery` freshness |
| `doctor` | `ci doctor` | Diagnose external CLI availability (`matlab`, `claude`, `agy`) |
| `plan` | `ci plan` | Emit vendor-neutral CI execution plan (`plan.json`) |
| `postbuild` | `ci post-build-test` | Run affected black-box system tests against `dist/` |
| `precommit` | `ci pre-commit` | Staged `arch`, `depguard`, and `wire check` hook |
| `specs` | `ci specs <map\|check>` | Living spec size/links, EP lifecycle/archive isolation, `+ci:spec` links |
| `stophook` | `ci stop-hook` | Fast agent-turn verification + one-shot editorial review nomination |
| `wire` | `ci wire`, `ci wire check` | Regenerate and verify Google Wire `wire_gen.go` files |
| `shared` | *(library only)* | AST/module discovery, env helpers, JUnit/CI reporting |

## Dependency Structure & Conventions

- **Leaf domain packages** depend only on `shared` (never on sibling command packages).
- **Orchestrator packages** (`plan`, `postbuild`, `precommit`, `stophook`) compose leaf packages instead of duplicating subprocess or AST logic.
- **Contract tests**: [`conventions_test.go`](./conventions_test.go) verifies that `root.go` registers each domain package 1:1 via `<pkg>.NewCmd()`, every subcommand package has co-located tests, and `tests/system/<bin>/` matches `cmd/<bin>/`.
