package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func extractMarkedScript(t *testing.T, doc, beginMarker, endMarker string) string {
	t.Helper()
	_, afterBegin, foundBegin := strings.Cut(doc, beginMarker)
	require.True(t, foundBegin, "missing %s marker", beginMarker)
	body, _, foundEnd := strings.Cut(afterBegin, endMarker)
	require.True(t, foundEnd, "missing %s marker", endMarker)

	lines := strings.Split(strings.Trim(body, "\n"), "\n")
	minIndent := -1
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if minIndent < 0 || indent < minIndent {
			minIndent = indent
		}
	}
	prefix := ""
	if minIndent > 0 {
		prefix = strings.Repeat(" ", minIndent)
	}
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, strings.TrimPrefix(line, prefix))
	}
	return strings.Join(out, "\n")
}

func TestPRHousekeepingWorkflowYAMLAndSecurityContracts(t *testing.T) {
	root := shared.FindModuleRoot()
	raw, err := os.ReadFile(filepath.Join(root, ".github/workflows/pr-housekeeping.yml"))
	require.NoError(t, err)
	doc := string(raw)

	var parsed map[string]any
	require.NoError(t, yaml.Unmarshal(raw, &parsed), "pr-housekeeping.yml must be valid YAML")

	assert.NotContains(t, doc, "pull_request_target", "housekeeping workflow must never use pull_request_target")
	assert.NotContains(t, doc, "actions/checkout", "housekeeping workflow must never check out PR code")

	perms, ok := parsed["permissions"].(map[string]any)
	require.True(t, ok, "top-level permissions: {} must be explicitly empty")
	assert.Empty(t, perms, "top-level permissions must grant zero default scopes")

	shaPinRe := regexp.MustCompile(`uses:\s+actions/create-github-app-token@[0-9a-f]{40}\b`)
	assert.Regexp(t, shaPinRe, doc, "create-github-app-token must be pinned to a 40-char commit SHA")
	assert.Contains(t, doc, "permission-contents: write")
	assert.Contains(t, doc, "permission-pull-requests: write")

	for line := range strings.SplitSeq(doc, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "if:") {
			assert.NotContains(t, trimmed, "secrets.", "steps/jobs `if:` expressions cannot reference `secrets.` directly")
		}
	}
}

