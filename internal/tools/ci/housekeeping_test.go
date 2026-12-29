package main_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

const (
	warnMarker  = "<!-- pr-housekeeping:stale-draft-warning -->"
	closeMarker = "<!-- pr-housekeeping:stale-draft-closed -->"
)

type ghRoute struct {
	Status   int    `json:"status,omitempty"`
	Body     string `json:"body"`
	Stderr   string `json:"stderr,omitempty"`
	ExitCode int    `json:"exit_code,omitempty"`
}

type ghCall struct {
	Method   string            `json:"method"`
	Endpoint string            `json:"endpoint"`
	Fields   map[string]string `json:"fields"`
}

type fakeGH struct {
	binDir  string
	logFile string
}

// newFakeGH installs a strict fake `gh` binary on PATH. Any unstubbed
// "<METHOD> <endpoint>" call fails immediately with exit code 2.
func newFakeGH(t *testing.T, routes map[string]ghRoute) *fakeGH {
	t.Helper()
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	require.NoError(t, os.MkdirAll(binDir, 0755))

	routesFile := filepath.Join(tmp, "routes.json")
	routesJSON, err := json.Marshal(routes)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(routesFile, routesJSON, 0600))
	logFile := filepath.Join(tmp, "calls.jsonl")

	const shim = `#!/usr/bin/env bash
set -euo pipefail
method="GET"; include_headers=0; endpoint=""; fields="{}"
while [ $# -gt 0 ]; do
  case "$1" in
    api|--paginate) shift ;;
    -i) include_headers=1; shift ;;
    -X) method="$2"; shift 2 ;;
    -f) kv="$2"; fields=$(jq -cn --argjson f "$fields" --arg k "${kv%%=*}" --arg v "${kv#*=}" '$f + {($k): $v}'); shift 2 ;;
    *) endpoint="$1"; shift ;;
  esac
done
jq -cn --arg m "$method" --arg e "$endpoint" --argjson f "$fields" '{method:$m, endpoint:$e, fields:$f}' >> "$FAKE_GH_LOG"
key="${method} ${endpoint}"
jq -e --arg k "$key" 'has($k)' "$FAKE_GH_ROUTES" >/dev/null || { printf 'unexpected gh call: %s\n' "$key" >&2; exit 2; }
status=$(jq -r --arg k "$key" '.[$k].status // 0' "$FAKE_GH_ROUTES")
stderr_msg=$(jq -r --arg k "$key" '.[$k].stderr // ""' "$FAKE_GH_ROUTES")
body=$(jq -r --arg k "$key" '.[$k].body // ""' "$FAKE_GH_ROUTES")
exit_code=$(jq -r --arg k "$key" '.[$k].exit_code // 0' "$FAKE_GH_ROUTES")
[ -n "$stderr_msg" ] && printf '%s\n' "$stderr_msg" >&2
[ "$include_headers" -eq 1 ] && [ "$status" -gt 0 ] && printf 'HTTP/2.0 %s Status\r\n\r\n' "$status"
[ -n "$body" ] && printf '%s' "$body"
exit "$exit_code"
`
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "shim.sh"), []byte(shim), 0755))
	wrapper := fmt.Sprintf("#!/usr/bin/env bash\nFAKE_GH_ROUTES=%q FAKE_GH_LOG=%q exec bash %q \"$@\"\n",
		routesFile, logFile, filepath.Join(tmp, "shim.sh"))
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "gh"), []byte(wrapper), 0755))
	return &fakeGH{binDir: binDir, logFile: logFile}
}

