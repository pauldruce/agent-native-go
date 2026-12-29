# CI Setup Guide: TeamCity, GitLab CI/CD, and GitHub Actions

This document describes how to configure the multi-stage Go CI pipeline across **JetBrains TeamCity**, **GitLab CI/CD**, and **GitHub Actions**.

The build and planning toolchain (`internal/tools/ci`) is **100% vendor-neutral**: it contains zero `TEAMCITY_*`, `GITHUB_*`, or `GITLAB_*` environment checks and emits plain JSON or standard test output. Each CI platform maps its own variables into the generic contract (`CI_BASE_REF`, `CI_RUN_ALL`, `TEST_FORMAT`) and runs `mise run <task>`.

---

## 1. Unified Pipeline Topology

All three platforms follow the same five-stage flow:

```text
  [plan] ── git diff + AST analysis (`ci plan --json`) + `ci arch check`
     │
     ├──► [pre-build-{linux,darwin,windows}]  (golangci-lint, wire:check on Linux, check:api, test-affected)
     │          │
     │          ▼
     ├──► [build-binaries]                    (Linux only: cross-compile all discovered runtime mains to dist/)
     │          │
     │          ▼
     ├──► [post-build-{linux,darwin,windows}] (system fidelity tests against compiled binaries in dist/)
     │
     └──► [ci-gate]                           (fail-closed branch/MR gatekeeper)
```

---

## 2. JetBrains TeamCity

TeamCity is configured via Kotlin DSL in [`.teamcity/settings.kts`](../.teamcity/settings.kts) using `SmartTrigger`, OS-targeted `PreBuildTests*`, `CompileBinaries`, `PostBuildTests*`, and `SmartGatekeeper` (plus `NightlyFullRegression`).

### Build Configurations

1. **`SmartTrigger`** (*Linux Agent*):
   * Triggers on `+:root=*` (excluding `.gitignore`; docs and `.md` files remain enabled so `arch check` always verifies anchors, `DOC_POLICY`, and SVGs).
   * Compiles `/tmp/ci` (`go build -o /tmp/ci ./internal/tools/ci`), runs `/tmp/ci plan --json` and `/tmp/ci arch check`, records `arch_ok` alongside the plan in `plan.json`, queues affected downstream build configurations via TeamCity REST (`PreBuildTests*`, plus `CompileBinaries`/`PostBuildTests*` when `ARCH_OK=true`), and always queues `SmartGatekeeper`.
2. **`PreBuildTestsLinux` / `PreBuildTestsMac` / `PreBuildTestsWindows`**:
   * Run `mise run ci:pre-build-test` (with `mise run wire:check` beforehand on Linux) and report JUnit XML from `report.xml`.
3. **`CompileBinaries`** (*Linux Agent*):
   * Runs `mise run ci:build` (cross-compiling all discovered runtime binaries into `dist/` with `dist/checksums.sha256`) and publishes `dist/* => dist/`.
4. **`PostBuildTestsLinux` / `PostBuildTestsMac` / `PostBuildTestsWindows`**:
   * Declare a `CompileBinaries` snapshot and same-chain `dist/* => dist/` artifact dependency so system tests never race binary compilation, mark compiled POSIX binaries executable (`chmod +x` on Linux and macOS), and run `mise run ci:post-build-test` (reporting `system-report.xml`).
5. **`SmartGatekeeper`** (*Linux Agent*):
   * Declares a snapshot dependency on `SmartTrigger` plus a `plan.json` artifact dependency (keeping downstream OS builds conditional via `SmartTrigger` REST queueing), fails closed if `plan.json` is missing or `arch_ok != "true"`, polls TeamCity REST until every build listed in `required_checks` finishes with `SUCCESS` for the commit revision (allowing `has_changes == "false"` only when `arch_ok == "true"`), and publishes the unified GitHub commit status.

---

## 3. GitLab CI/CD

GitLab CI is configured in [`.gitlab-ci.yml`](../.gitlab-ci.yml) using a `needs:` Directed Acyclic Graph (**DAG**) with full history (`GIT_DEPTH: "0"`) and `CI_BASE_REF: "${CI_MERGE_REQUEST_TARGET_BRANCH_NAME:-$CI_COMMIT_BEFORE_SHA}"`.

* **Planning & Architecture Gate**: `plan` compiles `/tmp/ci` once, writes `plan.json` and `plan.env` (`dotenv` artifact with `HAS_CHANGES`, `RUN_*` flags, and `ARCH_OK=true|false`), and sets `artifacts: when: always`.
* **Early-Exit Guards**: Because GitLab does not expand `dotenv` variables inside job-level `rules: if:`, `pre-build:*` checks `$RUN_PRE_BUILD_* != "true"` (allowing code tests to run in parallel even when `ARCH_OK=false`), while `build:cross-compile` and `system-test:*` check both `$ARCH_OK != "true"` and `$RUN_* != "true"` at the top of `script:` (exiting `0` cleanly when skipped; true zero-runner skipping via generated child pipelines is a future enhancement).
* **OS Routing & Artifact Transfer**: Tagged runners (`linux`, `macos`, `windows`) run `pre-build:*`; `build:cross-compile` declares `needs: [plan, pre-build:linux, pre-build:darwin, pre-build:windows]` and publishes `dist/`; `system-test:*` declares `needs: [plan, build:cross-compile]`, marks compiled binaries executable dynamically on POSIX runners (`system-test:linux` and `system-test:darwin`), and runs `mise run ci:post-build-test`.
* **Test Reporting**: When `gotestsum` is installed, Stage 1 emits `report.xml` and Stage 3 emits `system-report.xml`, both collected via `artifacts:reports:junit`.
* **Fail-Closed Gate (`ci-gate`)**: Uses `when: on_success` with `needs:` across `plan` and every downstream job (blocking merge if any scheduled upstream job fails and `ci-gate` is skipped), and explicitly fails if `ARCH_OK != "true"` or `HAS_CHANGES` is empty.

