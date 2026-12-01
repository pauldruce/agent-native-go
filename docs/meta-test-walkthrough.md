# Meta-Test and CI Walkthrough

This document explains how the repository tests its own architecture rules, agentic controls, and incremental CI tooling.

For system context, read [agentic-workflow-overview.md](agentic-workflow-overview.md). For the original evaluation rubric, read [meta-workflow-evals.md](designs/meta-workflow-evals.md).

## Three-Tier Evaluation Model

| Tier | Scope | How It Runs | Cost and Determinism |
| :--- | :--- | :--- | :--- |
| Tier 1: Deterministic Go suites | Structural drift, layer boundaries, Wire sync, incremental planning, negative controls | `go test ./internal/tools/ci/...` in temp git and module fixtures | Zero tokens, deterministic, runs in CI |
| Tier 2: Fresh-agent navigation (`MW-10`) | File-read efficiency, `gopls` symbol lookup, avoiding mocks and SVGs | Isolated subagent runs given a navigation task against a clean repo state | Measured empirically on file counts and exit codes |
| Tier 3: Semantic prose drift audits | Documentation claims that Go AST analysis cannot check (`MW-08`, `MW-09`) | Scoped audit comparing `docs/*.md` prose against CI YAML, TeamCity DSL, `mise.toml`, and Go code | Low token cost, reviewed when workflow prose changes |

## Traceability Matrix (`MW-01`–`MW-16` and `BL-01`–`BL-04`)

### Meta-Workflow Evaluations (`MW-01`–`MW-16`)