func TestPRHousekeeping_UpdateOpenPRsScript(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq not installed; skipping housekeeping shell evaluation")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not installed; skipping housekeeping shell evaluation")
	}

	root := shared.FindModuleRoot()
	raw, err := os.ReadFile(filepath.Join(root, ".github/workflows/pr-housekeeping.yml"))
	require.NoError(t, err)
	script := extractMarkedScript(t, string(raw), "# BEGIN_UPDATE_OPEN_PRS_SCRIPT", "# END_UPDATE_OPEN_PRS_SCRIPT")

	writeFakeGH := func(t *testing.T, serverErrOnPR int) (string, string) {
		t.Helper()
		tmp := t.TempDir()
		binDir := filepath.Join(tmp, "bin")
		require.NoError(t, os.MkdirAll(binDir, 0755))
		logFile := filepath.Join(tmp, "gh_calls.log")

		errPR := "0"
		if serverErrOnPR > 0 {
			errPR = "99"
		}

		fakeGH := `#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> "` + logFile + `"

method="GET"
include_headers=0
endpoint=""
expected_sha=""
while [ $# -gt 0 ]; do
  case "$1" in
    api|--paginate) shift ;;
    -i) include_headers=1; shift ;;
    -X) method="$2"; shift 2 ;;
    -f) expected_sha="$2"; shift 2 ;;
    *) endpoint="$1"; shift ;;
  esac
done

case "${method} ${endpoint}" in
  "GET repos/owner/repo/pulls?state=open&base=main&per_page=100")
    printf '%s' '[{"number":1,"draft":false,"head":{"ref":"feat/up-to-date","sha":"sha111","repo":{"full_name":"owner/repo"}}},{"number":2,"draft":true,"head":{"ref":"feat/draft","sha":"sha222","repo":{"full_name":"owner/repo"}}}]'
    printf '%s\n' '[{"number":3,"draft":false,"head":{"ref":"feat/fork","sha":"sha333","repo":{"full_name":"forker/repo"}}},{"number":4,"draft":false,"head":{"ref":"feat/behind-clean","sha":"sha444","repo":{"full_name":"owner/repo"}}},{"number":5,"draft":false,"head":{"ref":"fix/conflict","sha":"sha555","repo":{"full_name":"owner/repo"}}},{"number":99,"draft":false,"head":{"ref":"fix/server-err","sha":"sha999","repo":{"full_name":"owner/repo"}}}]'
    ;;
  "GET repos/owner/repo/compare/main...sha111")
    printf '%s\n' '{"behind_by":0}'
    ;;
  "GET repos/owner/repo/compare/main...sha444")
    printf '%s\n' '{"behind_by":2}'
    ;;
  "GET repos/owner/repo/compare/main...sha555")
    printf '%s\n' '{"behind_by":1}'
    ;;
  "GET repos/owner/repo/compare/main...sha999")
    if [ "` + errPR + `" = "99" ]; then
      printf '%s\n' '{"behind_by":3}'
    else
      printf '%s\n' '{"behind_by":0}'
    fi
    ;;
  "PUT repos/owner/repo/pulls/4/update-branch")
    [ "$include_headers" -eq 1 ] && printf 'HTTP/2.0 202 Accepted\r\n\r\n'
    printf '{"message":"Updating pull request branch.","expected":"%s"}\n' "$expected_sha"
    ;;
  "PUT repos/owner/repo/pulls/5/update-branch")
    [ "$include_headers" -eq 1 ] && printf 'HTTP/2.0 422 Unprocessable Entity\r\n\r\n'
    printf '%s\n' '{"message":"merge conflict between base and head"}'
    exit 1
    ;;
  "PUT repos/owner/repo/pulls/99/update-branch")
    [ "$include_headers" -eq 1 ] && printf 'HTTP/2.0 500 Internal Server Error\r\n\r\n'
    printf '%s\n' '{"message":"internal error"}'
    exit 1
    ;;
  *)
    printf 'unexpected gh call: %s %s\n' "$method" "$endpoint" >&2
    exit 2
    ;;
esac
`
		require.NoError(t, os.WriteFile(filepath.Join(binDir, "gh"), []byte(fakeGH), 0755))
		return binDir, logFile
	}

	runUpdate := func(binDir, tokenMode, dryRun string) (string, error) {
		cmd := exec.Command("bash", "-c", script)
		cmd.Env = append(
			os.Environ(),
			"PATH="+binDir+":"+os.Getenv("PATH"),
			"REPO=owner/repo",
			"GH_TOKEN=fake-token",
			"TOKEN_MODE="+tokenMode,
			"DRY_RUN="+dryRun,
		)
		out, runErr := cmd.CombinedOutput()
		return string(out), runErr
	}

	t.Run("FailsClosedWhenOptionATokenMissing", func(t *testing.T) {
		binDir, logFile := writeFakeGH(t, 0)
		out, runErr := runUpdate(binDir, "missing", "false")
		require.Error(t, runErr)
		assert.Contains(t, out, "Option A credentials not configured")
		_, statErr := os.Stat(logFile)
		assert.ErrorIs(t, statErr, os.ErrNotExist, "must fail before making any gh API calls")
	})

	t.Run("DryRunPreviewsWithoutOptionASecretsOrMutations", func(t *testing.T) {
		binDir, logFile := writeFakeGH(t, 0)
		out, runErr := runUpdate(binDir, "missing", "true")
		require.NoError(t, runErr, "dry_run output:\n%s", out)
		assert.Contains(t, out, "[DRY RUN] Would update PR #4 (feat/behind-clean) at sha444 (2 commit(s) behind main).")
		assert.Contains(t, out, "[DRY RUN] Would update PR #5 (fix/conflict) at sha555 (1 commit(s) behind main).")

		calls, readErr := os.ReadFile(logFile)
		require.NoError(t, readErr)
		assert.NotContains(t, string(calls), "-X PUT", "dry_run must never call update-branch")
	})

	t.Run("UpdatesCleanBehindPRAndSkipsConflictsDraftsForksAndUpToDate", func(t *testing.T) {
		binDir, logFile := writeFakeGH(t, 0)
		out, runErr := runUpdate(binDir, "app", "false")
		require.NoError(t, runErr, "update output:\n%s", out)
		assert.Contains(t, out, "PR #1 (feat/up-to-date) is already up to date with main; skipping.")
		assert.Contains(t, out, "Updated PR #4 (feat/behind-clean) with latest main (2 commit(s) behind).")
		assert.Contains(t, out, "Skipping PR #5 (fix/conflict) (HTTP 422)")

		callsBytes, readErr := os.ReadFile(logFile)
		require.NoError(t, readErr)
		calls := string(callsBytes)
		assert.Contains(t, calls, "PUT repos/owner/repo/pulls/4/update-branch -f expected_head_sha=sha444")
		assert.NotContains(t, calls, "pulls/2/", "draft PR #2 must not be touched")
		assert.NotContains(t, calls, "pulls/3/", "fork PR #3 must not be touched")
	})

	t.Run("FailsClosedOnUnexpectedServerError", func(t *testing.T) {
		binDir, _ := writeFakeGH(t, 99)
		out, runErr := runUpdate(binDir, "pat", "false")
		require.Error(t, runErr)
		assert.Contains(t, out, "Failed to update PR #99 (fix/server-err) (HTTP 500)")
	})
}

