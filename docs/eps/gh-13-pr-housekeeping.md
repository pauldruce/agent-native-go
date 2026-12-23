---
id: gh-13
status: draft
target_spec: none
---

# gh-13: Automated PR Branch Updates and Stale Draft Cleanup

- **Issue**: [#13](https://github.com/pauldruce/agent-native-go/issues/13)
- **Status**: Draft (awaiting maintainer decision on open trade-offs below)
- **Target**: `.github/workflows/pr-housekeeping.yml` (repo CI automation; no `docs/specs/` delta, no `internal/tools/ci` changes)

## Problem Statement

1. Because the `main` ruleset (ID `29145700`) enforces `strict_required_status_checks_policy: true` on `ci-gate` (GitHub Actions, integration `15368`), merging a PR into `main` leaves other open PRs behind `main` and unmergeable until someone clicks **Update branch**.
2. Abandoned Draft PRs hold `-linked:pr` issue claims indefinitely, blocking the maintenance queue in `AGENTS.md` Rule 7.

## Critique of Issue #13 Requirements

Two requirements in #13 conflict with GitHub platform behavior and this repo's own workflow:

1. **`GITHUB_TOKEN` cannot automatically trigger `ci-gate` without manual approval**
   - Issue #13 asks for both *"Clean updates trigger `ci-gate` automatically"* and *"Use minimal `GITHUB_TOKEN` permissions (`pull-requests: write`, `contents: write`)"*.
   - Per GitHub Docs (*About the GITHUB_TOKEN*), when a workflow using `GITHUB_TOKEN` updates a pull request (including `PUT /repos/{owner}/{repo}/pulls/{pull_number}/update-branch`), the resulting `pull_request` `synchronize` event creates workflow runs in an **`approval-required`** state — a write-access user must click **Approve workflows to run** before `ci-gate` executes.
   - Using `workflow_dispatch` as a workaround does **not** satisfy branch ruleset required checks: per GitHub Docs (*Troubleshooting required status checks*), checks from workflow jobs are evaluated for a PR only when triggered by `push`, `pull_request`, `pull_request_review`, `pull_request_target`, `deployment`, or `deployment_status`.
   - GitHub Merge Queues are also unavailable here because `pauldruce/agent-native-go` is owned by a personal account rather than an organization.
   - Net effect: using `GITHUB_TOKEN` alone trades clicking **Update branch** for clicking **Approve workflows to run** on every auto-updated PR.

2. **Unconditional 48-hour Draft PR closing conflicts with EP review**
   - Per `AGENTS.md` Rule 7, feature/contract PRs stay as Draft PRs holding a `status: draft` EP while awaiting human review.
   - Closing all Draft PRs after 48 hours of inactivity will close pending EP reviews over weekends and return those issues to `-linked:pr`, causing duplicate EP drafts.
   - Checking only `pr.updated_at` is also inaccurate because label or title edits reset it.

## Options & Recommended Design

### Part 1: Keeping Open Non-Draft PRs Current with `main`

| Option | Token / Repo Change | Auto-runs `ci-gate`? | Trade-off |
| :--- | :--- | :--- | :--- |
| **A *(Recommended if keeping `strict: true`)*** | GitHub App installation token (via SHA-pinned `actions/create-github-app-token`, repo-scoped `contents: write` + `pull-requests: write`) — or a repo-scoped fine-grained PAT secret `PR_HOUSEKEEPING_TOKEN` — used **only** for `update-branch` | Yes | Requires one-time secret setup by the maintainer; eliminates both **Update branch** and **Approve workflows to run** clicks. |
| **B** | Built-in `GITHUB_TOKEN` only (`pull-requests: write`, `contents: write`) | No (`approval-required`) | Zero extra secrets, but updated PRs still stall waiting for a human to approve the workflow run. |
| **C** | Disable `strict_required_status_checks_policy` on ruleset `main` (drop auto-update job entirely) | N/A (not needed for clean PRs) | Zero secrets and zero workflow code; clean PRs merge without updating, while post-merge `main` CI and agent conflict-fixing catch issues. Two green PRs can still break `main` semantically until post-merge CI flags it. |

Regardless of Option A or B:
- Trigger only on `push: branches: [main]` (plus `workflow_dispatch` for manual testing), **never** `pull_request_target`, and never check out PR head code.
- Query open PRs targeting `main` with `draft == false` and same-repo head (skip forks cleanly if maintainers cannot push).
- Check comparison status (`GET /repos/{owner}/{repo}/compare/{base}...{head}`) and skip PRs where `behind_by == 0`.
- Pass `expected_head_sha` to `PUT /repos/{owner}/{repo}/pulls/{pull_number}/update-branch` for optimistic locking.
- Skip `403`/`422` responses (merge conflicts, fork permissions, stale head SHA races) with a log notice instead of failing the workflow.

### Part 2: Stale Draft PR Cleanup

- Run on a daily `schedule` cron (plus `workflow_dispatch` with a `dry_run` boolean defaulting to `true`) using a **separate job** with minimal `GITHUB_TOKEN` permissions (`pull-requests: write`, `contents: read`).
- Compute last activity from `max(latest commit date, latest issue comment, latest PR review, latest review comment)` rather than `pr.updated_at`.
- **Proposed exemption & threshold** *(please confirm preference)*:
  - Skip Draft PRs carrying a `keep-open` (or `ep-review`) label **or** whose diff touches only `docs/eps/` — or use a longer window (e.g., 7 days for EP drafts, 48h/72h for implementation drafts, or post a warning comment at 48h and close at 72h).
- On close, post a concise comment noting the inactivity window, how to reopen, and that any linked issue is now back in the `-linked:pr` queue.
- Ignore already-closed or concurrently updated PRs gracefully.

### Architecture & Vendor-Neutrality Impact

- Lives strictly in `.github/workflows/pr-housekeeping.yml` (using `gh` CLI / `jq` on `ubuntu-latest`, or SHA-pinned actions only).
- Zero changes to `internal/tools/ci` (remains vendor-neutral), `docs/arch.yaml`, `docs/diagrams/`, `docs/specs/calculator.md`, or Wire/mock generation.

## Decisions Requested Before Implementation

1. **Part 1**: Do you prefer **Option A** (GitHub App token or fine-grained PAT secret — please specify secret name(s)), **Option B** (`GITHUB_TOKEN` accepting manual workflow approval), or **Option C** (disable `strict_required_status_checks_policy` on `main` and omit auto-update)?
2. **Part 2**: Confirm the Draft PR inactivity threshold (`48h`, `72h`, or warn-then-close) and exemption rule (e.g., `keep-open` label, `docs/eps/`-only Draft PRs, or both).

## Verification Plan (Once Approved)

1. Implement `.github/workflows/pr-housekeeping.yml` per the chosen options (with SHA-pinned actions and per-job minimal `permissions:`).
2. Validate YAML syntax (and `actionlint` if installed in CI/locally) and ensure `mise run lint`, `mise run test`, `mise run arch:check`, and `mise run spec:check` pass.
3. Archive this EP to `docs/eps/archive/gh-13-pr-housekeeping.md` (`status: folded`, or `status: rejected` if Option C + no cleanup is chosen) in the implementation PR.
4. After merge to `main`, run the cleanup job via `workflow_dispatch` with `dry_run: true` first to verify candidate detection safely.