| ID | Drift or Control Case | Test File and Entry | What Mutates or Triggers Failure | Run Command |
| :--- | :--- | :--- | :--- | :--- |
| `MW-01` | Unmapped entrypoint (`cmd/*` or non-runtime tool `main`) | [check_test.go](../internal/tools/ci/arch/check_test.go): `TestCheck_MetaWorkflowEvals/MW-01_UnmappedEntrypoint`, `TestCheck_AdditionalMetaWorkflowCoverage/MW-01_UnmappedToolingMain`, `TestCheck_EntrypointParityNonRuntimeIOAndGFMAnchors` | Unregistered `main` package, non-`main` container entrypoint, or tooling container outside non-runtime path | `go test -v ./internal/tools/ci/arch -run 'TestCheck_MetaWorkflowEvals/MW-01'` |
| `MW-02` | Unmapped external I/O and allowlist rules | [check_test.go](../internal/tools/ci/arch/check_test.go): `TestCheck_MetaWorkflowEvals/MW-02_UnmappedExternalIOAndAllowlist`, `TestCheck_AdditionalMetaWorkflowCoverage/MW-02_AllWatchedImportsTestExemptionAndSharedTooling`, `TestCheck_AllowlistAndDiagramMarkerValidation/EmptyExternalIOAllowlistReasonRejected` | Production code imports watched stdlib I/O (`os/exec`, `net/http`, `net`, `database/sql`) without mapping or non-empty allowlist reason | `go test -v ./internal/tools/ci/arch -run 'TestCheck_MetaWorkflowEvals/MW-02'` |
| `MW-03` | Graph targets, doc anchors, duplicate IDs, and duplicate binary basenames | [check_test.go](../internal/tools/ci/arch/check_test.go): `TestCheck_MetaWorkflowEvals/MW-03_PatternPerElementEdgeTargetDocAnchorAndSchema`, `TestCheck_AdditionalMetaWorkflowCoverage/MW-03_DuplicateIDsAndDuplicateRuntimeBinaryBasenames` | Broken element pattern, invalid edge target, missing `#anchor`, duplicate manifest ID, or duplicate runtime basename | `go test -v ./internal/tools/ci/arch -run 'TestCheck_MetaWorkflowEvals/MW-03'` |
| `MW-04` | Stale `.d2` / `.svg` diagram hashes and `d2` version skew | [check_test.go](../internal/tools/ci/arch/check_test.go): `TestCheck_MetaWorkflowEvals/MW-04_DiagramStaleHashAndD2Version`, `TestCheck_AdditionalMetaWorkflowCoverage/MW-04_RenderDiagramsD2OnlyAndVersionMismatch`, `TestCheck_AllowlistAndDiagramMarkerValidation/SVGNonSemverD2MarkerRejectedWhenMiseMissing` | Out-of-date `.d2` source, mismatched `.svg` SHA-256 marker, or `d2` version mismatch vs. `mise.toml` | `go test -v ./internal/tools/ci/arch -run 'TestCheck_MetaWorkflowEvals/MW-04'` |
| `MW-05` | Clean Architecture and leaf `depguard` boundaries | [depguard_test.go](../internal/tools/ci/depguard_test.go): `TestDepguardRules_MW05` | Forbidden cross-layer imports across `entities`, `usecases`, `adaptors`, tools, test helpers, `pkg/`, and root packages | `go test -v ./internal/tools/ci -run TestDepguardRules_MW05` |
| `MW-06` | System test `+ci:depends_on` / `+ci:artifact` directives and custom build tags | [check_test.go](../internal/tools/ci/arch/check_test.go): `TestCheck_MetaWorkflowEvals/MW-06_SystemTestDirectiveAndCustomBuildTag`, `TestCheck_AdditionalMetaWorkflowCoverage/MW-06_EmptySystemTestsAndSplitFileDirectives`; [postbuild_test.go](../internal/tools/ci/postbuild/postbuild_test.go): `TestSelectSystemTestPackagesFromAffected` | Missing `+ci:*` directive, broken package/artifact target, or isolated system build tag mismatch | `go test -v ./internal/tools/ci/arch -run 'TestCheck_MetaWorkflowEvals/MW-06'` |
| `MW-07` | Unreachable adaptor, Wire DI hint, and OS-specific build tags | [check_test.go](../internal/tools/ci/arch/check_test.go): `TestCheck_MetaWorkflowEvals/MW-07_UnreachableAdaptorAndWireHintAndWindowsTag`; [plan_test.go](../internal/tools/ci/plan/plan_test.go): `TestDetectOSSpecificNeeds` | Declared external adaptor is unreachable from entrypoints or uses `wire.go` bypasses | `go test -v ./internal/tools/ci/arch -run 'TestCheck_MetaWorkflowEvals/MW-07'` |
| `MW-08` | Structural Markdown policy (`kebab-case.md` and root allowlist) | [check_test.go](../internal/tools/ci/arch/check_test.go): `TestCheck_MetaWorkflowEvals/MW-08_StructuralDocPolicy`, `TestCheck_AdditionalMetaWorkflowCoverage/MW-08_DefaultRootAllowlistAndNestedBadDocName` | Non-allowlisted root Markdown file or non-kebab-case doc path under `docs/` (Tier 1); prose contradictions (Tier 3) | `go test -v ./internal/tools/ci/arch -run 'TestCheck_MetaWorkflowEvals/MW-08'` |
| `MW-09` | Agent context views (`arch:map`, `arch:inspect`) and Tier 3 protocol drift | [query_test.go](../internal/tools/ci/arch/query_test.go): `TestBuildMap_DerivedPackageCounts`, `TestInspect_ContainerSystemAndPackage` | Tier 1 tests `arch:map`/`arch:inspect` counts and fenced-heading parsing; Tier 3 eval in `meta-workflow-evals.md` covers protocol/CLI prose drift | `go test -v ./internal/tools/ci/arch -run 'TestBuildMap|TestInspect'` |
| `MW-10` | Fresh-agent orientation without wasted mock or SVG reads | Tier 2 fresh-agent benchmark (see Empirical Findings below) | Missing file lists in `arch:inspect` or missing `gopls` navigation guidance | Offline subagent eval |
| `MW-11`, `MW-12` | Git pre-commit hook and CI gate parity (Tier 1) / agent compliance (Tier 2) | [cigate_test.go](../internal/tools/ci/cigate_test.go): `TestGitHubActionsCIGateContracts`, `TestGitLabCIGateAndDownstreamGuards`, `TestTeamCitySettingsContracts`; [precommit_e2e_test.go](../internal/tools/ci/precommit_e2e_test.go): `TestPreCommitHook_FastExitAndPartialStaging`, `TestPreCommitHook_EndToEndStagedChecks` | Tier 1 verifies CI gates, partial staging, and pre-commit checks; Tier 2 evals in `meta-workflow-evals.md` measure agent compliance and doc sync | `go test -v ./internal/tools/ci -run 'TestGitHubActions|TestGitLab|TestTeamCity|TestPreCommitHook'` |
| `MW-13` | Negative control: routine internal refactor triggers zero arch noise | [check_test.go](../internal/tools/ci/arch/check_test.go): `TestCheck_MetaWorkflowEvals/MW-13_RoutineInternalRefactorZeroDiagnostics` | Editing internal package helpers must not emit `arch check` diagnostics | `go test -v ./internal/tools/ci/arch -run 'TestCheck_MetaWorkflowEvals/MW-13'` |
| `MW-14` | Incremental planning skips Go builds on doc-only edits | [plan_test.go](../internal/tools/ci/plan/plan_test.go): `TestComputePlan_EndToEndGitRepo`, `TestComputeIncrementalPlan_ToolingConfigAndWire`; [affected_test.go](../internal/tools/ci/affected/affected_test.go): `TestCollectAllChangedFilesUnfiltered_SeparatesDocsAndConfig` | Doc-only change triggers compilation or fails to separate docs from config changes | `go test -v ./internal/tools/ci/plan -run TestComputePlan_EndToEndGitRepo` |
| `MW-15` | Wire DI sync detection across edits and deleted files | [wirecheck_test.go](../internal/tools/ci/wirecheck_test.go): `TestRunWireAndWireCheck_MW15`; [precommit_e2e_test.go](../internal/tools/ci/precommit_e2e_test.go): `TestPreCommitHook_EndToEndStagedChecks` | Editing or deleting `wire.go` without regenerating `wire_gen.go` fails `wire check` and pre-commit | `go test -v ./internal/tools/ci -run TestRunWireAndWireCheck_MW15` |
| `MW-16` | Toolchain version pins and layout-agnostic package discovery | [check_test.go](../internal/tools/ci/arch/check_test.go): `TestCheck_MetaWorkflowEvals/MW-16_ToolchainConfigVariants`; [ast_test.go](../internal/tools/ci/shared/ast_test.go): `TestDiscoverBinariesAndWirePackages`; [build_test.go](../internal/tools/ci/build/build_test.go) | Skewed `mise.toml` Go/tool versions, unpinned binaries, root-`main` build bugs, or duplicate basenames | `go test -v ./internal/tools/ci/arch -run 'TestCheck_MetaWorkflowEvals/MW-16'` |

