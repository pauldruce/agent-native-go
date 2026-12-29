package housekeeping_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/housekeeping"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type apiCall struct {
	Method string
	Path   string
	Body   map[string]string
}

type apiResponse struct {
	status  int
	body    string
	headers map[string]string
}

func newFakeAPI(t *testing.T, routes map[string]apiResponse) (*housekeeping.Client, func() []apiCall) {
	t.Helper()
	var calls []apiCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&body) //nolint:errcheck // empty bodies are valid for GET
		}
		calls = append(calls, apiCall{Method: r.Method, Path: r.URL.RequestURI(), Body: body})

		key := r.Method + " " + r.URL.RequestURI()
		resp, ok := routes[key]
		if !ok {
			t.Errorf("unexpected API call: %s", key)
			http.Error(w, "unexpected call", http.StatusTeapot)
			return
		}
		for k, v := range resp.headers {
			w.Header().Set(k, v)
		}
		if resp.status == 0 {
			resp.status = http.StatusOK
		}
		w.WriteHeader(resp.status)
		_, _ = fmt.Fprint(w, resp.body)
	}))
	t.Cleanup(srv.Close)

	client := &housekeeping.Client{BaseURL: srv.URL, Repo: "owner/repo", Token: "tok", HTTP: srv.Client()}
	writeCalls := func() []apiCall {
		var out []apiCall
		for _, c := range calls {
			if c.Method != http.MethodGet {
				out = append(out, c)
			}
		}
		return out
	}
	return client, writeCalls
}

