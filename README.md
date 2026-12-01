# agent-native-go

A Go repository template with enforced Clean Architecture boundaries, live diagram sync, and incremental CI tooling.

## How This Repository Works

This project separates repository knowledge into two layers:

- **Static intent**: [AGENTS.md](AGENTS.md), [arch.yaml](docs/arch.yaml), [architecture.md](docs/architecture.md), and [.golangci.yml](.golangci.yml) define boundaries and rules.
- **Deterministic checks**: Go tooling under `internal/tools/ci` inspects AST imports, Wire DI files, git diffs, and D2 diagrams directly.

Documentation never duplicates AST facts such as package lists or import graphs. Agents run CLI queries to read live structure before editing code.

## Quick Start

Run commands through [mise](mise.toml) after cloning the repository.

```sh
mise run doctor                # Check local toolchain and Go environment
mise run arch:map              # Print repository architecture map and package counts
mise run arch:inspect -- app   # Inspect one container or external system
mise run arch:check            # Validate all docs, diagrams, IO, and tags
mise run test                  # Run affected unit and integration tests
mise run ci:plan               # Preview incremental CI stages from git diff
```

## Documentation Index

| Document | Purpose |
| :--- | :--- |
| [AGENTS.md](AGENTS.md) | Navigation workflow, verification commands, and architecture rules for coding agents. |
| [agentic-workflow-overview.md](docs/agentic-workflow-overview.md) | System map, single-authority boundaries, agentic workflow loop, and live demo script. |
| [meta-test-walkthrough.md](docs/meta-test-walkthrough.md) | Walkthrough of `MW-01` through `MW-16` and `BL-01` through `BL-04` across CI test suites. |
| [architecture.md](docs/architecture.md) | C4 context and container prose, Clean Architecture rules, and system test coupling. |
| [arch.yaml](docs/arch.yaml) | Machine-readable architecture manifest for containers, external systems, and doc policy. |
| [ci-setup.md](docs/ci-setup.md) | Five-stage incremental pipeline contract for GitHub Actions, GitLab CI, and TeamCity. |
| [local-environment.md](docs/local-environment.md) | Project-local `.private/` cache layout, sandbox exclusions, and `gopls` MCP plugin setup. |
| [codebase-cleanup-plan.md](docs/plans/codebase-cleanup-plan.md) | Completed codebase audit and cleanup workstream plan. |
| [meta-workflow-evals.md](docs/designs/meta-workflow-evals.md) | Historical three-tier meta-workflow evaluation matrix and empirical rollout design. |
