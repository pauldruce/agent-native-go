---
id: gh-21
status: draft
target_spec: docs/ci-setup.md
---

# gh-21: Require Signed Verification Proofs for Unhosted CI Tests

- **Issue**: [#21](https://github.com/pauldruce/agent-native-go/issues/21)
- **Status**: Draft — awaiting human review before implementation
- **Related**: [`gh-19`](gh-19-ci-dependency-routing.md) (`test-matlab` fallback on hosted CI), [`docs/ci-setup.md`](../ci-setup.md)
- **Target**: `internal/tools/ci/{proof,plan}`, `mise.toml`, `.github/workflows/ci.yml`, `.gitlab-ci.yml`, `.teamcity/settings.kts`, `docs/ci-setup.md`, and vendor-neutral proof policy files

## Problem Statement

After [#19](https://github.com/pauldruce/agent-native-go/issues/19) / PR [#20](https://github.com/pauldruce/agent-native-go/pull/20), hosted GitHub Actions runs `test-claude` strictly, but skips `test-matlab` because `matlab-actions/run-command@v3` only licenses its top-level MATLAB process and child `matlab` subprocesses spawned by Go fail with `MathWorks Licensing Error 1` (`-1.2`). Meanwhile, `internal/tools/ci/plan/plan.go` still emits `matlab` in `plan.json`'s `dependencies`, yet `buildChecksList` only appends `test-claude` to `required_checks`.

Without a tamper-evident receipt tied to the actual test inputs, edits to `internal/adaptors/external/matlab`, `internal/dependencies`, or `internal/testutil/requirements` can merge on hosted CI with zero proof that the live MATLAB integration suite passed. The same gap applies to future unhosted CLIs and manual verification checks.

## Critical Evaluation of Issue #21's Proposed Design

The core direction from #21—adopting [`greenharness/greensummit`](https://github.com/greenharness/greensummit) v2.2.0 (705 KB static binary, Ed25519 SSH signing, `git notes` transport, input-path fingerprinting across rebases/squash-merges) behind a fail-closed wrapper—is sound and far lighter than `witness` (72 MB + env-var leakage) or server-backed stores (`chainloop`). However, six concrete gaps in the initial proposal need to be resolved before coding:

1. **Vendor-specific policy path (`.github/`)**: Placing `allowed_signers` and `greensummit-inputs` under `.github/` couples a vendor-neutral repo (`internal/tools/ci` serves GitHub Actions, GitLab CI, and TeamCity) to GitHub's directory layout. Store policy at a neutral path (e.g., `.proof/allowed_signers` and `.proof/greensummit-inputs` — or a repo-root dot-directory consistent with `.githooks/`) and protect that path via CODEOWNERS / branch rulesets.
2. **Self-approval bypass on untrusted PR heads**: If CI reads `allowed_signers` or `greensummit-inputs` from the PR branch checkout, a PR can add its own public key or shrink the input list to `README.md` and self-sign a passing proof in the same PR. Verification must load policy files from the trusted base ref (`origin/main` / `CI_BASE_REF`), matching the trust model in `.github/workflows/pr-housekeeping.yml` (with an explicit reviewer-approved path when legitimately adding a signer or updating inputs).
3. **Incomplete input set & silent drift**: Issue #21's sample `greensummit-inputs` for `matlab-R2025b` omits `internal/testutil/requirements`, which `internal/adaptors/external/matlab/matlab_integration_test.go` imports directly (`requirements.RequireTool`), as well as `go.mod`/`go.sum` (worth an explicit trade-off call: including them catches dependency/toolchain changes like `testify` bumps, at the cost of re-signing on unrelated module updates). Additionally, `internal/tools/ci/plan/plan.go`'s `splitChangedFiles` does not yet treat proof policy files as config changes, and nothing verifies that the input manifest stays aligned with Go's actual AST import graph.
4. **Silent-skip footgun during local signing**: `requirements.RequireTool` (`internal/testutil/requirements/tool.go:25-29`) calls `t.Fatalf` when `IsCI()` is true, but calls `t.Skipf` locally—and `TestMATLABClientIntegration` loops over all 6 releases in `internal/dependencies/catalog.go` (`R2020b`, `R2023a`, `R2024a`, `R2024b`, `R2025a`, `R2025b`). Running plain `go test ./internal/adaptors/external/matlab` locally without `CI=true` can exit `0` with `R2025b` silently skipped and still sign a passing proof. The signing wrapper must target the exact subtest (`-run '^TestMATLABClientIntegration/R2025b$'`) with `CI=true` (or assert `"Action":"pass"` and zero skips via `go test -json`) before invoking `greensummit sign`.
5. **Missing `git notes` fetch & concurrent push handling**: Default `actions/checkout@v4` (and typical GitLab/TeamCity clones) does not fetch `refs/notes/*`. CI verification jobs must explicitly fetch the `greensummit` note refs (and fail closed if missing when a proof is required). Local signing docs/tasks also need clear fetch/merge/push behavior for `refs/notes/*` when two developers record proofs concurrently.
6. **Hardcoded gate routing & YAGNI scope for `manual:*`**: Keep `buildChecksList` in `internal/tools/ci/plan/plan.go` generic for unhosted dependencies (e.g., emitting `verify-proofs` or `proof-<id>` rather than hardcoding `dep.ID == "matlab"`). Defer `manual:*` checklist UX/registration until an actual manual gate exists, while keeping gate naming open so future `manual:<slug>` gates fit without redesign.

## Proposed Architecture & Requirements

- [CI-PROOF-VENDOR-NEUTRAL] (planned): `internal/tools/ci/proof` and policy files (`.proof/allowed_signers`, `.proof/greensummit-inputs`) contain zero vendor-specific tokens or `.github/` path assumptions. Optional GitHub Commit Status mirroring (`external-test/matlab`) lives strictly in `.github/workflows/ci.yml`.
- [CI-PROOF-PINNED-TOOL] (planned): `greensummit` is pinned to an explicit release version (starting at `v2.2.0`) with SHA-256 checksums per supported OS/arch, verified before execution.
- [CI-PROOF-NO-SKIP-SIGN] (planned): `mise run proof:matlab` runs `TestMATLABClientIntegration/R2025b` with `CI=true` (or verified `go test -json` pass with zero skips) and calls `greensummit sign --gates matlab-R2025b` only after exit `0` with a confirmed pass.
- [CI-PROOF-TRUSTED-POLICY] (planned): `ci proof verify` reads `allowed_signers` and `greensummit-inputs` from the trusted base ref (`--policy-ref` / `CI_BASE_REF`, defaulting to `origin/main` in CI) so PR branches cannot weaken their own verification policy.
- [CI-PROOF-FAIL-CLOSED] (planned): When `plan.json` includes an unhosted dependency (initially `matlab`), `required_checks` includes `verify-proofs` (or `proof-<id>`). `ci proof verify` fetches/inspects the note refs, runs `greensummit covered --platform any --json`, and exits non-zero if any required gate is missing, `UNKNOWN`, or signed by an untrusted key—printing the exact local `mise run proof:<id>` command to remediate.
- [CI-PROOF-INPUT-SYNC] (planned): A check (in `ci proof verify` or `ci arch check`) verifies that each Go-backed proof gate's declared input paths cover the package's real intra-module imports (for `matlab-R2025b`: `internal/adaptors/external/matlab`, `internal/dependencies`, `internal/testutil/requirements`, plus the policy files themselves).

### Planned Minimal Implementation Scope

1. **Policy files**: Add `.proof/allowed_signers` (maintainer Ed25519 SSH public key(s)) and `.proof/greensummit-inputs` (initially covering `matlab-R2025b`). Note the trust boundary explicitly: signing attests *who* ran the test on matching inputs and prevents tampering afterward, matching PR approval trust.
2. **CLI subcommand**: Add `internal/tools/ci/proof` (`verify`, `sign` helper or thin `mise` task) with unit tests covering missing proof, untrusted key, modified input, skipped subtest refusal, and trusted-ref policy loading (using `t.TempDir()` and fake binaries via `mockcli` / fake `greensummit` without requiring live MATLAB or network in tests).
3. **Planner integration**: Update `internal/tools/ci/plan/plan.go` to distinguish hosted vs. unhosted dependencies (or derive unhosted proof checks from `.proof/greensummit-inputs`), add proof policy files to `splitChangedFiles` so policy edits trigger verification, and append the proof check to `required_checks`.
4. **CI & docs**: Wire `refs/notes/*` fetch + `ci proof verify` into `.github/workflows/ci.yml` (plus `.gitlab-ci.yml` and `.teamcity/settings.kts` parity), add optional commit-status mirror in `.github/workflows/ci.yml` only, update `docs/ci-setup.md`, and reconcile/fold `docs/eps/gh-19-ci-dependency-routing.md`.

### Risks & Fallback

- **Supply-chain / bus factor**: `greenharness/greensummit` is a small MIT project (formerly `fredericrous/attest`). Pin version + SHA-256 checksums and keep the Go wrapper contract minimal (`sign`/`verify` over `git notes`) so swapping to `cosign` or a small in-repo `golang.org/x/crypto/ssh` verifier remains straightforward if upstream stalls.
- **Noisy manifest note**: Confirm whether `greensummit sign` logging `no version form: no manifest holds a version field` on Go repos affects exit code or JSON parsing.
- **Notes ref permissions**: Contributors without `git push` access to `refs/notes/*` (e.g., external fork PRs) cannot attach proofs directly; maintainers either run `mise run proof:matlab` locally for approved fork PRs or rely on a documented exception flow.

## Open Questions for Review

1. **Policy directory**: Is `.proof/` (`allowed_signers`, `greensummit-inputs`) preferred over `.ci-proofs/` or another vendor-neutral location?
2. **Rollout mode**: Go immediately fail-closed once the maintainer SSH key is committed and `mise run proof:matlab` is smoke-tested, or run one advisory cycle first?
3. **MATLAB version coverage**: Is a single `matlab-R2025b` gate sufficient for PR gating (with older catalog releases checked manually/periodically), or should multiple release gates be supported from day one?
4. **Input set boundary**: Should `go.mod` / `go.sum` be included in `matlab-R2025b`'s input paths (stricter invalidation on dep bumps) or omitted (fewer re-signs on unrelated module updates)?
5. **External fork PRs & `manual:*`**: Confirm deferring `manual:*` gates until needed, and confirm whether maintainer-signed proofs cover external contributor PRs.

## Acceptance Criteria

- [ ] This EP is reviewed and approved (and questions 1–5 resolved) before changing `plan.json` / CI workflows.
- [ ] Proof policy lives at a vendor-neutral path and is loaded from the trusted base ref during CI verification.
- [ ] `greensummit` release version and SHA-256 checksums are pinned and verified.
- [ ] `mise run proof:matlab` refuses to sign unless `TestMATLABClientIntegration/R2025b` actually executed and passed (zero skips).
- [ ] `ci proof verify` fails closed when an affected unhosted gate lacks a valid trusted proof and prints the exact remediation command.
- [ ] Unit tests cover missing/untrusted/stale proofs, skipped-test rejection, and trusted-policy loading; `mise run lint && mise run test && mise run arch:check && mise run spec:check` pass.
