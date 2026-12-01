# Codebase Cleanup Plan

Status: Completed. All workstreams (WS-1 through WS-6) have been executed, including the following user-approved additions from Section 5:
- Narrowed `.mockery.yml` to generate only actively used mocks.
- Extracted `agy` CLI execution into `internal/adaptors/external/agy/` (wired via `cmd/app/wire.go` and registered in `docs/arch.yaml` and `.golangci.yml`).
- Pruned unused `internal/testutil/requirements/` helpers.
- Replaced staged replacement with rollback-safe directory updates in `internal/adaptors/updater/filesystem/`.

## 1. Baseline and Summary

| Check | Result |
| :--- | :--- |
| `arch check`, `wire-check`, `check-api` | Pass |
| `go test ./...` (sandbox) | 22 of 24 packages pass. `internal/adaptors/external/matlab` and `internal/tools/ci` fail for environment reasons only: MATLAB cannot write `~/Library/Application Support/MathWorks`, `mise` cannot write `~/.local/state/mise`, and PATH `golangci-lint` is built with Go 1.25 (repo targets 1.26). |
| `golangci-lint` | Not run: PATH binary is too old. Run it through `mise` outside the sandbox. |
| Vendor-neutrality of `internal/tools/ci` | Pass (0 `TEAMCITY_*`, `GITHUB_*`, `GITLAB_*`, `##teamcity` strings) |

Agent docs are already lean: `AGENTS.md` is 48 lines and `README.md` is 37 lines. The main problems are stale design and walkthrough docs, one 1,620-line source file, and dead or duplicated code.

Top findings:

- `internal/tools/ci/arch/arch.go` has 1,620 lines. `Check()` alone has 274 lines. `arch_test.go` has 743 lines.
- `affected/affected_test.go` writes untracked files into the live repo.
- `affected.go` ignores `git diff` and `git status` errors, so CI can skip tests silently (fail-open).
- `plan.NewCmd` prints JSON when `--json=false` is given without `-o`. `ComputePlan` runs two AST walks and discards the result on `--all`.
- `+ci:` directive parsing is duplicated in `shared/ast.go` and `arch/arch.go`.
- `internal/usecases/app/app.go` ignores `strconv.Atoi` and `store.Save` errors, and prints each error twice.
- `tests/system` and `tests/system/worker` duplicate the binary-discovery harness.
- Dead singletons and wrappers in `calculator` and `updater`.
- Stale docs: legacy template names, `TOOLCHAIN_VERSION`/`TOOL_PIN` (real code is `TOOLCHAIN_CONFIG`), conflicting `MW-09`/`MW-11`/`MW-12` IDs, and a superseded design brief.

## 2. Context and Doc Pruning Plan

| File | Edit |
| :--- | :--- |
| `AGENTS.md` | Remove the aspirational "Stop hooks / arch-sync skills" clause. Match the `ci:plan` direct command to `mise.toml`. Target about 46 lines. |
| `README.md` | Fix the "forbidden edits" claim for `AGENTS.md`. Add `docs/local-environment.md` and `docs/plans/` to the index. |
| `docs/local-environment.md` | Replace the non-existent `go_symbol_references` with real offline tools (`go_diagnostics`, `go_file_context`, `go_package_api`, `go_rename_symbol`, `go_search`, `go_workspace`). Add `mcp.json` to the clone-rename checklist. |
| `docs/meta-test-walkthrough.md` | Use `TOOLCHAIN_CONFIG`. Add `database/sql` and the `codegen_test` and `precommit_test` packages. Reconcile `MW-09`, `MW-11`, `MW-12`. |
| `docs/agentic-workflow-overview.md` | Remove prose that repeats `AGENTS.md`, `architecture.md`, and the walkthrough. Keep the Mermaid flow and the demo script. Reconcile IDs. |
| `docs/designs/agent-native-go-architecture.md` | Delete (superseded by the `-design.md` file). |
| `docs/designs/agent-native-go-architecture-design.md`, `docs/designs/meta-workflow-evals.md` | Add an "implemented / historical" banner. Replace the legacy template name. |
| `docs/research/*.md` | Replace the legacy template name. Mark open choices as resolved (`depguard`). |
| `.agents/plugins/agent-native-go-gopls/plugin.json` | Restore the trailing newline (the only dirty tracked file). |

## 3. Prioritized Workstreams

| Batch | ID | Priority | Title |
| :--- | :--- | :--- | :--- |
| 1 | WS-1 | High | CI core fixes and shared helpers |
| 1 | WS-2 | High | App usecase, dependencies, leaf adaptor bugs |
| 2 | WS-3 | High | Decompose `arch` package and its tests |
| 2 | WS-4 | Medium | System-test harness dedupe and faster gate tests |
| 2 | WS-5 | Medium | Prune dead adaptor wrappers, fix leaky prompt |
| 3 | WS-6 | Low | Docs and agent-doc alignment (runs last) |