### Baseline Regression Checks (`BL-01`–`BL-04`)

| Baseline ID | Mapped Meta Eval | Original Live Defect Fixed | Guarding Check |
| :--- | :--- | :--- | :--- |
| `BL-01` | `MW-07` | Declared `claudecode` adaptor existed on disk while `vibe` bypassed Wire DI | `MW-07` reachability check and `WireHint` diagnostic in `check_test.go` |
| `BL-02` | `MW-08` | Unindexed root `CI_CONSIDERATIONS.md` contained vendor-env claims that conflicted with code | Root allowlist check (`DOC_POLICY`) in `check_test.go` + reconciliation into [ci-setup.md](ci-setup.md) |
| `BL-03` | `MW-04`, `MW-08` | Stale `.png`/LikeC4 diagrams and out-of-sync CI claims in `docs/architecture.md` | D2 + SVG hash checks (`check_test.go`) and Tier 3 semantic drift audit |
| `BL-04` | `MW-16` | `mise.toml` pinned `go = "1.24"` while `go.mod` required `go 1.26.0`, plus missing tool pins | Toolchain version check (`TOOLCHAIN_CONFIG`) in `check_test.go` |

## Package-by-Package Test Architecture

### Black-Box `_test` Convention and One Exception

All CI test suites compile in external `_test` packages (`package arch_test`, `package main_test`, `package affected_test`, `package postbuild_test`, `package checkapi_test`, `package build_test`, `package shared_test`, `package codegen_test`, `package precommit_test`, `package doctor_test`) so tests verify exported contracts.

