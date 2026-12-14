# AGENTS.md

Compact navigation map for agents working in `agent-native-go`.

## Live Architecture & Doc Navigation

Do not guess package layouts or maintain static L3/L4 tables—query C4 docs for L1/L2 orientation and use pinned `gopls` for live L3/L4 Go navigation (`rg` only for non-Go files or mid-refactor broken syntax; no `go doc` fallback):

| Goal | Command |
| :--- | :--- |
| C4 L1/L2 overview + derived package counts | `mise run arch:map` (add `-- --json` for JSON) |
| Living specs, linked `+ci:spec` tests & active EPs | `mise run spec:map` (add `-- --json` for JSON) |
| Inspect a container, external system, or Go package | `mise run arch:inspect -- <app\|worker\|ci\|matlab\|claude\|pkg-path>` (lists both `files:` and `tests:`) |
| Regenerate committed D2 C4 sources & SVGs from `docs/arch.yaml` | `mise run arch:render` |
| Verify manifest, doc anchors/naming, SVG freshness, reachability & toolchain | `mise run arch:check` |
| L3/L4 symbol lookup, call hierarchy & implementations | Pinned `gopls` (`gopls mcp`, or `mise exec -- gopls workspace_symbol\|definition\|implementation\|references\|symbols`); `rg` for non-Go files |
| Full dependency tree / graph | `mise run deps` or `mise run deps:all` |

- High-level human context & C4 guide: [`docs/architecture.md`](docs/architecture.md)
- Machine-readable C4 & doc-policy manifest: [`docs/arch.yaml`](docs/arch.yaml)
- Committed D2 sources (read these rather than `*.svg`): [`docs/diagrams/c4-context.d2`](docs/diagrams/c4-context.d2), [`docs/diagrams/c4-containers.d2`](docs/diagrams/c4-containers.d2)
- Local environment & cache details: [`docs/local-environment.md`](docs/local-environment.md)
- Review rubric & harness ADR: [`docs/review-rubric.md`](docs/review-rubric.md), [`docs/adr-agent-harness-guards.md`](docs/adr-agent-harness-guards.md), [`docs/adr-spec-lifecycle-proof.md`](docs/adr-spec-lifecycle-proof.md)

## Build, Test & Verification Commands

| Action | `mise` Command | Direct Command |
| :--- | :--- | :--- |
| Lint (`standard` + `depguard` + checks) | `mise run lint` | `golangci-lint run ./...` |
| Enforce import boundaries | `mise run check:imports` | `golangci-lint run --enable-only=depguard ./...` |
| Check architecture & doc drift | `mise run arch:check` | `go run ./internal/tools/ci arch check` |
| Check `pkg/` API breaks | `mise run check:api` | `go run ./internal/tools/ci check-api` |
| Check unreachable functions | `mise run check:deadcode` | `go tool deadcode -test ./...` |
| Check Wire DI freshness | `mise run wire:check` | `go run ./internal/tools/ci wire check` |
| Regenerate Wire DI | `mise run wire` | `go run ./internal/tools/ci wire` |
| Compute CI execution plan | `mise run ci:plan` | `go run ./internal/tools/ci plan` |
| Test affected packages | `mise run test` | `go run ./internal/tools/ci affected test` |
| Run all tests (unit + system) | `mise run test:all` | `go test -v ./...` |
| Cross-compile runtime binaries | `mise run ci:build` | `go run ./internal/tools/ci build` |
| Run post-build system tests | `mise run ci:post-build-test` | `go run ./internal/tools/ci post-build-test` |
| Diagnose external CLIs | `mise run doctor` | `go run ./internal/tools/ci doctor` |
| Regenerate mocks | `mise run mocks:generate` | `go run ./internal/tools/ci codegen clean --mocks && go tool github.com/vektra/mockery/v3` |
| Check mock freshness | `mise run mocks:check` | `go run ./internal/tools/ci codegen mocks-check` |
| Install opt-in pre-commit hook | `mise run hooks:install` | `git config core.hooksPath .githooks` |

## Agent Rules