Batch 2 starts after Batch 1 is verified. WS-3 reuses `shared.ParseCIDirectives` from WS-1.

## 4. Subagent Task Specs

### WS-1 (High, Batch 1): CI core fixes and shared helpers

- **Goal:**
  - Add `shared.ParseCIDirectives(*ast.File)` and use it in `shared/ast.go:188-208`. Export it so WS-3 can replace the copy in `arch/arch.go:1038-1059`.
  - `affected/affected.go:208,226,237`: return errors from `git diff` and `git status` (fail closed).
  - `plan/plan.go`: fix the `--json=false` logic at L78-82. Skip `LoadModulePackagesAST` and `DiscoverRuntimeMains` when `isFull`. Remove the unused `allPkgs` parameter of `computeFullPlan`. Iterate `Imports` and `TestImports` separately at L229.
  - `affected/affected_test.go` L23-36 and L86-100: use `t.TempDir()` instead of writing into the live repo.
  - Merge the duplicate code-file classifier (`affected.go:303-307` and `plan.go:358-364`) and the system-test classifier (`plan.go:212,219` and `postbuild.go:81`).
  - Remove `var baseRef` in `root.go`.
  - Replace `BuiltArtifact` in `build/build.go` with `[]string`.
- **Owns:** `internal/tools/ci/root.go`, `shared/`, `affected/`, `plan/`, `postbuild/`, `build/`, `precommit/`, `checkapi/`.
- **Acceptance:**
  - `go test ./internal/tools/ci/shared/... ./internal/tools/ci/affected/... ./internal/tools/ci/plan/... ./internal/tools/ci/postbuild/... ./internal/tools/ci/build/... ./internal/tools/ci/precommit/... ./internal/tools/ci/checkapi/...`
  - New tests for the `--json=false` path and the git-error path.
  - `go run ./internal/tools/ci arch check`
  - Vendor-neutrality grep returns 0.
- **Non-goals:** `arch/` edits (WS-3). The `DiscoverToolingMains` and `GoVersion` removals, because tests use them (list for review).

### WS-2 (High, Batch 1): App usecase, dependencies, leaf adaptor bugs

- **Goal:**
  - `usecases/app/app.go:152-156`: return an error for a non-integer result and for a `Save` failure. Do not store a silent `0`.
  - Print each error once (L148-149 and L180-181 with `cmd/app/main.go`).
  - Extract one two-operand parse helper for L76-140. Add tests for the CLI error paths.
  - `dependencies/resolver.go:108-110,223-226`: remove the wasted `queryVersion` call and the dead branch.
  - `scientific.Engine.Power`: return an error for a negative exponent.
  - `updater/filesystem/rename_windows.go:14`: return the `RemoveAll` error. `rename_posix.go:1`: use `//go:build unix`.
- **Owns:** `internal/usecases/app/`, `internal/dependencies/`, `internal/adaptors/calculator/scientific/`, `internal/adaptors/updater/filesystem/`, and `cmd/app/main.go` if the double-print fix needs it.
- **Acceptance:**
  - `go test ./internal/usecases/... ./internal/dependencies/... ./internal/adaptors/calculator/scientific/... ./internal/adaptors/updater/...`
  - `GOOS=windows go vet ./internal/adaptors/updater/...`
  - `go run ./internal/tools/ci wire-check`
  - `mise run check:imports`
- **Non-goals:** the true atomic-swap rewrite. Moving errors to stderr (`display.go`) is deferred to WS-5/human review.

### WS-3 (High, Batch 2): Decompose `arch` package

- **Goal:**
  - Split `arch/arch.go` inside `package arch`, with no API change.
  - Files: `manifest.go`, `cmd.go`, `query.go`, `render.go`, `check.go`, `graph.go`, `doc.go`.
  - Split the inline blocks of `Check()` into named `check*` functions.
  - Use `shared.ParseCIDirectives`. Drop the unused `root` parameter of `checkSystemTestDirectives`.
  - Split `arch_test.go` into `fixture_test.go`, `query_test.go`, and `check_test.go`. Add a `mutateManifest` helper. Rename `TestCheck_UnimplementedValidationGaps`.
  - No file over 600 lines.
- **Owns:** `internal/tools/ci/arch/`.
- **Acceptance:**
  - `go test ./internal/tools/ci/arch/...` with the same set of passing test names.
  - `go run ./internal/tools/ci arch check`
  - `wc -l` shows every file under 600 lines.
  - `go vet ./internal/tools/ci/...`
