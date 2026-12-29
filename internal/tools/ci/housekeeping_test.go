package main_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestPRHousekeepingWorkflowYAMLAndSecurityContracts(t *testing.T) {
	raw, doc := readWorkflowFile(t)

	var parsed map[string]any
	require.NoError(t, yaml.Unmarshal(raw, &parsed), "pr-housekeeping.yml must be valid YAML")

	assert.NotContains(t, doc, "pull_request_target", "housekeeping workflow must never use pull_request_target")
	assert.NotContains(t, doc, "actions/checkout", "housekeeping workflow must never check out PR code")

	perms, ok := parsed["permissions"].(map[string]any)
	require.True(t, ok, "top-level permissions: {} must be explicitly empty")
	assert.Empty(t, perms, "top-level permissions must grant zero default scopes")

	jobs, ok := parsed["jobs"].(map[string]any)
	require.True(t, ok, "workflow must define jobs")

	updateJob, ok := jobs["update-open-prs"].(map[string]any)
	require.True(t, ok, "workflow must define update-open-prs job")
	assert.Equal(t, map[string]any{
		"contents":      "read",
		"pull-requests": "read",
	}, updateJob["permissions"])

	cleanupJob, ok := jobs["cleanup-stale-drafts"].(map[string]any)
	require.True(t, ok, "workflow must define cleanup-stale-drafts job")
	assert.Equal(t, map[string]any{
		"contents":      "read",
		"pull-requests": "write",
	}, cleanupJob["permissions"])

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
	requireHousekeepingTools(t)

	_, doc := readWorkflowFile(t)
	script := extractMarkedScript(t, doc, "# BEGIN_UPDATE_OPEN_PRS_SCRIPT", "# END_UPDATE_OPEN_PRS_SCRIPT")

	const pullsEndpoint = "GET repos/owner/repo/pulls?state=open&base=main&per_page=100"

	prJSON := func(number int, draft bool, ref, sha, repoFullName string) map[string]any {
		var repo any
		if repoFullName != "" {
			repo = map[string]any{"full_name": repoFullName}
		}
		return map[string]any{
			"number": number,
			"draft":  draft,
			"head": map[string]any{
				"ref":  ref,
				"sha":  sha,
				"repo": repo,
			},
		}
	}

	t.Run("FailsClosedWhenOptionATokenMissing", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{})

		out, err := gh.run(script, "TOKEN_MODE=missing", "DRY_RUN=false")
		require.Error(t, err)
		assert.Contains(t, out, "Option A credentials not configured")
		assert.Empty(t, gh.calls(t), "must fail before making any gh API calls")
	})

	t.Run("DryRunPreviewsWithoutOptionASecretsOrMutations", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{
			pullsEndpoint: {
				Body: mustJSON(t, []any{prJSON(4, false, "feat/behind", "sha444", "owner/repo")}),
			},
			"GET repos/owner/repo/compare/main...sha444": {
				Body: `{"behind_by":2}`,
			},
		})

		out, err := gh.run(script, "TOKEN_MODE=missing", "DRY_RUN=true")
		require.NoError(t, err, "output:\n%s", out)
		assert.Contains(t, out, "[DRY RUN]")
		assert.Empty(t, gh.mutatingCalls(t))
	})

	t.Run("EmptyCandidateListExitsCleanly", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{
			pullsEndpoint: {Body: `[]`},
		})

		out, err := gh.run(script, "TOKEN_MODE=app", "DRY_RUN=false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Empty(t, gh.mutatingCalls(t))
	})

	t.Run("UpdatesBehindPRWithExpectedHeadSHA", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{
			pullsEndpoint: {
				Body: mustJSON(t, []any{prJSON(4, false, "feat/behind", "sha444", "owner/repo")}),
			},
			"GET repos/owner/repo/compare/main...sha444": {
				Body: `{"behind_by":2}`,
			},
			"PUT repos/owner/repo/pulls/4/update-branch": {
				Status: 202,
				Body:   `{"message":"Updating pull request branch."}`,
			},
		})

		out, err := gh.run(script, "TOKEN_MODE=app", "DRY_RUN=false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Equal(t, []ghCall{{
			Method:   "PUT",
			Endpoint: "repos/owner/repo/pulls/4/update-branch",
			Fields:   map[string]string{"expected_head_sha": "sha444"},
		}}, gh.mutatingCalls(t))
	})

	t.Run("SkipsUpToDateDraftForkAndDeletedForkPRs", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{
			pullsEndpoint: {
				Body: mustJSON(t, []any{
					prJSON(1, false, "feat/up-to-date", "sha111", "owner/repo"),
					prJSON(2, true, "feat/draft", "sha222", "owner/repo"),
					prJSON(3, false, "feat/fork", "sha333", "forker/repo"),
					prJSON(4, false, "feat/deleted-fork", "sha444", ""),
				}),
			},
			"GET repos/owner/repo/compare/main...sha111": {
				Body: `{"behind_by":0}`,
			},
		})

		out, err := gh.run(script, "TOKEN_MODE=app", "DRY_RUN=false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Empty(t, gh.mutatingCalls(t))
	})

	t.Run("HandlesPaginatedPullRequestResponses", func(t *testing.T) {
		page1 := mustJSON(t, []any{prJSON(10, false, "feat/page-1", "sha10", "owner/repo")})
		page2 := mustJSON(t, []any{prJSON(11, false, "feat/page-2", "sha11", "owner/repo")})

		gh := newFakeGH(t, map[string]ghRoute{
			pullsEndpoint:                               {Body: page1 + "\n" + page2},
			"GET repos/owner/repo/compare/main...sha10": {Body: `{"behind_by":1}`},
			"GET repos/owner/repo/compare/main...sha11": {Body: `{"behind_by":3}`},
			"PUT repos/owner/repo/pulls/10/update-branch": {
				Status: 202,
				Body:   `{}`,
			},
			"PUT repos/owner/repo/pulls/11/update-branch": {
				Status: 202,
				Body:   `{}`,
			},
		})

		out, err := gh.run(script, "TOKEN_MODE=app", "DRY_RUN=false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Equal(t, []ghCall{
			{
				Method:   "PUT",
				Endpoint: "repos/owner/repo/pulls/10/update-branch",
				Fields:   map[string]string{"expected_head_sha": "sha10"},
			},
			{
				Method:   "PUT",
				Endpoint: "repos/owner/repo/pulls/11/update-branch",
				Fields:   map[string]string{"expected_head_sha": "sha11"},
			},
		}, gh.mutatingCalls(t))
	})

	t.Run("SkipsWhenCompareFailsAndContinuesToNextPR", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{
			pullsEndpoint: {
				Body: mustJSON(t, []any{
					prJSON(1, false, "feat/compare-err", "sha111", "owner/repo"),
					prJSON(2, false, "feat/clean", "sha222", "owner/repo"),
				}),
			},
			"GET repos/owner/repo/compare/main...sha111": {
				Body:     `{"message":"Not Found"}`,
				ExitCode: 1,
			},
			"GET repos/owner/repo/compare/main...sha222": {
				Body: `{"behind_by":1}`,
			},
			"PUT repos/owner/repo/pulls/2/update-branch": {
				Status: 202,
				Body:   `{}`,
			},
		})

		out, err := gh.run(script, "TOKEN_MODE=app", "DRY_RUN=false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Contains(t, out, "unable to compare")
		assert.Equal(t, []ghCall{{
			Method:   "PUT",
			Endpoint: "repos/owner/repo/pulls/2/update-branch",
			Fields:   map[string]string{"expected_head_sha": "sha222"},
		}}, gh.mutatingCalls(t))
	})

	t.Run("SkipsMergeConflictOrStaleHead422", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{
			pullsEndpoint: {
				Body: mustJSON(t, []any{prJSON(5, false, "fix/conflict", "sha555", "owner/repo")}),
			},
			"GET repos/owner/repo/compare/main...sha555": {
				Body: `{"behind_by":1}`,
			},
			"PUT repos/owner/repo/pulls/5/update-branch": {
				Status:   422,
				Body:     `{"message":"merge conflict"}`,
				ExitCode: 1,
			},
		})

		out, err := gh.run(script, "TOKEN_MODE=app", "DRY_RUN=false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Contains(t, out, "HTTP 422")
	})

	t.Run("ParsesHTTPStatusEvenWhenStderrPrecedesHeaders", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{
			pullsEndpoint: {
				Body: mustJSON(t, []any{prJSON(5, false, "fix/conflict", "sha555", "owner/repo")}),
			},
			"GET repos/owner/repo/compare/main...sha555": {
				Body: `{"behind_by":1}`,
			},
			"PUT repos/owner/repo/pulls/5/update-branch": {
				Stderr:   "warning: gh cli notice before response headers",
				Status:   422,
				Body:     `{"message":"merge conflict"}`,
				ExitCode: 1,
			},
		})

		out, err := gh.run(script, "TOKEN_MODE=app", "DRY_RUN=false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Contains(t, out, "HTTP 422")
	})

	t.Run("FailsClosedOnPermissionError403", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{
			pullsEndpoint: {
				Body: mustJSON(t, []any{prJSON(6, false, "fix/forbidden", "sha666", "owner/repo")}),
			},
			"GET repos/owner/repo/compare/main...sha666": {
				Body: `{"behind_by":2}`,
			},
			"PUT repos/owner/repo/pulls/6/update-branch": {
				Status:   403,
				Body:     `{"message":"Resource not accessible by integration"}`,
				ExitCode: 1,
			},
		})

		out, err := gh.run(script, "TOKEN_MODE=app", "DRY_RUN=false")
		require.Error(t, err)
		assert.Contains(t, out, "HTTP 403")
	})

	t.Run("FailsClosedOnUnexpectedServerError500", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{
			pullsEndpoint: {
				Body: mustJSON(t, []any{prJSON(99, false, "fix/server-err", "sha999", "owner/repo")}),
			},
			"GET repos/owner/repo/compare/main...sha999": {
				Body: `{"behind_by":3}`,
			},
			"PUT repos/owner/repo/pulls/99/update-branch": {
				Status:   500,
				Body:     `{"message":"internal error"}`,
				ExitCode: 1,
			},
		})

		out, err := gh.run(script, "TOKEN_MODE=pat", "DRY_RUN=false")
		require.Error(t, err)
		assert.Contains(t, out, "HTTP 500")
	})
}