func TestPRHousekeeping_CleanupStaleDraftsScript(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq not installed; skipping housekeeping shell evaluation")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not installed; skipping housekeeping shell evaluation")
	}

	root := shared.FindModuleRoot()
	raw, err := os.ReadFile(filepath.Join(root, ".github/workflows/pr-housekeeping.yml"))
	require.NoError(t, err)
	script := extractMarkedScript(t, string(raw), "# BEGIN_CLEANUP_STALE_DRAFTS_SCRIPT", "# END_CLEANUP_STALE_DRAFTS_SCRIPT")

	// Reference NOW_EPOCH: 2026-12-27T10:00:00Z = 1798365600
	// - 48h warn cutoff:  2026-12-25T10:00:00Z
	// - 96h close cutoff: 2026-12-23T10:00:00Z
	const nowEpoch = "1798365600"

	setupFakeGH := func(t *testing.T) (string, string) {
		t.Helper()
		tmp := t.TempDir()
		binDir := filepath.Join(tmp, "bin")
		require.NoError(t, os.MkdirAll(binDir, 0755))
		logFile := filepath.Join(tmp, "gh_cleanup.log")

		// PR matrix:
		// #10: draft, labeled keep-open, 6d old -> SKIP (exempt via label)
		// #11: draft, touches only docs/eps/gh-11-example.md, 6d old -> SKIP (exempt via EP review)
		// #12: draft, 0 changed files ([]), ~72h old (2026-12-24T09:00:00Z), unwarned -> WARN (no vacuous-truth exemption)
		// #13: draft, code file, ~72h old, already warned 24h ago -> SKIP (no duplicate warning before 96h)
		// #14: draft, code file, ~129h old (2026-12-22T01:00:00Z), warned 47h ago (cron jitter <48h, >=24h), fresh updated_at -> CLOSE
		// #15: draft, code file, ~129h old commit, warned 47h ago, human comment 2h ago -> SKIP (active human comment reset clock)
		// #16: draft, code file, ~129h old, NEVER warned yet -> WARN first (no surprise close without warning)
		// #17: draft in list, ~129h old, warned 47h ago, marked ready (draft: false) on re-fetch -> SKIP (race guard)
		// #18: non-draft -> SKIP
		fakeGH := `#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> "` + logFile + `"

method="GET"
include_headers=0
endpoint=""
while [ $# -gt 0 ]; do
  case "$1" in
    api|--paginate) shift ;;
    -i) include_headers=1; shift ;;
    -X) method="$2"; shift 2 ;;
    -f) shift 2 ;;
    *) endpoint="$1"; shift ;;
  esac
done

case "${method} ${endpoint}" in
  "GET repos/owner/repo/pulls?state=open&per_page=100")
    cat <<'JSON'
[
  {"number":10,"draft":true,"created_at":"2026-12-20T00:00:00Z","updated_at":"2026-12-20T00:00:00Z","labels":[{"name":"keep-open"}]},
  {"number":11,"draft":true,"created_at":"2026-12-20T00:00:00Z","updated_at":"2026-12-20T00:00:00Z","labels":[]},
  {"number":12,"draft":true,"created_at":"2026-12-24T09:00:00Z","updated_at":"2026-12-24T09:00:00Z","labels":[]},
  {"number":13,"draft":true,"created_at":"2026-12-24T09:00:00Z","updated_at":"2026-12-26T10:00:00Z","labels":[]},
  {"number":14,"draft":true,"created_at":"2026-12-22T00:00:00Z","updated_at":"2026-12-27T09:59:00Z","labels":[]},
  {"number":15,"draft":true,"created_at":"2026-12-22T00:00:00Z","updated_at":"2026-12-27T08:00:00Z","labels":[]},
  {"number":16,"draft":true,"created_at":"2026-12-22T00:00:00Z","updated_at":"2026-12-22T00:00:00Z","labels":[]},
  {"number":17,"draft":true,"created_at":"2026-12-22T00:00:00Z","updated_at":"2026-12-22T00:00:00Z","labels":[]},
  {"number":18,"draft":false,"created_at":"2026-12-20T00:00:00Z","updated_at":"2026-12-20T00:00:00Z","labels":[]}
]
JSON
    ;;
  "GET repos/owner/repo/pulls/11/files?per_page=100")
    printf '%s\n' '[{"filename":"docs/eps/gh-11-example.md"}]'
    ;;
  "GET repos/owner/repo/pulls/12/files?per_page=100")
    printf '%s\n' '[]'
    ;;
  "GET repos/owner/repo/pulls/"*"/files?per_page=100")
    printf '%s\n' '[{"filename":"internal/usecases/app/app.go"}]'
    ;;
  "GET repos/owner/repo/pulls/12/commits?per_page=100"|"GET repos/owner/repo/pulls/13/commits?per_page=100")
    printf '%s\n' '[{"commit":{"author":{"date":"2026-12-24T09:00:00Z"},"committer":{"date":"2026-12-24T09:00:00Z"}}}]'
    ;;
  "GET repos/owner/repo/pulls/"*"/commits?per_page=100")
    printf '%s\n' '[{"commit":{"author":{"date":"2026-12-22T01:00:00Z"},"committer":{"date":"2026-12-22T01:00:00Z"}}}]'
    ;;
  "GET repos/owner/repo/issues/13/comments?per_page=100")
    printf '%s\n' '[{"body":"<!-- pr-housekeeping:stale-draft-warning -->\nWarning","created_at":"2026-12-26T10:00:00Z","updated_at":"2026-12-26T10:00:00Z"}]'
    ;;
  "GET repos/owner/repo/issues/14/comments?per_page=100"|"GET repos/owner/repo/issues/17/comments?per_page=100")
    printf '%s\n' '[{"body":"<!-- pr-housekeeping:stale-draft-warning -->\nWarning","created_at":"2026-12-25T11:00:00Z","updated_at":"2026-12-25T11:00:00Z"}]'
    ;;
  "GET repos/owner/repo/issues/15/comments?per_page=100")
    printf '%s\n' '[{"body":"<!-- pr-housekeeping:stale-draft-warning -->\nWarning","created_at":"2026-12-25T11:00:00Z","updated_at":"2026-12-25T11:00:00Z"},{"body":"Still working on this","created_at":"2026-12-27T08:00:00Z","updated_at":"2026-12-27T08:00:00Z"}]'
    ;;
  "GET repos/owner/repo/issues/"*"/comments?per_page=100")
    printf '%s\n' '[]'
    ;;
  "GET repos/owner/repo/pulls/"*"/reviews?per_page=100")
    printf '%s\n' '[]'
    ;;
  "GET repos/owner/repo/pulls/"*"/comments?per_page=100")
    printf '%s\n' '[]'
    ;;
  "GET repos/owner/repo/pulls/12"|"GET repos/owner/repo/pulls/14"|"GET repos/owner/repo/pulls/16")
    printf '%s\n' '{"state":"open","draft":true}'
    ;;
  "GET repos/owner/repo/pulls/17")
    printf '%s\n' '{"state":"open","draft":false}'
    ;;
  "PATCH repos/owner/repo/pulls/14")
    [ "$include_headers" -eq 1 ] && printf 'HTTP/2.0 200 OK\r\n\r\n'
    printf '%s\n' '{"state":"closed"}'
    ;;
  "POST repos/owner/repo/issues/12/comments"|"POST repos/owner/repo/issues/14/comments"|"POST repos/owner/repo/issues/16/comments")
    printf '%s\n' '{"id":1}'
    ;;
  *)
    printf 'unexpected gh call: %s %s\n' "$method" "$endpoint" >&2
    exit 2
    ;;
esac
`
		require.NoError(t, os.WriteFile(filepath.Join(binDir, "gh"), []byte(fakeGH), 0755))
		return binDir, logFile
	}

	runCleanup := func(binDir, dryRun string) (string, error) {
		cmd := exec.Command("bash", "-c", script)
		cmd.Env = append(
			os.Environ(),
			"PATH="+binDir+":"+os.Getenv("PATH"),
			"REPO=owner/repo",
			"GH_TOKEN=fake-token",
			"DRY_RUN="+dryRun,
			"WARN_HOURS=48",
			"CLOSE_HOURS=96",
			"MIN_WARN_GRACE_HOURS=24",
			"NOW_EPOCH="+nowEpoch,
		)
		out, runErr := cmd.CombinedOutput()
		return string(out), runErr
	}

	t.Run("DryRunPreviewsWarningsAndClosuresWithoutMutating", func(t *testing.T) {
		binDir, logFile := setupFakeGH(t)
		out, runErr := runCleanup(binDir, "true")
		require.NoError(t, runErr, "cleanup dry_run output:\n%s", out)

		assert.Contains(t, out, "Skipping Draft PR #10: exempt via label 'keep-open'.")
		assert.Contains(t, out, "Skipping Draft PR #11: touches only docs/eps/")
		assert.Contains(t, out, "[DRY RUN] Would warn stale Draft PR #12")
		assert.Contains(t, out, "Draft PR #13 was already warned")
		assert.Contains(t, out, "[DRY RUN] Would close stale Draft PR #14")
		assert.Contains(t, out, "Draft PR #15 is active")
		assert.Contains(t, out, "[DRY RUN] Would warn stale Draft PR #16")

		callsBytes, readErr := os.ReadFile(logFile)
		require.NoError(t, readErr)
		assert.NotContains(t, string(callsBytes), "-X PATCH")
		assert.NotContains(t, string(callsBytes), "-X POST")
	})

	t.Run("WarnsAt48hClosesAt96hAfterWarningAndHonorsActivityResetsExemptionsAndRaces", func(t *testing.T) {
		binDir, logFile := setupFakeGH(t)
		out, runErr := runCleanup(binDir, "false")
		require.NoError(t, runErr, "cleanup output:\n%s", out)

		assert.Contains(t, out, "Skipping Draft PR #10: exempt via label 'keep-open'.")
		assert.Contains(t, out, "Skipping Draft PR #11: touches only docs/eps/")
		assert.Contains(t, out, "Posted inactivity warning on Draft PR #12")
		assert.Contains(t, out, "Draft PR #13 was already warned")
		assert.Contains(t, out, "Closed stale Draft PR #14")
		assert.Contains(t, out, "Draft PR #15 is active")
		assert.Contains(t, out, "Posted inactivity warning on Draft PR #16")
		assert.Contains(t, out, "Skipping PR #17: no longer an open Draft PR.")

		callsBytes, readErr := os.ReadFile(logFile)
		require.NoError(t, readErr)
		calls := string(callsBytes)

		assert.Contains(t, calls, "-X POST repos/owner/repo/issues/12/comments")
		assert.NotContains(t, calls, "-X PATCH repos/owner/repo/pulls/12")

		assert.Contains(t, calls, "-X PATCH repos/owner/repo/pulls/14")
		assert.Contains(t, calls, "-X POST repos/owner/repo/issues/14/comments")

		assert.Contains(t, calls, "-X POST repos/owner/repo/issues/16/comments")
		assert.NotContains(t, calls, "-X PATCH repos/owner/repo/pulls/16")

		assert.NotContains(t, calls, "pulls/10")
		assert.NotContains(t, calls, "PATCH repos/owner/repo/pulls/11")
		assert.NotContains(t, calls, "POST repos/owner/repo/issues/13/comments")
		assert.NotContains(t, calls, "PATCH repos/owner/repo/pulls/13")
		assert.NotContains(t, calls, "POST repos/owner/repo/issues/15/comments")
		assert.NotContains(t, calls, "PATCH repos/owner/repo/pulls/15")
		assert.NotContains(t, calls, "PATCH repos/owner/repo/pulls/17")
		assert.NotContains(t, calls, "pulls/18")
	})
}