- **Non-goals:** behaviour changes. Handling of `os.ReadDir` and `WalkDir` errors in `checkDocPolicy` (list for review).

### WS-4 (Medium, Batch 2): Test harness dedupe and gate tests

- **Goal:**
  - Share the binary-discovery, build, and CI-detect code between `tests/system/suite_test.go` and `tests/system/worker/suite_test.go`. Use `internal/testutil` (allowed for `tests/**`). Check for source changes under `internal/`.
  - Split `cigate_test.go`: keep the CI-platform contracts there and move the pre-commit E2E tests to `precommit_e2e_test.go`. Remove the dead `FAKE_MODE`. Stop slicing the YAML tail so the check works if `ci-gate` is not the last job.
  - `depguard_test.go`: resolve `golangci-lint` once, not 21 times.
  - Share the `runGit` helper.
- **Owns:** `tests/system/`, `internal/testutil/`, `internal/tools/ci/cigate_test.go`, `internal/tools/ci/depguard_test.go`, new `internal/tools/ci/precommit_e2e_test.go`, `internal/tools/ci/wirecheck_test.go`.
- **Acceptance:**
  - `go test ./tests/... ./internal/testutil/...`
  - `go test ./internal/tools/ci` (run outside the sandbox for `mise` and `golangci-lint`).
  - `mise run check:imports`
- **Non-goals:** deleting the unused `requirements` helpers (deferred).

### WS-5 (Medium, Batch 2): Dead adaptor wrappers and leaky prompt

- **Goal:**
  - Remove `calculator.New`, `defaultService`, and the package-level `Add`, `Multiply`, `Divide`, `Power`. Remove the matching tests and move them to `Service.Calculate` cases.
  - Remove `updater.New`, `defaultService`, and package-level `ApplyUpdate`. Remove `matlab.NewDefault` and `vibe.NewDefault` if they have no other caller.
  - Remove `DefaultHistoryPath` and `matlab.NewClientWithPath` and `Client.Version` (0 callers).
  - Remove the mock-wiring tests in `matlab_test.go` and `vibe_test.go`.
  - Move the calculator prompt out of `claudecode.Client.Prompt`.
  - Re-verify every caller with `gopls references` first.
- **Owns:** `internal/adaptors/calculator/{calculator.go,calculator_test.go,matlab/,vibe/}`, `internal/adaptors/updater/{updater.go,updater_test.go}`, `internal/adaptors/external/{claudecode/,matlab/client.go}`, `internal/adaptors/external/filesystems/storage/history/`.
- **Acceptance:**
  - `go test ./internal/adaptors/...`
  - `go run ./internal/tools/ci wire-check`
  - `go run ./internal/tools/ci arch check`
  - `mise run check:imports`
- **Non-goals:** moving `agy` to `external/` and deleting generated mocks (deferred).

### WS-6 (Low, Batch 3): Docs alignment

- **Goal:** apply all edits in section 2, after code changes are verified. Update `docs/arch.yaml` and `docs/architecture.md` only if package paths changed (then run `arch:render`).
- **Owns:** `AGENTS.md`, `README.md`, `docs/**` (except `docs/plans/`), `.agents/plugins/agent-native-go-gopls/plugin.json`.
- **Acceptance:**
  - `go run ./internal/tools/ci arch check`
  - Legacy template name grep in `docs` returns 0.
  - No doc link points to a deleted file.
  - Final line counts reported for `AGENTS.md` and `README.md`.
- **Non-goals:** new docs beyond this plan.

## 5. Deferred for Human Review (not in scope unless approved)

1. `internal/testutil/requirements/` (`compat.go`, `path.go`, `env.go`, about 210 LOC) has no callers outside its own test. It may be intended as a reusable template helper.
2. `.mockery.yml` has `all: true`, which generates 702 LOC of unused mocks (`calculator/mockery_mocks_test.go`, `updater/mockery_mocks_test.go`). Narrow the config or keep the default.
3. Methods used only by tests: `basic.Subtract`, `scientific.SquareRoot` and `Factorial`, `verifier.ReadStagedVersion`, `display.ShowResult`.
4. Move `agy` execution into `internal/adaptors/external/agy/`. This touches `arch.yaml`, `wire.go`, and `.golangci.yml`.
5. The "atomic" update claim: rewrite with rollback, or reword docs to "staged replacement".
6. Gitignored local artifacts (`affected_packages.txt`, `report.xml`, `system-report.xml`, `dist/`, `.DS_Store`).
7. `shared.DiscoverToolingMains` and `GoModInfo.GoVersion` (used only by tests).
8. Rename the internal `MW-xx` eval IDs in test names.