func (f *fakeGH) run(script string, extraEnv ...string) (string, error) {
	cmd := exec.Command("bash", "-c", script)
	env := append(os.Environ(), "PATH="+f.binDir+":"+os.Getenv("PATH"), "REPO=owner/repo", "GH_TOKEN=fake-token")
	env = append(env, extraEnv...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (f *fakeGH) calls(t *testing.T) []ghCall {
	t.Helper()
	data, err := os.ReadFile(f.logFile)
	if os.IsNotExist(err) || strings.TrimSpace(string(data)) == "" {
		return nil
	}
	require.NoError(t, err)
	var out []ghCall
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		var c ghCall
		require.NoError(t, json.Unmarshal([]byte(line), &c))
		out = append(out, c)
	}
	return out
}

func (f *fakeGH) writeCalls(t *testing.T) []ghCall {
	t.Helper()
	var out []ghCall
	for _, c := range f.calls(t) {
		if c.Method != "GET" {
			out = append(out, c)
		}
	}
	return out
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

func readWorkflowScript(t *testing.T, beginMarker, endMarker string) string {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq not installed; skipping housekeeping shell evaluation")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not installed; skipping housekeeping shell evaluation")
	}
	raw, err := os.ReadFile(filepath.Join(shared.FindModuleRoot(), ".github/workflows/pr-housekeeping.yml"))
	require.NoError(t, err)
	_, after, ok := strings.Cut(string(raw), beginMarker)
	require.True(t, ok, "missing %s", beginMarker)
	body, _, ok := strings.Cut(after, endMarker)
	require.True(t, ok, "missing %s", endMarker)

	lines := strings.Split(strings.Trim(body, "\n"), "\n")
	minIndent := -1
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			if ind := len(l) - len(strings.TrimLeft(l, " ")); minIndent < 0 || ind < minIndent {
				minIndent = ind
			}
		}
	}
	prefix := ""
	if minIndent > 0 {
		prefix = strings.Repeat(" ", minIndent)
	}
	for i, l := range lines {
		lines[i] = strings.TrimPrefix(l, prefix)
	}
	return strings.Join(lines, "\n")
}

func openPR(number int, draft bool, ref, sha, repoFullName string) map[string]any {
	var repo any
	if repoFullName != "" {
		repo = map[string]any{"full_name": repoFullName}
	}
	return map[string]any{"number": number, "draft": draft, "head": map[string]any{"ref": ref, "sha": sha, "repo": repo}}
}

func draftActivityRoutes(t *testing.T, number int, files, commitDates []string, extra map[string]ghRoute) map[string]ghRoute {
	t.Helper()
	fileObjs := make([]map[string]string, 0, len(files))
	for _, f := range files {
		fileObjs = append(fileObjs, map[string]string{"filename": f})
	}
	commitObjs := make([]map[string]any, 0, len(commitDates))
	for _, d := range commitDates {
		commitObjs = append(commitObjs, map[string]any{"commit": map[string]any{
			"author": map[string]string{"date": d}, "committer": map[string]string{"date": d},
		}})
	}
	p := fmt.Sprintf("repos/owner/repo/pulls/%d", number)
	ic := fmt.Sprintf("repos/owner/repo/issues/%d/comments", number)
	routes := map[string]ghRoute{
		"GET " + p + "/files?per_page=100":    {Body: mustJSON(t, fileObjs)},
		"GET " + p + "/commits?per_page=100":  {Body: mustJSON(t, commitObjs)},
		"GET " + ic + "?per_page=100":         {Body: `[]`},
		"GET " + p + "/reviews?per_page=100":  {Body: `[]`},
		"GET " + p + "/comments?per_page=100": {Body: `[]`},
		"GET " + p:                            {Body: `{"state":"open","draft":true}`},
		"PATCH " + p:                          {Status: 200, Body: `{"state":"closed"}`},
		"POST " + ic:                          {Status: 201, Body: `{"id":1}`},
	}
	maps.Copy(routes, extra)
	return routes
}

func warningComment(at string) map[string]any {
	return map[string]any{"body": warnMarker + "\nWarning", "created_at": at, "updated_at": at}
}

func humanComment(body, at string) map[string]any {
	return map[string]any{"body": body, "created_at": at, "updated_at": at}
}