One file intentionally uses an internal white-box package:

- [plan_test.go](../internal/tools/ci/plan/plan_test.go) declares `package plan` (documented in its file header comment) because it directly tests three unexported helpers (`computeIncrementalPlan`, `detectOSSpecificNeeds`, `splitChangedFiles`) alongside end-to-end git planning (`TestComputePlan_EndToEndGitRepo`).

### Suite Summary

- **Architecture CLI ([check_test.go](../internal/tools/ci/arch/check_test.go), [query_test.go](../internal/tools/ci/arch/query_test.go), [fixture_test.go](../internal/tools/ci/arch/fixture_test.go))**: Covers `arch map`, `arch inspect`, `arch render`, `arch check`, GFM heading anchor matching, and all `MW-*` invariants.
- **Boundary Linter ([depguard_test.go](../internal/tools/ci/depguard_test.go))**: Exercises 20 layer, leaf, tool, `pkg/`, test-helper, and unregistered-subtree import rules plus strict internal allow-list module checks in [.golangci.yml](../.golangci.yml).
- **Wire DI Check ([wirecheck_test.go](../internal/tools/ci/wirecheck_test.go))**: Tests clean exit on repositories without Wire and failure detection when `wire_gen.go` drifts from `wire.go`.
- **Pre-Commit and CI Contracts ([cigate_test.go](../internal/tools/ci/cigate_test.go), [precommit_e2e_test.go](../internal/tools/ci/precommit_e2e_test.go), [precommit_test.go](../internal/tools/ci/precommit/precommit_test.go))**: Validate GitHub Actions, GitLab CI, TeamCity Kotlin DSL, staged Go hooks, and partial-staging warnings.
- **Planning, Impact, and Build ([plan_test.go](../internal/tools/ci/plan/plan_test.go), [affected_test.go](../internal/tools/ci/affected/affected_test.go), [postbuild_test.go](../internal/tools/ci/postbuild/postbuild_test.go), [build_test.go](../internal/tools/ci/build/build_test.go))**: Verify git ref fallback on detached `HEAD`, untracked file detection, `+ci:depends_on` and `+ci:artifact` system-test selection, zero-binary skips, and OS build matrix filtering.
- **API Diff, AST Shared Helpers, Codegen, and Doctor ([checkapi_test.go](../internal/tools/ci/checkapi/checkapi_test.go), [ast_test.go](../internal/tools/ci/shared/ast_test.go), [env_test.go](../internal/tools/ci/shared/env_test.go), [codegen_test.go](../internal/tools/ci/codegen/codegen_test.go), [doctor_test.go](../internal/tools/ci/doctor/doctor_test.go))**: Validate exported symbol diffing on file/package deletion, AST binary discovery, all-zero git base SHA handling, header-verified generated-file cleanup, and `doctor` checks.

## Empirical Tier 2 and Tier 3 Findings

- **Tier 2 fresh-agent orientation (`MW-10`)**: Adding file lists to `arch inspect` and running pinned `gopls` via `mise` in [AGENTS.md](../AGENTS.md) reduced fresh-agent file reads from **27** down to **20**, with **0** reads of `internal/mocks/` (prior to retiring central `internal/mocks/` in favor of co-located `mockery_mocks_test.go`) or `*.svg`, and `0` exit status across `gopls symbols`, `references`, and `workspace_symbol`.
- **Tier 3 semantic drift audit**: Audited [architecture.md](architecture.md) and [ci-setup.md](ci-setup.md) against `.github/workflows/ci.yml`, `.gitlab-ci.yml`, `.teamcity/settings.kts`, `mise.toml`, and `internal/tools/ci`. Consolidated `CI_CONSIDERATIONS.md` into [ci-setup.md](ci-setup.md) and aligned prose claims to match the active codebase.