---

## 4. GitHub Actions

GitHub Actions is configured in [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) with conditional OS jobs and SHA-pinned `jdx/mise-action`.

* **Zero-Extra-VM Planning**: `plan` compiles `/tmp/ci` once, computes `plan.json` with `CI_BASE_REF: ${{ github.base_ref || github.event.before || 'main' }}` (resolving `origin/<ref>` on detached checkouts and `HEAD~1` when `main == HEAD` on pushes to `main`), exports outputs to `$GITHUB_OUTPUT` via `jq` in shell, and runs `/tmp/ci arch check` exporting `arch_ok`.
* **Conditional OS Jobs**: Six OS-specific jobs (`pre-build-{linux,darwin,windows}` and `post-build-{linux,darwin,windows}`, each checking out with `fetch-depth: 0` and forwarding `CI_BASE_REF`) run only when `plan` outputs enable them (`has_changes == 'false'` skips all Go build/test runners on doc-only PRs). `pre-build-linux` also runs `mise run wire:check`.
* **Branch Protection Gatekeeper (`ci-gate`)**: Require the single `ci-gate` status check. It fails if `plan` fails or `arch_ok != 'true'`, allows `has_changes == 'false'` when `arch_ok == 'true'`, and verifies every entry in `required_checks` succeeded otherwise.
* **PR Housekeeping ([`.github/workflows/pr-housekeeping.yml`](../.github/workflows/pr-housekeeping.yml))**:
  * **`update-open-prs`** (`push` to `main` + `workflow_dispatch`): updates behind, open, non-draft same-repo PRs targeting `main` via `PUT /repos/{owner}/{repo}/pulls/{pull_number}/update-branch` with `expected_head_sha` (skipping `403`/`422` conflicts cleanly). Uses a short-lived GitHub App token (`PR_HOUSEKEEPING_APP_CLIENT_ID` variable/secret + `PR_HOUSEKEEPING_APP_PRIVATE_KEY` secret) or repo-scoped fine-grained PAT (`PR_HOUSEKEEPING_TOKEN` secret, `contents: write` + `pull-requests: write`) so updated PRs trigger `ci-gate` automatically.
  * **`cleanup-stale-drafts`** (daily cron + `workflow_dispatch` with `dry_run: true` default): warns Draft PRs after >48h (2 days) of commit/comment/review inactivity and closes them after >96h (4 days, at least 24h after warning) using minimal `GITHUB_TOKEN` permissions (`contents: read`, `pull-requests: write`), exempting `keep-open` / `ep-review` labels and non-empty `docs/eps/`-only Draft PRs awaiting EP review.

---

## 5. Platform Comparison Matrix

| Capability | TeamCity | GitLab CI/CD | GitHub Actions |
| :--- | :--- | :--- | :--- |
| **Pipeline Definition** | Kotlin DSL (`.teamcity/settings.kts`) | `.gitlab-ci.yml` | `.github/workflows/ci.yml` |
| **Change Analysis** | `SmartTrigger` (`ci plan --json` + `arch check`) | `plan` -> `dotenv` (`plan.env`) + `script:` guards | `plan` -> `$GITHUB_OUTPUT` + job `if:` |
| **Stage Dependency** | REST Queue + Snapshot Dependencies | `needs:` DAG | `needs:` DAG |
| **Artifact Passing** | Artifact Dependencies (`dist/*`) | `artifacts: paths: [dist/]` | `actions/upload-artifact` / `download-artifact` |
| **OS Routing** | Agent Requirements | Runner Tags (`linux`, `macos`, `windows`) | `runs-on: {ubuntu,macos,windows}-latest` |
| **Test Formatting** | `TEST_FORMAT` env var | `gotestsum` JUnit (`report.xml` / `system-report.xml`) | `TEST_FORMAT=github-actions` |
| **Task Interface** | `mise run <target>` | `mise run <target>` | `mise run <target>` |

---

## 6. Explicit Vendor-Neutral Inputs

`internal/tools/ci/shared` reads only vendor-neutral CLI flags and environment variables:

1. **Base Git Reference** (`shared.ResolveBaseRef` / `shared.ResolveGitRef`): checks `--base-ref` -> `CI_BASE_REF` (ignoring all-zero SHAs) -> `"main"`, and resolves `<ref>` or `origin/<ref>` (`affected.CollectAllChangedFilesUnfiltered` also falls back to `HEAD~1` in `CI` when `resolvedRef == HEAD`).
2. **Full Regression Mode** (`shared.IsFullRun`): activates on `--all` / `-a`, `CI_RUN_ALL`, `TEST_ALL`, `NIGHTLY`, `RELEASE` (`"true"` or `"1"`), or `CI_PIPELINE_TYPE` (`"nightly"`, `"release"`, or `"full"`).
3. **Test Reporting** (`shared.RunTestsWithReporting`): when `gotestsum` is on `PATH`, formats using `TEST_FORMAT` (default `"testname"`) and writes JUnit output to `TEST_JUNIT_FILE` if set, otherwise `report.xml` (Stage 1) or `system-report.xml` (Stage 3).

| Mode | Context | Commands | Activation |
| :--- | :--- | :--- | :--- |
| **Pull Request / MR (Incremental)** | Default on branches & PRs | `mise run ci:pre-build-test`<br>`mise run ci:build`<br>`mise run ci:post-build-test` | Default (`CI_RUN_ALL` unset) |
| **Nightly & Release (Full Regression)** | Scheduled or release builds | `mise run ci:nightly` or `mise run ci:release` | `--all` flag or `CI_RUN_ALL=true` |