func TestPRHousekeepingWorkflowYAMLAndSecurityContracts(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(shared.FindModuleRoot(), ".github/workflows/pr-housekeeping.yml"))
	require.NoError(t, err)
	doc := string(raw)

	var parsed map[string]any
	require.NoError(t, yaml.Unmarshal(raw, &parsed))
	assert.NotContains(t, doc, "pull_request_target")
	assert.NotContains(t, doc, "actions/checkout")

	perms, ok := parsed["permissions"].(map[string]any)
	require.True(t, ok, "top-level permissions: {} must be explicitly empty")
	assert.Empty(t, perms)

	jobs := parsed["jobs"].(map[string]any)
	assert.Equal(t, map[string]any{"contents": "read", "pull-requests": "read"}, jobs["update-open-prs"].(map[string]any)["permissions"])
	assert.Equal(t, map[string]any{"contents": "read", "pull-requests": "write"}, jobs["cleanup-stale-drafts"].(map[string]any)["permissions"])

	assert.Regexp(t, `uses:\s+actions/create-github-app-token@[0-9a-f]{40}\b`, doc)
	assert.Contains(t, doc, "permission-contents: write")
	assert.Contains(t, doc, "permission-pull-requests: write")

	for line := range strings.SplitSeq(doc, "\n") {
		if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "if:") {
			assert.NotContains(t, trimmed, "secrets.", "if: expressions cannot reference secrets directly")
		}
	}
}

func TestPRHousekeeping_UpdateOpenPRsScript(t *testing.T) {
	script := readWorkflowScript(t, "# BEGIN_UPDATE_OPEN_PRS_SCRIPT", "# END_UPDATE_OPEN_PRS_SCRIPT")
	const listOpen = "GET repos/owner/repo/pulls?state=open&base=main&per_page=100"

	t.Run("FailsClosedWithoutCredentials", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{})
		out, err := gh.run(script, "TOKEN_MODE=missing", "DRY_RUN=false")
		require.Error(t, err)
		assert.Contains(t, out, "Option A credentials not configured")
		assert.Empty(t, gh.calls(t))
	})

	t.Run("DryRunPreviewsWithoutMutating", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{
			listOpen:                                    {Body: mustJSON(t, []any{openPR(4, false, "feat/behind", "sha4", "owner/repo")})},
			"GET repos/owner/repo/compare/main...sha4": {Body: `{"behind_by":2}`},
		})
		out, err := gh.run(script, "TOKEN_MODE=missing", "DRY_RUN=true")
		require.NoError(t, err, out)
		assert.Contains(t, out, "[DRY RUN]")
		assert.Empty(t, gh.writeCalls(t))
	})

	t.Run("EmptyListAndNonEligiblePRsAreSkipped", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{
			listOpen: {Body: mustJSON(t, []any{
				openPR(1, false, "feat/up-to-date", "sha1", "owner/repo"),
				openPR(2, true, "feat/draft", "sha2", "owner/repo"),
				openPR(3, false, "feat/fork", "sha3", "forker/repo"),
				openPR(4, false, "feat/deleted-fork", "sha4", ""),
			})},
			"GET repos/owner/repo/compare/main...sha1": {Body: `{"behind_by":0}`},
		})
		out, err := gh.run(script, "TOKEN_MODE=app", "DRY_RUN=false")
		require.NoError(t, err, out)
		assert.Empty(t, gh.writeCalls(t))
	})

	t.Run("UpdatesPaginatedBehindPRsWithExpectedHeadSHA", func(t *testing.T) {
		page1 := mustJSON(t, []any{openPR(10, false, "feat/p1", "sha10", "owner/repo")})
		page2 := mustJSON(t, []any{openPR(11, false, "feat/p2", "sha11", "owner/repo")})
		gh := newFakeGH(t, map[string]ghRoute{
			listOpen:                                     {Body: page1 + "\n" + page2},
			"GET repos/owner/repo/compare/main...sha10": {Body: `{"behind_by":1}`},
			"GET repos/owner/repo/compare/main...sha11": {Body: `{"behind_by":3}`},
			"PUT repos/owner/repo/pulls/10/update-branch": {Status: 202, Body: `{}`},
			"PUT repos/owner/repo/pulls/11/update-branch": {Status: 202, Body: `{}`},
		})
		out, err := gh.run(script, "TOKEN_MODE=app", "DRY_RUN=false")
		require.NoError(t, err, out)
		assert.Equal(t, []ghCall{
			{Method: "PUT", Endpoint: "repos/owner/repo/pulls/10/update-branch", Fields: map[string]string{"expected_head_sha": "sha10"}},
			{Method: "PUT", Endpoint: "repos/owner/repo/pulls/11/update-branch", Fields: map[string]string{"expected_head_sha": "sha11"}},
		}, gh.writeCalls(t))
	})

	t.Run("SkipsCompareErrorAndContinues", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{
			listOpen: {Body: mustJSON(t, []any{
				openPR(1, false, "feat/err", "sha1", "owner/repo"),
				openPR(2, false, "feat/ok", "sha2", "owner/repo"),
			})},
			"GET repos/owner/repo/compare/main...sha1":  {Body: `{"message":"Not Found"}`, ExitCode: 1},
			"GET repos/owner/repo/compare/main...sha2":  {Body: `{"behind_by":1}`},
			"PUT repos/owner/repo/pulls/2/update-branch": {Status: 202, Body: `{}`},
		})
		out, err := gh.run(script, "TOKEN_MODE=app", "DRY_RUN=false")
		require.NoError(t, err, out)
		assert.Len(t, gh.writeCalls(t), 1)
		assert.Equal(t, "repos/owner/repo/pulls/2/update-branch", gh.writeCalls(t)[0].Endpoint)
	})

	t.Run("Skips422ConflictEvenWithStderrBeforeHeaders", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{
			listOpen:                                     {Body: mustJSON(t, []any{openPR(5, false, "fix/conflict", "sha5", "owner/repo")})},
			"GET repos/owner/repo/compare/main...sha5":  {Body: `{"behind_by":1}`},
			"PUT repos/owner/repo/pulls/5/update-branch": {Stderr: "warning: notice before headers", Status: 422, Body: `{}`, ExitCode: 1},
		})
		out, err := gh.run(script, "TOKEN_MODE=app", "DRY_RUN=false")
		require.NoError(t, err, out)
		assert.Contains(t, out, "HTTP 422")
	})

	for _, status := range []int{403, 500} {
		t.Run("FailsClosedOnHTTP"+strconv.Itoa(status), func(t *testing.T) {
			gh := newFakeGH(t, map[string]ghRoute{
				listOpen:                                      {Body: mustJSON(t, []any{openPR(6, false, "fix/err", "sha6", "owner/repo")})},
				"GET repos/owner/repo/compare/main...sha6":   {Body: `{"behind_by":2}`},
				"PUT repos/owner/repo/pulls/6/update-branch": {Status: status, Body: `{}`, ExitCode: 1},
			})
			out, err := gh.run(script, "TOKEN_MODE=pat", "DRY_RUN=false")
			require.Error(t, err)
			assert.Contains(t, out, fmt.Sprintf("HTTP %d", status))
		})
	}
}

