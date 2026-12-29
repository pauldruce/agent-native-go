---
id: gh-13
status: folded
target_spec: none
---

# gh-13: Automated PR Branch Updates and Stale Draft Cleanup

- **Issue**: [#13](https://github.com/pauldruce/agent-native-go/issues/13)
- **Status**: Folded into `.github/workflows/pr-housekeeping.yml` and `docs/ci-setup.md`
- **Target**: `.github/workflows/pr-housekeeping.yml` (repo CI automation; no `docs/specs/` delta, no `internal/tools/ci` changes)

## Problem Statement

1. Because the `main` ruleset (ID `29145700`) enforces `strict_required_status_checks_policy: true` on `ci-gate` (GitHub Actions, integration `15368`), merging a PR into `main` leaves other open PRs behind `main` and unmergeable until someone clicks **Update branch**.
2. Abandoned Draft PRs hold `-linked:pr` issue claims indefinitely, blocking the maintenance queue in `AGENTS.md` Rule 7.

## Critique & Approved Decisions

1. **Option A selected for `update-open-prs` (GitHub App token or repo-scoped fine-grained PAT)**:
   - Updating a PR with the built-in `GITHUB_TOKEN` creates a `pull_request` `synchronize` run in `approval-required` state, which does not run `ci-gate` automatically.
   - `update-open-prs` mints a short-lived GitHub App installation token via SHA-pinned `actions/create-github-app-token` (`PR_HOUSEKEEPING_APP_CLIENT_ID` / `PR_HOUSEKEEPING_APP_ID` + `PR_HOUSEKEEPING_APP_PRIVATE_KEY`, scoped to `contents: write` and `pull-requests: write`) or uses a repo-scoped fine-grained PAT (`PR_HOUSEKEEPING_TOKEN`), and fails closed if neither is configured (while allowing `workflow_dispatch` `dry_run: true` previews).
   - Triggers only on `push: branches: [main]` (and `workflow_dispatch`), never `pull_request_target`, never checks out PR code, skips PRs with `behind_by == 0`, passes `expected_head_sha` to `PUT /repos/{owner}/{repo}/pulls/{pull_number}/update-branch`, skips `422` conflicts or stale head SHA races cleanly, and fails closed on `403` permission errors.

2. **Warn-at-48h (2 days) / close-at-96h (4 days) exact-activity Draft PR cleanup with EP-review exemptions**:
   - `cleanup-stale-drafts` runs on a daily cron (`17 3 * * *`) plus `workflow_dispatch` (`dry_run: true` by default) in a separate job using minimal `GITHUB_TOKEN` permissions (`contents: read`, `pull-requests: write`).
   - Exempts Draft PRs carrying a `keep-open` or `ep-review` label and Draft PRs whose non-empty changed file list touches only `docs/eps/` (protecting pending human EP reviews without exempting 0-file abandoned claim PRs).
   - Computes real activity as `max(pr.created_at, commit dates, non-housekeeping issue comments, PR reviews, inline review comments)` (ignoring `pr.updated_at` and ignoring `<!-- pr-housekeeping:stale-draft-warning -->` bot comments so warnings do not reset the inactivity clock).
   - Posts a single warning comment after 48h (2 days) of inactivity, and closes the Draft PR after 96h (4 days) of total inactivity (requiring at least 24h since a prior warning so pre-existing old Draft PRs still receive a warning first) with a comment returning any linked issue to the `-linked:pr` queue.