func jsonText(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

func openPR(number int, draft bool, ref, sha, repo string) map[string]any {
	var r any
	if repo != "" {
		r = map[string]any{"full_name": repo}
	}
	return map[string]any{"number": number, "draft": draft, "head": map[string]any{"ref": ref, "sha": sha, "repo": r}}
}

func TestUpdateOpenPRs(t *testing.T) {
	const listOpen = "GET /repos/owner/repo/pulls?state=open&base=main&per_page=100"

	t.Run("DryRunPreviewsWithoutMutating", func(t *testing.T) {
		client, writes := newFakeAPI(t, map[string]apiResponse{
			listOpen: {body: jsonText(t, []any{openPR(4, false, "feat/behind", "sha4", "owner/repo")})},
			"GET /repos/owner/repo/compare/main...sha4": {body: `{"behind_by":2}`},
		})
		var buf bytes.Buffer
		require.NoError(t, housekeeping.UpdateOpenPRs(t.Context(), client, housekeeping.UpdateOptions{BaseRef: "main", DryRun: true}, &buf))
		assert.Contains(t, buf.String(), "[DRY RUN]")
		assert.Empty(t, writes())
	})

	t.Run("SkipsUpToDateDraftForkAndDeletedFork", func(t *testing.T) {
		client, writes := newFakeAPI(t, map[string]apiResponse{
			listOpen: {body: jsonText(t, []any{
				openPR(1, false, "feat/current", "sha1", "owner/repo"),
				openPR(2, true, "feat/draft", "sha2", "owner/repo"),
				openPR(3, false, "feat/fork", "sha3", "forker/repo"),
				openPR(4, false, "feat/deleted", "sha4", ""),
			})},
			"GET /repos/owner/repo/compare/main...sha1": {body: `{"behind_by":0}`},
		})
		var buf bytes.Buffer
		require.NoError(t, housekeeping.UpdateOpenPRs(t.Context(), client, housekeeping.UpdateOptions{BaseRef: "main"}, &buf))
		assert.Empty(t, writes())
	})

	t.Run("UpdatesPaginatedPRsWithExpectedHeadSHA", func(t *testing.T) {
		client, writes := newFakeAPI(t, map[string]apiResponse{
			listOpen: {
				headers: map[string]string{"Link": `</repos/owner/repo/pulls?state=open&base=main&page=2>; rel="next"`},
				body:    jsonText(t, []any{openPR(10, false, "feat/p1", "sha10", "owner/repo")}),
			},
			"GET /repos/owner/repo/pulls?state=open&base=main&page=2": {body: jsonText(t, []any{openPR(11, false, "feat/p2", "sha11", "owner/repo")})},
			"GET /repos/owner/repo/compare/main...sha10":             {body: `{"behind_by":1}`},
			"GET /repos/owner/repo/compare/main...sha11":             {body: `{"behind_by":3}`},
			"PUT /repos/owner/repo/pulls/10/update-branch":           {status: http.StatusAccepted, body: `{}`},
			"PUT /repos/owner/repo/pulls/11/update-branch":           {status: http.StatusAccepted, body: `{}`},
		})
		var buf bytes.Buffer
		require.NoError(t, housekeeping.UpdateOpenPRs(t.Context(), client, housekeeping.UpdateOptions{BaseRef: "main"}, &buf))
		assert.Equal(t, []apiCall{
			{Method: http.MethodPut, Path: "/repos/owner/repo/pulls/10/update-branch", Body: map[string]string{"expected_head_sha": "sha10"}},
			{Method: http.MethodPut, Path: "/repos/owner/repo/pulls/11/update-branch", Body: map[string]string{"expected_head_sha": "sha11"}},
		}, writes())
	})

	t.Run("SkipsCompareErrorAndContinues", func(t *testing.T) {
		client, writes := newFakeAPI(t, map[string]apiResponse{
			listOpen: {body: jsonText(t, []any{
				openPR(1, false, "feat/err", "sha1", "owner/repo"),
				openPR(2, false, "feat/ok", "sha2", "owner/repo"),
			})},
			"GET /repos/owner/repo/compare/main...sha1":   {status: http.StatusNotFound, body: `{}`},
			"GET /repos/owner/repo/compare/main...sha2":   {body: `{"behind_by":1}`},
			"PUT /repos/owner/repo/pulls/2/update-branch": {status: http.StatusAccepted, body: `{}`},
		})
		var buf bytes.Buffer
		require.NoError(t, housekeeping.UpdateOpenPRs(t.Context(), client, housekeeping.UpdateOptions{BaseRef: "main"}, &buf))
		require.Len(t, writes(), 1)
		assert.Equal(t, "/repos/owner/repo/pulls/2/update-branch", writes()[0].Path)
	})

	t.Run("Skips422Conflict", func(t *testing.T) {
		client, _ := newFakeAPI(t, map[string]apiResponse{
			listOpen:                                      {body: jsonText(t, []any{openPR(5, false, "fix/conflict", "sha5", "owner/repo")})},
			"GET /repos/owner/repo/compare/main...sha5":   {body: `{"behind_by":1}`},
			"PUT /repos/owner/repo/pulls/5/update-branch": {status: http.StatusUnprocessableEntity, body: `{}`},
		})
		var buf bytes.Buffer
		require.NoError(t, housekeeping.UpdateOpenPRs(t.Context(), client, housekeeping.UpdateOptions{BaseRef: "main"}, &buf))
		assert.Contains(t, buf.String(), "HTTP 422")
	})

	for _, status := range []int{http.StatusForbidden, http.StatusInternalServerError} {
		t.Run(fmt.Sprintf("FailsClosedOnHTTP%d", status), func(t *testing.T) {
			client, _ := newFakeAPI(t, map[string]apiResponse{
				listOpen:                                      {body: jsonText(t, []any{openPR(6, false, "fix/err", "sha6", "owner/repo")})},
				"GET /repos/owner/repo/compare/main...sha6":   {body: `{"behind_by":2}`},
				"PUT /repos/owner/repo/pulls/6/update-branch": {status: status, body: `{}`},
			})
			var buf bytes.Buffer
			err := housekeeping.UpdateOpenPRs(t.Context(), client, housekeeping.UpdateOptions{BaseRef: "main"}, &buf)
			require.Error(t, err)
			assert.Contains(t, err.Error(), fmt.Sprintf("HTTP %d", status))
		})
	}
}

func TestCleanupStaleDrafts(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	ts := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }

	warnMsg := func(at string) map[string]any {
		return map[string]any{"body": housekeeping.WarnMarker + "\nWarning", "created_at": at, "updated_at": at}
	}
	draftRow := func(number int, draft bool, age time.Duration, labels ...string) map[string]any {
		lbls := make([]map[string]string, 0, len(labels))
		for _, l := range labels {
			lbls = append(lbls, map[string]string{"name": l})
		}
		return map[string]any{"number": number, "draft": draft, "created_at": ts(-age), "labels": lbls}
	}
	baseDraft := func(number int, files, commits []string) map[string]apiResponse {
		f := make([]map[string]string, 0, len(files))
		for _, name := range files {
			f = append(f, map[string]string{"filename": name})
		}
		c := make([]map[string]any, 0, len(commits))
		for _, d := range commits {
			c = append(c, map[string]any{"commit": map[string]any{"author": map[string]string{"date": d}, "committer": map[string]string{"date": d}}})
		}
		p := fmt.Sprintf("/repos/owner/repo/pulls/%d", number)
		ic := fmt.Sprintf("/repos/owner/repo/issues/%d/comments", number)
		return map[string]apiResponse{
			"GET " + p + "/files?per_page=100":    {body: jsonText(t, f)},
			"GET " + p + "/commits?per_page=100":  {body: jsonText(t, c)},
			"GET " + ic + "?per_page=100":         {body: `[]`},
			"GET " + p + "/reviews?per_page=100":  {body: `[]`},
			"GET " + p + "/comments?per_page=100": {body: `[]`},
			"GET " + p:                            {body: `{"state":"open","draft":true}`},
			"PATCH " + p:                          {status: http.StatusOK, body: `{"state":"closed"}`},
			"POST " + ic:                          {status: http.StatusCreated, body: `{"id":1}`},
		}
	}

	cases := []struct {
		name      string
		dryRun    bool
		pull      map[string]any
		files     []string
		commits   []string
		extra     map[string]apiResponse
		wantErr   bool
		wantWrite []string
		wantBody  string
	}{
		{name: "SkipsNonDraft", pull: draftRow(1, false, 200*time.Hour)},
		{name: "SkipsKeepOpenLabel", pull: draftRow(1, true, 150*time.Hour, "keep-open")},
		{name: "SkipsEPReviewLabel", pull: draftRow(1, true, 150*time.Hour, "ep-review")},
		{name: "SkipsDocsEpsOnly", pull: draftRow(1, true, 150*time.Hour), files: []string{"docs/eps/gh-1.md"}, commits: []string{ts(-150 * time.Hour)}},
		{
			name: "WarnsMixedDocsEpsAndCode", pull: draftRow(1, true, 72*time.Hour),
			files: []string{"docs/eps/gh-1.md", "internal/app.go"}, commits: []string{ts(-72 * time.Hour)},
			wantWrite: []string{"POST /repos/owner/repo/issues/1/comments"}, wantBody: housekeeping.WarnMarker,
		},
		{
			name: "WarnsZeroFileDiff", pull: draftRow(1, true, 72*time.Hour), commits: []string{ts(-72 * time.Hour)},
			wantWrite: []string{"POST /repos/owner/repo/issues/1/comments"}, wantBody: housekeeping.WarnMarker,
		},
		{
			name: "ResetsOnHumanComment", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra: map[string]apiResponse{"GET /repos/owner/repo/issues/1/comments?per_page=100": {body: jsonText(t, []any{warnMsg(ts(-47 * time.Hour)), map[string]any{"body": "wip", "created_at": ts(-2 * time.Hour), "updated_at": ts(-2 * time.Hour)}})}},
		},
		{
			name: "ResetsOnReviewSubmittedAt", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra: map[string]apiResponse{"GET /repos/owner/repo/pulls/1/reviews?per_page=100": {body: jsonText(t, []any{map[string]any{"submitted_at": ts(-12 * time.Hour)}})}},
		},
		{
			name: "ResetsOnInlineReviewComment", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra: map[string]apiResponse{"GET /repos/owner/repo/pulls/1/comments?per_page=100": {body: jsonText(t, []any{map[string]any{"created_at": ts(-10 * time.Hour), "updated_at": ts(-10 * time.Hour)}})}},
		},
		{
			name: "ParsesTimezoneOffsetAndFractionalSeconds", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{"2026-12-25T05:00:00.123-05:00"},
		},
		{
			name: "RewarnsWhenCommitFollowsWarning", pull: draftRow(1, true, 180*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-100 * time.Hour)},
			extra:     map[string]apiResponse{"GET /repos/owner/repo/issues/1/comments?per_page=100": {body: jsonText(t, []any{warnMsg(ts(-120 * time.Hour))})}},
			wantWrite: []string{"POST /repos/owner/repo/issues/1/comments"}, wantBody: housekeeping.WarnMarker,
		},
		{
			name: "DoesNotRewarnBeforeCloseThreshold", pull: draftRow(1, true, 72*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-72 * time.Hour)},
			extra: map[string]apiResponse{"GET /repos/owner/repo/issues/1/comments?per_page=100": {body: jsonText(t, []any{warnMsg(ts(-24 * time.Hour))})}},
		},
		{
			name: "DoesNotCloseBeforeGracePeriod", pull: draftRow(1, true, 120*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-120 * time.Hour)},
			extra: map[string]apiResponse{"GET /repos/owner/repo/issues/1/comments?per_page=100": {body: jsonText(t, []any{warnMsg(ts(-23 * time.Hour))})}},
		},
		{
			name: "NeverClosesWithoutPriorWarning", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			wantWrite: []string{"POST /repos/owner/repo/issues/1/comments"}, wantBody: housekeeping.WarnMarker,
		},
		{
			name: "ClosesAt96hWithCloseMarker", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra:     map[string]apiResponse{"GET /repos/owner/repo/issues/1/comments?per_page=100": {body: jsonText(t, []any{warnMsg(ts(-47 * time.Hour))})}},
			wantWrite: []string{"PATCH /repos/owner/repo/pulls/1", "POST /repos/owner/repo/issues/1/comments"}, wantBody: housekeeping.CloseMarker,
		},
		{
			name: "DryRunDoesNotMutate", dryRun: true, pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra: map[string]apiResponse{"GET /repos/owner/repo/issues/1/comments?per_page=100": {body: jsonText(t, []any{warnMsg(ts(-47 * time.Hour))})}},
		},
		{
			name: "SkipsWarnWhenMarkedReady", pull: draftRow(1, true, 72*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-72 * time.Hour)},
			extra: map[string]apiResponse{"GET /repos/owner/repo/pulls/1": {body: `{"state":"open","draft":false}`}},
		},
		{
			name: "SkipsCloseWhenMarkedReady", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra: map[string]apiResponse{
				"GET /repos/owner/repo/issues/1/comments?per_page=100": {body: jsonText(t, []any{warnMsg(ts(-47 * time.Hour))})},
				"GET /repos/owner/repo/pulls/1":                        {body: `{"state":"open","draft":false}`},
			},
		},
		{
			name: "SkipsPatch404Race", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra: map[string]apiResponse{
				"GET /repos/owner/repo/issues/1/comments?per_page=100": {body: jsonText(t, []any{warnMsg(ts(-47 * time.Hour))})},
				"PATCH /repos/owner/repo/pulls/1":                      {status: http.StatusNotFound, body: `{}`},
			},
			wantWrite: []string{"PATCH /repos/owner/repo/pulls/1"},
		},
		{
			name: "FailsClosedOnPatch500", pull: draftRow(1, true, 129*time.Hour),
			files: []string{"app.go"}, commits: []string{ts(-129 * time.Hour)},
			extra: map[string]apiResponse{
				"GET /repos/owner/repo/issues/1/comments?per_page=100": {body: jsonText(t, []any{warnMsg(ts(-47 * time.Hour))})},
				"PATCH /repos/owner/repo/pulls/1":                      {status: http.StatusInternalServerError, body: `{}`},
			},
			wantErr: true, wantWrite: []string{"PATCH /repos/owner/repo/pulls/1"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			routes := baseDraft(1, tc.files, tc.commits)
			maps.Copy(routes, tc.extra)
			routes["GET /repos/owner/repo/pulls?state=open&per_page=100"] = apiResponse{body: jsonText(t, []any{tc.pull})}

			client, writes := newFakeAPI(t, routes)
			var buf bytes.Buffer
			err := housekeeping.CleanupStaleDrafts(t.Context(), client, housekeeping.CleanupOptions{DryRun: tc.dryRun, Now: now}, &buf)
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			var got []string
			for _, c := range writes() {
				got = append(got, c.Method+" "+c.Path)
			}
			assert.Equal(t, tc.wantWrite, got)
			if tc.wantBody != "" {
				w := writes()
				assert.Contains(t, w[len(w)-1].Body["body"], tc.wantBody)
			}
		})
	}

	t.Run("ContinuesOtherDraftsWhenPostCloseCommentFails", func(t *testing.T) {
		r := baseDraft(1, []string{"app.go"}, []string{ts(-129 * time.Hour)})
		r["GET /repos/owner/repo/issues/1/comments?per_page=100"] = apiResponse{body: jsonText(t, []any{warnMsg(ts(-47 * time.Hour))})}
		r["POST /repos/owner/repo/issues/1/comments"] = apiResponse{status: http.StatusInternalServerError, body: `{}`}
		maps.Copy(r, baseDraft(2, []string{"app.go"}, []string{ts(-129 * time.Hour)}))
		r["GET /repos/owner/repo/issues/2/comments?per_page=100"] = apiResponse{body: jsonText(t, []any{warnMsg(ts(-47 * time.Hour))})}
		r["GET /repos/owner/repo/pulls?state=open&per_page=100"] = apiResponse{body: jsonText(t, []any{draftRow(1, true, 129*time.Hour), draftRow(2, true, 129*time.Hour)})}

		client, writes := newFakeAPI(t, r)
		var buf bytes.Buffer
		err := housekeeping.CleanupStaleDrafts(t.Context(), client, housekeeping.CleanupOptions{Now: now}, &buf)
		require.Error(t, err)

		var patched []string
		for _, c := range writes() {
			if c.Method == http.MethodPatch {
				patched = append(patched, c.Path)
			}
		}
		assert.Equal(t, []string{"/repos/owner/repo/pulls/1", "/repos/owner/repo/pulls/2"}, patched)
	})
}