1. **Query before reading broadly**: Start with `mise run arch:map` and `mise run arch:inspect -- <target>` (which lists every package's production `files:` and `tests:`), then use `mise exec -- gopls` (`implementation`, `references`, `workspace_symbol`) to follow only the exact symbols and test files needed. Skip reading `*.svg` files directly; read `docs/arch.yaml` and `docs/diagrams/*.d2` instead.
2. **Behavioral ground truth**: Treat co-located `*_test.go` files and `tests/system/...` as authoritative specs.
3. **Architecture & vendor-neutrality**: Run `mise run check:imports` and `mise run arch:check` after structural changes (`mise run wire:check` after editing `wire.go`). `internal/tools/ci` must stay vendor-neutral (zero `TEAMCITY_*`, `GITHUB_*`, `GITLAB_*`, or `##teamcity` strings).
4. **Keep docs & diagrams synced**: Whenever adding or removing runtime `package main` binaries, external I/O systems, or adaptors, update `docs/arch.yaml` and `docs/architecture.md`, then run `mise run arch:render && mise run arch:check`.
5. **Module-rename & new-subtree checklist**: When cloning this template under a new `go.mod` module path or adding any `internal/*` / `internal/adaptors/*` subtree, update both the `allow:` prefixes and intra-module `deny:` prefixes in [`.golangci.yml`](.golangci.yml), then run `mise run check:imports`.
6. **EP triage (features vs. bug fixes)**: Bug fixes, internal refactors, tests, and chores go straight to code and tests. New user-facing capabilities, CLI flags/output formats, external backends, or contract changes require drafting a concise EP in `docs/eps/<prefix>-<number>-<slug>.md` (e.g. `gh-2-history-limit.md`, `eng-142-history-limit.md`) or `docs/eps/YYYY-MM-DD-<slug>.md` for ticketless spikes (`status: draft`; see [`docs/adr-spec-lifecycle-proof.md`](docs/adr-spec-lifecycle-proof.md)) first—critically evaluate stakeholder suggestions for XY-problems or architectural violations and propose the cleanest design for review before coding. Once approved, implement with `// +ci:spec` tests using short semantic requirement IDs (`CALC-HISTORY-LIMIT` or `calc.history.limit`, max 40 chars), fold into `docs/specs/`, and archive (`status: folded` in `docs/eps/archive/`).
7. **GitHub workflow (queue, claim, review)**:
   - **Queue discovery**: Pick the next unblocked task via `gh issue list --search "is:issue is:open -is:blocked -linked:pr" --json number,title` (taking `p0` first if present).
   - **Claim immediately with a Draft PR**: As soon as you pick an issue, push a branch (with a draft EP or initial commit) and open a Draft PR (`gh pr create --draft`) with a Conventional Commit title (`feat(scope): ...`, `fix(scope): ...`) and `Fixes #<N>` / `Closes #<N>` in the body. This hides `#<N>` from `-linked:pr` immediately so other agents do not duplicate it; if an older open PR already links `#<N>`, close yours and pick the next issue.
   - **Review & completion**: For features requiring an EP, push the `status: draft` EP to the Draft PR and stop for review. When implementation and CI checks are complete, mark it ready with `gh pr ready` and stop for human review — never merge PRs yourself (squash-merging uses the PR title as `main`'s changelog and auto-closes `#<N>`, unblocking downstream `blocked-by` issues).

## Golden Principles

- **External CLI isolation**: External CLIs live in `internal/adaptors/external/<tool>` and resolve binaries via `internal/dependencies`; domain prompt framing stays in `internal/adaptors/<domain>`.
- **No silent error drops**: Never silence errors with `_ = ...` without a justified `//nolint:errcheck // reason` comment; CI tooling must fail closed.
- **Isolated tests**: Use `t.TempDir()` for filesystem and git tests; never write to or mutate the live working tree.
- **Test with generated mocks**: When a package has generated mocks, test orchestration and error paths against them rather than writing pass-through wrapper tests.
- **Never hand-edit generated files**: Regenerate mocks with `mise run mocks:generate` and Wire DI with `mise run wire`; verify with `mise run mocks:check` and `mise run wire:check`.
- **Small cohesive files**: Keep non-generated `.go` files `<= 600` lines; split cohesive concerns into sibling files in the same package.