func TestPRHousekeeping_CleanupStaleDraftsScript(t *testing.T) {
	script := readWorkflowScript(t, "# BEGIN_CLEANUP_STALE_DRAFTS_SCRIPT", "# END_CLEANUP_STALE_DRAFTS_SCRIPT")
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	ts := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	run := func(gh *fakeGH, dryRun string) (string, error) {
		return gh.run(script, "DRY_RUN="+dryRun, "WARN_HOURS=48", "CLOSE_HOURS=96", "MIN_WARN_GRACE_HOURS=24", "NOW_EPOCH="+strconv.FormatInt(now.Unix(), 10))
	}
	draftRow := func(number int, draft bool, age time.Duration, labels ...string) map[string]any {
		lbls := make([]map[string]string, 0, len(labels))
		for _, l := range labels {
			lbls = append(lbls, map[string]string{"name": l})
		}
		return map[string]any{"number": number, "draft": draft, "created_at": ts(-age), "updated_at": ts(-time.Minute), "labels": lbls}
	}

	cases := []struct {
		name      string
		dryRun    string
		pull      map[string]any
		files     []string
		commits   []string
		extra     map[string]ghRoute
		wantErr   bool
		wantWrite []string // "METHOD endpoint"
		wantBody  string
	}{
		{name: "SkipsNonDraft", pull: draftRow(1, false, 200*time.Hour)},
		{name: "SkipsKeepOpenLabel", pull: draftRow(1, true, 150*time.Hour, "keep-open")},
		{name: "SkipsEPReviewLabel", pull: draftRow(1, true, 150*time.Hour, "ep-review")},
		{name: "SkipsDocsEpsOnlyDiff", pull: draftRow(1, true, 150*time.Hour), files: []string{"docs/eps/gh-1.md"}, commits: []string{ts(-150 * time.Hour)}},
		{
			name: "WarnsMixedDocsEpsAndCode", pull: draftRow(1, true, 72*time.Hour),
			files: []string{"docs/eps/gh-1.md", "internal/app.go"}, commits: []string{ts(-72 * time.Hour)},
			wantWrite: []string{"POST repos/owner/repo/issues/1/comments"}, wantBody: warnMarker,
		},
		{
			name: "WarnsZeroFileDiff", pull: draftRow(1, true, 72*time.Hour),
			files: []string{}, commits: []string{ts(-72 * time.Hour)},
			wantWrite: []string{"POST repos/owner/repo/issues/1/comments"}, wantBody: warnMarker,
		},
		{
			name: "ResetsOnHumanComment", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra: map[string]ghRoute{"GET repos/owner/repo/issues/1/comments?per_page=100": {Body: mustJSON(t, []any{warningComment(ts(-47 * time.Hour)), humanComment("wip", ts(-2*time.Hour))})}},
		},
		{
			name: "ResetsOnReviewSubmittedAt", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra: map[string]ghRoute{"GET repos/owner/repo/pulls/1/reviews?per_page=100": {Body: mustJSON(t, []any{map[string]any{"submitted_at": ts(-12 * time.Hour)}})}},
		},
		{
			name: "ResetsOnInlineReviewComment", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra: map[string]ghRoute{"GET repos/owner/repo/pulls/1/comments?per_page=100": {Body: mustJSON(t, []any{map[string]any{"created_at": ts(-10 * time.Hour), "updated_at": ts(-10 * time.Hour)}})}},
		},
		{
			name: "ParsesTimezoneOffsetAndFractionalSeconds", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{"2026-12-25T05:00:00.123-05:00"}, // == 2026-12-25T10:00:00.123Z (48h ago)
		},
		{
			name: "RewarnsWhenNewCommitFollowsWarning", pull: draftRow(1, true, 180*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-100 * time.Hour)},
			extra:     map[string]ghRoute{"GET repos/owner/repo/issues/1/comments?per_page=100": {Body: mustJSON(t, []any{warningComment(ts(-120 * time.Hour))})}},
			wantWrite: []string{"POST repos/owner/repo/issues/1/comments"}, wantBody: warnMarker,
		},
		{
			name: "DoesNotRewarnBefore96h", pull: draftRow(1, true, 72*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-72 * time.Hour)},
			extra: map[string]ghRoute{"GET repos/owner/repo/issues/1/comments?per_page=100": {Body: mustJSON(t, []any{warningComment(ts(-24 * time.Hour))})}},
		},
		{
			name: "DoesNotCloseBefore24hGrace", pull: draftRow(1, true, 120*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-120 * time.Hour)},
			extra: map[string]ghRoute{"GET repos/owner/repo/issues/1/comments?per_page=100": {Body: mustJSON(t, []any{warningComment(ts(-23 * time.Hour))})}},
		},
		{
			name: "NeverClosesWithoutPriorWarning", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			wantWrite: []string{"POST repos/owner/repo/issues/1/comments"}, wantBody: warnMarker,
		},
		{
			name: "ClosesAt96hIgnoringFreshUpdatedAt", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra:     map[string]ghRoute{"GET repos/owner/repo/issues/1/comments?per_page=100": {Body: mustJSON(t, []any{warningComment(ts(-47 * time.Hour))})}},
			wantWrite: []string{"PATCH repos/owner/repo/pulls/1", "POST repos/owner/repo/issues/1/comments"}, wantBody: closeMarker,
		},
		{
			name: "DryRunDoesNotMutate", dryRun: "true", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra: map[string]ghRoute{"GET repos/owner/repo/issues/1/comments?per_page=100": {Body: mustJSON(t, []any{warningComment(ts(-47 * time.Hour))})}},
		},
		{
			name: "SkipsWarnWhenMarkedReady", pull: draftRow(1, true, 72*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-72 * time.Hour)},
			extra: map[string]ghRoute{"GET repos/owner/repo/pulls/1": {Body: `{"state":"open","draft":false}`}},
		},
		{
			name: "SkipsCloseWhenMarkedReady", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra: map[string]ghRoute{
				"GET repos/owner/repo/issues/1/comments?per_page=100": {Body: mustJSON(t, []any{warningComment(ts(-47 * time.Hour))})},
				"GET repos/owner/repo/pulls/1":                        {Body: `{"state":"open","draft":false}`},
			},
		},
		{
			name: "SkipsPatch404RaceWithStderr", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra: map[string]ghRoute{
				"GET repos/owner/repo/issues/1/comments?per_page=100": {Body: mustJSON(t, []any{warningComment(ts(-47 * time.Hour))})},
				"PATCH repos/owner/repo/pulls/1":                      {Stderr: "warning: notice", Status: 404, Body: `{}`, ExitCode: 1},
			},
			wantWrite: []string{"PATCH repos/owner/repo/pulls/1"},
		},
		{
			name: "FailsClosedOnPatch500", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra: map[string]ghRoute{
				"GET repos/owner/repo/issues/1/comments?per_page=100": {Body: mustJSON(t, []any{warningComment(ts(-47 * time.Hour))})},
				"PATCH repos/owner/repo/pulls/1":                      {Status: 500, Body: `{}`, ExitCode: 1},
			},
			wantErr: true, wantWrite: []string{"PATCH repos/owner/repo/pulls/1"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			routes := draftActivityRoutes(t, 1, tc.files, tc.commits, tc.extra)
			routes["GET repos/owner/repo/pulls?state=open&per_page=100"] = ghRoute{Body: mustJSON(t, []any{tc.pull})}
			dryRun := tc.dryRun
			if dryRun == "" {
				dryRun = "false"
			}
			gh := newFakeGH(t, routes)
			out, err := run(gh, dryRun)
			if tc.wantErr {
				require.Error(t, err, out)
			} else {
				require.NoError(t, err, out)
			}
			var got []string
			for _, c := range gh.writeCalls(t) {
				got = append(got, c.Method+" "+c.Endpoint)
			}
			assert.Equal(t, tc.wantWrite, got)
			if tc.wantBody != "" {
				calls := gh.writeCalls(t)
				assert.Contains(t, calls[len(calls)-1].Fields["body"], tc.wantBody)
			}
		})
	}

	t.Run("ContinuesOtherDraftsWhenPostCloseCommentFails", func(t *testing.T) {
		r1 := draftActivityRoutes(t, 1, []string{"app.go"}, []string{ts(-129 * time.Hour)}, map[string]ghRoute{
			"GET repos/owner/repo/issues/1/comments?per_page=100": {Body: mustJSON(t, []any{warningComment(ts(-47 * time.Hour))})},
			"POST repos/owner/repo/issues/1/comments":             {Status: 500, Body: `{}`, ExitCode: 1},
		})
		r2 := draftActivityRoutes(t, 2, []string{"app.go"}, []string{ts(-129 * time.Hour)}, map[string]ghRoute{
			"GET repos/owner/repo/issues/2/comments?per_page=100": {Body: mustJSON(t, []any{warningComment(ts(-47 * time.Hour))})},
		})
		maps.Copy(r1, r2)
		r1["GET repos/owner/repo/pulls?state=open&per_page=100"] = ghRoute{Body: mustJSON(t, []any{draftRow(1, true, 129*time.Hour), draftRow(2, true, 129*time.Hour)})}
		gh := newFakeGH(t, r1)
		out, err := run(gh, "false")
		require.Error(t, err)
		assert.Contains(t, out, "failed to post closure comment")

		var patched []string
		for _, c := range gh.writeCalls(t) {
			if c.Method == "PATCH" {
				patched = append(patched, c.Endpoint)
			}
		}
		assert.Equal(t, []string{"repos/owner/repo/pulls/1", "repos/owner/repo/pulls/2"}, patched)
	})
}
