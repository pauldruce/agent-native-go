---
id: gh-19
status: active
target_spec: docs/ci-setup.md
---

# gh-19: Route and Provision External CLI Dependencies via `plan.json`

- **Issue**: [#19](https://github.com/pauldruce/agent-native-go/issues/19)
- **Status**: Active — live CI trial completed:
  - `test-claude` **PASSED** on GitHub Actions (`51s`).
  - `test-matlab` installed `R2025b` and launched `go test` inside `matlab-actions/run-command@v3`, but child `matlab` subprocesses spawned by Go failed with **`MathWorks Licensing Error 1` (Error Code `-1.2`)** — the public-repo license applies only to the top-level `run-command` MATLAB session, not child invocations.
  - Per approval, falling back to skipping `test-matlab` on hosted CI while keeping `requirements.RequireTool` strict locally and keeping `matlab` in `plan.json` dependencies (with full `Versions`). Follow-up idea: consider requiring commit-SHA-linked local verification proof when a PR modifies `+ci:requires matlab` packages.
- **Blocks**: [#9](https://github.com/pauldruce/agent-native-go/issues/9) / PR [#15](https://github.com/pauldruce/agent-native-go/pull/15)
- **Target**: `internal/tools/ci/{plan,affected,shared}`, `.github/workflows/ci.yml`, `.gitlab-ci.yml`, `.teamcity/settings.kts`, `docs/ci-setup.md`, and `internal/dependencies/catalog.go`

## Problem Statement

Under `CI=true`, `requirements.RequireTool` (`internal/testutil/requirements/tool.go`) intentionally calls `t.Fatalf` when a required external CLI binary is missing so CI cannot silently skip live integration tests.

However, GitHub-hosted runners do not pre-install `matlab` or `claude`, and none of the CI configurations currently consume `plan.json`'s `dependencies` list to provision or route those tests. PR [#15](https://github.com/pauldruce/agent-native-go/pull/15) is the first PR to hit this because it directly edits `internal/adaptors/external/matlab/matlab_integration_test.go` and edits `internal/testutil/requirements/requirements_test.go` (which `affected.go` propagates transitively to `internal/adaptors/external/claudecode`).

In addition, two existing bugs were found in `internal/tools/ci/plan/plan.go`:
1. `markDep` inspects `pkgInfo.Imports` and `pkgInfo.TestImports`, but not the package path itself or `pkgInfo.XTestImports` (used by `package matlab_test` / `package claudecode_test`).
2. `resolveCatalogDependency` emits only the last version in `dependencies.Catalog[toolID].Versions` (`R2025b` for MATLAB), whereas `TestMATLABClientIntegration` iterates over all 6 catalog releases (`R2020b`..`R2025b`).

## Decisions & Rationale

1. **Keep `requirements.RequireTool` strict** — Do not weaken `t.Fatalf` under `CI=true` or hide live integration tests behind opt-in build tags as a workaround. Instead, provision the required CLIs on CI jobs that need them and route/filter tests accordingly.
2. **Use free public-repo `matlab-actions` licensing on GitHub Actions** — `pauldruce/agent-native-go` is a public repository, so MathWorks provides free CI licensing via `matlab-actions/setup-matlab@v3` on GitHub-hosted runners (no `MLM_LICENSE_TOKEN` secret required for standard MATLAB products).
   - **Action caveat**: `setup-matlab` installs MATLAB and adds it to `PATH`, while the companion actions (`matlab-actions/run-command`, `run-tests`, `run-build`) handle automatic public-repo licensing. The `test-matlab` job must invoke `go test` through `matlab-actions/run-command` (and verify licensing live on GitHub Actions).
   - **Release floor caveat**: `setup-matlab` supports **`R2021a` or later** on GitHub-hosted runners; `R2020b` in `internal/dependencies/catalog.go` is below that floor.
3. **Ordering**:
   - PR [#18](https://github.com/pauldruce/agent-native-go/pull/18) (`mockcli`) is independent and ready to merge.
   - Issue #9 / PR #15 is marked **blocked by #19**. Once #19 merges to `main`, `main` will be merged into PR #15 and CI re-verified.

## Proposed Design

### 1. Explicit Dependency Declaration & Accurate Planning (`internal/tools/ci/shared`, `plan`)
- Add support for a `// +ci:requires <tool>` directive (matching existing `// +ci:depends_on` and `// +ci:artifact` directives parsed in `internal/tools/ci/shared/ast.go`).
- Annotate live integration test files that call `RequireTool`:
  - `internal/adaptors/external/claudecode/client_integration_test.go`: `// +ci:requires claude`
  - `internal/adaptors/external/matlab/matlab_integration_test.go`: `// +ci:requires matlab`
- Update `internal/tools/ci/plan/plan.go` to derive `dependencies` from `+ci:requires` (keeping `internal/tools/ci` 100% vendor-neutral), fix the `XTestImports`/package-path gap, and emit full version metadata for each required dependency.

### 2. Dependency Filtering in `internal/tools/ci/affected`
- Mirror the existing `tests/system` filtering in `RunTestAffected`:
  - `--exclude-deps`: skip packages declaring `+ci:requires` (used by standard `pre-build-*` jobs on default hosted runners).
  - `--only-dep <id>`: run only affected packages declaring `+ci:requires <id>` (used by dedicated provisioned jobs).
- Keep the existing `internal/tools/ci/affected` behavior unchanged when neither flag is passed so local `mise run test` continues to run all affected packages.

### 3. CI Provisioning & Routing (`.github/workflows/ci.yml`, `.gitlab-ci.yml`, `.teamcity/settings.kts`)
- **Standard `pre-build-{linux,darwin,windows}`**: run `ci:pre-build-test` with `--exclude-deps`.
- **Dedicated `test-claude` job** (conditional on `plan.json` requiring `claude`): install `claude` (`latest`) and run `affected test --only-dep claude`. (`TestClaudeClientIntegration` only invokes `claude --version`, so no API key is needed.)
- **Dedicated `test-matlab` job** (conditional on `plan.json` requiring `matlab`): use `matlab-actions/setup-matlab@v3` with `matlab-actions/run-command` so public-repo licensing applies, and run `affected test --only-dep matlab`.
- **Fail-closed `ci-gate`**: include `test-claude` and `test-matlab` in `required_checks` whenever `plan.json` schedules them, so missing dependencies or skipped jobs cannot silently pass.

## Open Questions for Review

1. **MATLAB `R2020b`**: Drop/bump `R2020b` to `R2021a+` in `internal/dependencies/catalog.go` for `setup-matlab` compatibility, or keep `R2020b` for local/self-hosted environments only and skip it on hosted runners?
2. **PR vs. nightly MATLAB matrix**: Run a single release (e.g. `R2025b`) on PRs and the full supported matrix on nightly/release, or run all supported releases on PRs?
3. **Optional follow-up**: Should we separately exclude `*_test.go`-only edits from transitive reverse-dependency propagation in `internal/tools/ci/affected/affected.go`?

## Acceptance Criteria

- [ ] This EP is reviewed and approved before changing `plan.json` / CI workflows.
- [ ] `internal/tools/ci/plan` accurately reports required external CLI dependencies and versions from `+ci:requires` while staying vendor-neutral.
- [ ] `internal/tools/ci/affected` supports `--exclude-deps` and `--only-dep <id>` with unit tests.
- [ ] Standard `pre-build-*` jobs pass on hosted runners without weakening `RequireTool`.
- [ ] `test-claude` and `test-matlab` run strictly when scheduled and are enforced by `ci-gate`.
- [ ] `mise run lint && mise run test && mise run arch:check && mise run spec:check` all pass.
