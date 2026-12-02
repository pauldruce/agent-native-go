# Architecture

This document provides C4 Level 1 (System Context) and Level 2 (Containers) views for `agent-native-go`. The machine-readable manifest lives in [`docs/arch.yaml`](arch.yaml); D2 sources and SVGs are generated from it via `mise run arch:render` and verified locally and in CI via `mise run arch:check`.

For live Level 3/4 Go navigation, use pinned `gopls` (`gopls mcp` or `gopls` CLI). Use `mise run arch:map` or `mise run arch:inspect -- <container|system|package>` for L1/L2 orientation, doc links, and container package ownership.

## C4 Level 1: System Context

`agent-native-go` is a multi-binary Go CLI template paired with a vendor-neutral CI orchestration toolchain (`internal/tools/ci`).

- **End User / Operator** runs the compiled `app` CLI (multi-mode calculator, in-memory history, staged self-updater) and `worker` CLI (batch task processor) on Linux, macOS, or Windows.
- **Developer / CI Runner** (GitHub Actions, GitLab CI, TeamCity, or local terminal via `mise`) runs `internal/tools/ci` and `golangci-lint` to compute execution plans, enforce import and architecture boundaries, check public API diffs, cross-compile binaries, and execute affected unit/system tests.
- **External Systems / Local CLIs**:
  - **MATLAB CLI** (`matlab -nosplash -nodesktop -batch`): invoked as a subprocess by `internal/adaptors/external/matlab` for MATLAB expressions.
  - **Claude Code CLI** (`claude -p`): invoked as a subprocess by `internal/adaptors/external/claudecode` (`claudecode.Client`, bound to `vibe.ClaudeClient` in `cmd/app/wire.go`).
  - **Agy CLI** (`agy -p`): invoked as a subprocess by `internal/adaptors/external/agy` (`agy.Client`, bound to `vibe.AgyClient` in `cmd/app/wire.go`; default vibe backend unless `VIBE_BACKEND` overrides it).
  - **Host OS Filesystem & Terminal**: used for staged directory updates with rollback (`internal/adaptors/updater/filesystem`), OS-specific terminal formatting (`internal/adaptors/external/platform/display`), and host CLI binary discovery (`internal/dependencies`).
  - **Git & Go Toolchain** (`git`, `go`, optional `gotestsum`): invoked by `internal/tools/ci` for diff inspection, compilation, Wire checks, and test reporting.

> There are no external databases, message brokers, or HTTP/gRPC servers in this repository. Calculation history (`MemoryStore`) is held in memory per invocation.

![C4 Level 1: System Context](diagrams/c4-context.svg)

*Source: [`docs/diagrams/c4-context.d2`](diagrams/c4-context.d2)*

---

## C4 Level 2: Containers

The repository defines three runnable `package main` binaries (no separate datastore or broker containers):

| Container | Go Entrypoint | Purpose | Derived Scope |
| :--- | :--- | :--- | :--- |
| **`app` CLI** | `cmd/app` | Primary user-facing CLI (`calc`, `history`, `update`, `version`). Wired via Google Wire (`cmd/app/wire.go`). | Entrypoint import graph across `cmd/app`, `internal/usecases/app`, `internal/entities`, reachable adaptors, and `internal/dependencies` |
| **`worker` CLI** | `cmd/worker` | Minimal standalone batch CLI (`--task`, `--count`, `--version`) demonstrating multi-binary cross-compilation and isolated system testing. | Entrypoint import graph across `cmd/worker` and `internal/entities` |
| **`ci` Orchestrator** | `internal/tools/ci` | Vendor-neutral CI/dev CLI (`arch`, `plan`, `affected`, `test-affected`, `build`, `post-build-test`, `check-api`, `doctor`, `wire`, `wire-check`, `clean-generated`, `mocks-check`, `pre-commit`, `stop-hook`). | `internal/tools/ci/...` and `internal/dependencies` |

![C4 Level 2: Containers](diagrams/c4-containers.svg)

*Source: [`docs/diagrams/c4-containers.d2`](diagrams/c4-containers.d2)*

### Clean Architecture Layer Boundaries

`app` uses consumer-defined interfaces bound at compile time in `cmd/app/wire.go`. Layer import rules are enforced by `golangci-lint` v2 `depguard` in [`.golangci.yml`](../.golangci.yml) (`mise run lint` or `mise run check:imports`), while CI/doc alignment, reachability, and C4 external-I/O registration are verified by `mise run arch:check` (running in CI inside the `plan` stage):

- `internal/entities` has no internal dependencies.
- `internal/usecases/app` depends only on `internal/entities`.
- `internal/adaptors/{calculator,updater,external}` are isolated trees that cannot import each other or `internal/usecases`.
- Leaf isolation blocks `calculator/basic` from importing sibling engines and blocks `updater/verifier` from importing `updater/filesystem`.
- Production code (`pkg/...`, `cmd/...`, `internal/...`) cannot import `internal/tools/...` or `internal/testutil/...`; generated mocks live in co-located `mockery_mocks_test.go` (`_test` package) files isolated by the Go compiler.
- Unregistered `internal/*` and `internal/adaptors/*` subtrees are blocked by default until declared in `.golangci.yml`.

When instantiating this template under a new Go module path or adding a new `internal/*` / `internal/adaptors/*` subtree, update both the `allow:` prefixes and the intra-module `deny:` prefixes in [`.golangci.yml`](../.golangci.yml), then run `mise run check:imports`.

### Build Artifacts, CI Setup & System Test Coupling

`internal/tools/ci/build` discovers runtime `package main` binaries outside non-runtime directories and cross-compiles them for `linux/amd64`, `darwin/arm64`, `darwin/amd64`, and `windows/amd64` into `dist/` with `dist/checksums.sha256`.

Black-box system tests (`tests/system` for `app`, `tests/system/worker` for `worker`) execute compiled binaries as subprocesses and declare `// +ci:depends_on` and `// +ci:artifact` directives so AST analysis triggers only the affected binary's system tests. Multi-platform CI configuration details live in [`docs/ci-setup.md`](./ci-setup.md).
