package main_test

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	warnMarker  = "<!-- pr-housekeeping:stale-draft-warning -->"
	closeMarker = "<!-- pr-housekeeping:stale-draft-closed -->"
)

type draftPRSpec struct {
	number         int
	draft          bool
	createdAt      string
	updatedAt      string
	labels         []string
	files          []string
	commitDates    []string
	issueComments  []map[string]any
	reviews        []map[string]any
	reviewComments []map[string]any
	livePR         map[string]any
	patchRoute     *ghRoute
	commentRoute   *ghRoute
}

func draftPRRoutes(t *testing.T, specs ...draftPRSpec) map[string]ghRoute {
	t.Helper()
	pulls := make([]map[string]any, 0, len(specs))
	routes := map[string]ghRoute{}

	for _, s := range specs {
		labels := make([]map[string]string, 0, len(s.labels))
		for _, name := range s.labels {
			labels = append(labels, map[string]string{"name": name})
		}
		updatedAt := s.updatedAt
		if updatedAt == "" {
			updatedAt = s.createdAt
		}
		pulls = append(pulls, map[string]any{
			"number":     s.number,
			"draft":      s.draft,
			"created_at": s.createdAt,
			"updated_at": updatedAt,
			"labels":     labels,
		})

		files := make([]map[string]string, 0, len(s.files))
		for _, f := range s.files {
			files = append(files, map[string]string{"filename": f})
		}
		routes[fmt.Sprintf("GET repos/owner/repo/pulls/%d/files?per_page=100", s.number)] = ghRoute{
			Body: mustJSON(t, files),
		}

		commits := make([]map[string]any, 0, len(s.commitDates))
		for _, d := range s.commitDates {
			commits = append(commits, map[string]any{
				"commit": map[string]any{
					"author":    map[string]string{"date": d},
					"committer": map[string]string{"date": d},
				},
			})
		}
		routes[fmt.Sprintf("GET repos/owner/repo/pulls/%d/commits?per_page=100", s.number)] = ghRoute{
			Body: mustJSON(t, commits),
		}

		issueComments := s.issueComments
		if issueComments == nil {
			issueComments = []map[string]any{}
		}
		routes[fmt.Sprintf("GET repos/owner/repo/issues/%d/comments?per_page=100", s.number)] = ghRoute{
			Body: mustJSON(t, issueComments),
		}

		reviews := s.reviews
		if reviews == nil {
			reviews = []map[string]any{}
		}
		routes[fmt.Sprintf("GET repos/owner/repo/pulls/%d/reviews?per_page=100", s.number)] = ghRoute{
			Body: mustJSON(t, reviews),
		}

		reviewComments := s.reviewComments
		if reviewComments == nil {
			reviewComments = []map[string]any{}
		}
		routes[fmt.Sprintf("GET repos/owner/repo/pulls/%d/comments?per_page=100", s.number)] = ghRoute{
			Body: mustJSON(t, reviewComments),
		}

		live := s.livePR
		if live == nil {
			live = map[string]any{"state": "open", "draft": s.draft}
		}
		routes[fmt.Sprintf("GET repos/owner/repo/pulls/%d", s.number)] = ghRoute{
			Body: mustJSON(t, live),
		}

		if s.patchRoute != nil {
			routes[fmt.Sprintf("PATCH repos/owner/repo/pulls/%d", s.number)] = *s.patchRoute
		} else {
			routes[fmt.Sprintf("PATCH repos/owner/repo/pulls/%d", s.number)] = ghRoute{
				Status: 200,
				Body:   `{"state":"closed"}`,
			}
		}

		if s.commentRoute != nil {
			routes[fmt.Sprintf("POST repos/owner/repo/issues/%d/comments", s.number)] = *s.commentRoute
		} else {
			routes[fmt.Sprintf("POST repos/owner/repo/issues/%d/comments", s.number)] = ghRoute{
				Status: 201,
				Body:   `{"id":1}`,
			}
		}
	}

	routes["GET repos/owner/repo/pulls?state=open&per_page=100"] = ghRoute{
		Body: mustJSON(t, pulls),
	}
	return routes
}

func warningComment(createdAt string) map[string]any {
	return map[string]any{
		"body":       warnMarker + "\nWarning",
		"created_at": createdAt,
		"updated_at": createdAt,
	}
}

func humanComment(body, createdAt string) map[string]any {
	return map[string]any{
		"body":       body,
		"created_at": createdAt,
		"updated_at": createdAt,
	}
}

func TestPRHousekeeping_CleanupStaleDraftsScript(t *testing.T) {
	requireHousekeepingTools(t)

	_, doc := readWorkflowFile(t)
	script := extractMarkedScript(t, doc, "# BEGIN_CLEANUP_STALE_DRAFTS_SCRIPT", "# END_CLEANUP_STALE_DRAFTS_SCRIPT")

	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	ts := func(d time.Duration) string {
		return now.Add(d).Format(time.RFC3339)
	}
	runCleanup := func(gh *fakeGH, dryRun string) (string, error) {
		return gh.run(
			script,
			"DRY_RUN="+dryRun,
			"WARN_HOURS=48",
			"CLOSE_HOURS=96",
			"MIN_WARN_GRACE_HOURS=24",
			"NOW_EPOCH="+strconv.FormatInt(now.Unix(), 10),
		)
	}

	t.Run("EmptyDraftListExitsCleanly", func(t *testing.T) {
		gh := newFakeGH(t, map[string]ghRoute{
			"GET repos/owner/repo/pulls?state=open&per_page=100": {Body: `[]`},
		})
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Empty(t, gh.mutatingCalls(t))
	})

	t.Run("SkipsNonDraftPRs", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
			number:    18,
			draft:     false,
			createdAt: ts(-200 * time.Hour),
		}))
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Empty(t, gh.mutatingCalls(t))
	})

	for _, label := range []string{"keep-open", "ep-review"} {
		t.Run("SkipsExemptLabel_"+label, func(t *testing.T) {
			gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
				number:      10,
				draft:       true,
				createdAt:   ts(-150 * time.Hour),
				labels:      []string{label},
				files:       []string{"internal/app.go"},
				commitDates: []string{ts(-150 * time.Hour)},
			}))
			out, err := runCleanup(gh, "false")
			require.NoError(t, err, "output:\n%s", out)
			assert.Empty(t, gh.mutatingCalls(t))
		})
	}

	t.Run("SkipsDocsEpsOnlyDiff", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
			number:      11,
			draft:       true,
			createdAt:   ts(-150 * time.Hour),
			files:       []string{"docs/eps/gh-11-example.md"},
			commitDates: []string{ts(-150 * time.Hour)},
		}))
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Empty(t, gh.mutatingCalls(t))
	})

	t.Run("DoesNotExemptMixedDocsEpsAndCodeDiff", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
			number:      11,
			draft:       true,
			createdAt:   ts(-72 * time.Hour),
			files:       []string{"docs/eps/gh-11-example.md", "internal/app.go"},
			commitDates: []string{ts(-72 * time.Hour)},
		}))
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)

		muts := gh.mutatingCalls(t)
		require.Len(t, muts, 1)
		assert.Equal(t, "POST", muts[0].Method)
		assert.Equal(t, "repos/owner/repo/issues/11/comments", muts[0].Endpoint)
		assert.Contains(t, muts[0].Fields["body"], warnMarker)
	})

	t.Run("DoesNotExemptZeroFileDiff", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
			number:      12,
			draft:       true,
			createdAt:   ts(-72 * time.Hour),
			files:       []string{},
			commitDates: []string{ts(-72 * time.Hour)},
		}))
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)

		muts := gh.mutatingCalls(t)
		require.Len(t, muts, 1)
		assert.Equal(t, "POST", muts[0].Method)
		assert.Equal(t, "repos/owner/repo/issues/12/comments", muts[0].Endpoint)
		assert.Contains(t, muts[0].Fields["body"], warnMarker)
	})

	t.Run("ResetsActivityFromHumanComment", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
			number:      15,
			draft:       true,
			createdAt:   ts(-129 * time.Hour),
			files:       []string{"internal/app.go"},
			commitDates: []string{ts(-129 * time.Hour)},
			issueComments: []map[string]any{
				warningComment(ts(-47 * time.Hour)),
				humanComment("Still working on this", ts(-2*time.Hour)),
			},
		}))
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Empty(t, gh.mutatingCalls(t))
	})

	t.Run("ResetsActivityFromPRReviewSubmittedAt", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
			number:      20,
			draft:       true,
			createdAt:   ts(-129 * time.Hour),
			files:       []string{"internal/app.go"},
			commitDates: []string{ts(-129 * time.Hour)},
			reviews: []map[string]any{
				{"submitted_at": ts(-12 * time.Hour)},
			},
		}))
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Empty(t, gh.mutatingCalls(t))
	})

	t.Run("ResetsActivityFromInlineReviewComment", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
			number:      21,
			draft:       true,
			createdAt:   ts(-129 * time.Hour),
			files:       []string{"internal/app.go"},
			commitDates: []string{ts(-129 * time.Hour)},
			reviewComments: []map[string]any{
				{"created_at": ts(-10 * time.Hour), "updated_at": ts(-10 * time.Hour)},
			},
		}))
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Empty(t, gh.mutatingCalls(t))
	})

	t.Run("ResetsWarnCycleAfterNewCommitFollowingWarning", func(t *testing.T) {
		// Warned 120h ago, then new commit pushed 100h ago, now idle 100h (>96h):
		// warning predates the latest commit, so it must RE-WARN rather than close.
		gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
			number:        22,
			draft:         true,
			createdAt:     ts(-180 * time.Hour),
			files:         []string{"internal/app.go"},
			commitDates:   []string{ts(-100 * time.Hour)},
			issueComments: []map[string]any{warningComment(ts(-120 * time.Hour))},
		}))
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)

		muts := gh.mutatingCalls(t)
		require.Len(t, muts, 1)
		assert.Equal(t, "POST", muts[0].Method)
		assert.Contains(t, muts[0].Fields["body"], warnMarker)
	})

	t.Run("ParsesTimezoneOffsetsAndFractionalSecondsInActivityDates", func(t *testing.T) {
		// 2026-12-27T10:00:00+02:00 == 2026-12-27T08:00:00Z (2h before now -> active)
		// 2026-12-25T05:00:00.123-05:00 == 2026-12-25T10:00:00.123Z (48h before now -> active)
		gh := newFakeGH(t, draftPRRoutes(t,
			draftPRSpec{
				number:      23,
				draft:       true,
				createdAt:   ts(-129 * time.Hour),
				files:       []string{"internal/app.go"},
				commitDates: []string{"2026-12-27T10:00:00+02:00"},
			},
			draftPRSpec{
				number:      24,
				draft:       true,
				createdAt:   ts(-129 * time.Hour),
				files:       []string{"internal/app.go"},
				commitDates: []string{"2026-12-25T05:00:00.123-05:00"},
			},
		))
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Empty(t, gh.mutatingCalls(t))
	})

	t.Run("DoesNotRewarnBeforeCloseThreshold", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
			number:        13,
			draft:         true,
			createdAt:     ts(-72 * time.Hour),
			updatedAt:     ts(-24 * time.Hour),
			files:         []string{"internal/app.go"},
			commitDates:   []string{ts(-72 * time.Hour)},
			issueComments: []map[string]any{warningComment(ts(-24 * time.Hour))},
		}))
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Empty(t, gh.mutatingCalls(t))
	})

	t.Run("DoesNotCloseBeforeMinWarnGraceHours", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
			number:        25,
			draft:         true,
			createdAt:     ts(-120 * time.Hour),
			files:         []string{"internal/app.go"},
			commitDates:   []string{ts(-120 * time.Hour)},
			issueComments: []map[string]any{warningComment(ts(-23 * time.Hour))},
		}))
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Empty(t, gh.mutatingCalls(t))
	})

	t.Run("NeverClosesWithoutPriorWarning", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
			number:      16,
			draft:       true,
			createdAt:   ts(-129 * time.Hour),
			files:       []string{"internal/app.go"},
			commitDates: []string{ts(-129 * time.Hour)},
		}))
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)

		muts := gh.mutatingCalls(t)
		require.Len(t, muts, 1)
		assert.Equal(t, "POST", muts[0].Method)
		assert.Equal(t, "repos/owner/repo/issues/16/comments", muts[0].Endpoint)
		assert.Contains(t, muts[0].Fields["body"], warnMarker)
	})

	t.Run("ClosesAt96hAfterWarningIgnoringFreshUpdatedAtAndPostsClosedMarker", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
			number:        14,
			draft:         true,
			createdAt:     ts(-129 * time.Hour),
			updatedAt:     ts(-1 * time.Minute),
			files:         []string{"internal/app.go"},
			commitDates:   []string{ts(-129 * time.Hour)},
			issueComments: []map[string]any{warningComment(ts(-47 * time.Hour))},
		}))
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)

		muts := gh.mutatingCalls(t)
		require.Len(t, muts, 2)
		assert.Equal(t, "PATCH", muts[0].Method)
		assert.Equal(t, "repos/owner/repo/pulls/14", muts[0].Endpoint)
		assert.Equal(t, "closed", muts[0].Fields["state"])
		assert.Equal(t, "POST", muts[1].Method)
		assert.Equal(t, "repos/owner/repo/issues/14/comments", muts[1].Endpoint)
		assert.Contains(t, muts[1].Fields["body"], closeMarker)
	})

	t.Run("DryRunPreviewsWarningsAndClosuresWithoutMutating", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t,
			draftPRSpec{
				number:      12,
				draft:       true,
				createdAt:   ts(-72 * time.Hour),
				files:       []string{"internal/app.go"},
				commitDates: []string{ts(-72 * time.Hour)},
			},
			draftPRSpec{
				number:        14,
				draft:         true,
				createdAt:     ts(-129 * time.Hour),
				files:         []string{"internal/app.go"},
				commitDates:   []string{ts(-129 * time.Hour)},
				issueComments: []map[string]any{warningComment(ts(-47 * time.Hour))},
			},
		))
		out, err := runCleanup(gh, "true")
		require.NoError(t, err, "output:\n%s", out)
		assert.Contains(t, out, "[DRY RUN] Would warn stale Draft PR #12")
		assert.Contains(t, out, "[DRY RUN] Would close stale Draft PR #14")
		assert.Empty(t, gh.mutatingCalls(t))
	})

	t.Run("SkipsCloseWhenPRMarkedReadyDuringRace", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
			number:        17,
			draft:         true,
			createdAt:     ts(-129 * time.Hour),
			files:         []string{"internal/app.go"},
			commitDates:   []string{ts(-129 * time.Hour)},
			issueComments: []map[string]any{warningComment(ts(-47 * time.Hour))},
			livePR:        map[string]any{"state": "open", "draft": false},
		}))
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Empty(t, gh.mutatingCalls(t))
	})

	t.Run("SkipsWarnWhenPRMarkedReadyDuringRace", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
			number:      26,
			draft:       true,
			createdAt:   ts(-72 * time.Hour),
			files:       []string{"internal/app.go"},
			commitDates: []string{ts(-72 * time.Hour)},
			livePR:      map[string]any{"state": "open", "draft": false},
		}))
		out, err := runCleanup(gh, "false")
		require.NoError(t, err, "output:\n%s", out)
		assert.Empty(t, gh.mutatingCalls(t))
	})

	for _, status := range []int{404, 422} {
		t.Run("SkipsCloseOnPatchRace_"+strconv.Itoa(status), func(t *testing.T) {
			gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
				number:        27,
				draft:         true,
				createdAt:     ts(-129 * time.Hour),
				files:         []string{"internal/app.go"},
				commitDates:   []string{ts(-129 * time.Hour)},
				issueComments: []map[string]any{warningComment(ts(-47 * time.Hour))},
				patchRoute: &ghRoute{
					Stderr:   "warning: gh cli notice before response headers",
					Status:   status,
					Body:     `{"message":"race"}`,
					ExitCode: 1,
				},
			}))
			out, err := runCleanup(gh, "false")
			require.NoError(t, err, "output:\n%s", out)
			assert.Contains(t, out, fmt.Sprintf("HTTP %d", status))

			muts := gh.mutatingCalls(t)
			require.Len(t, muts, 1)
			assert.Equal(t, "PATCH", muts[0].Method)
		})
	}

	t.Run("FailsClosedOnPatch500", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t, draftPRSpec{
			number:        28,
			draft:         true,
			createdAt:     ts(-129 * time.Hour),
			files:         []string{"internal/app.go"},
			commitDates:   []string{ts(-129 * time.Hour)},
			issueComments: []map[string]any{warningComment(ts(-47 * time.Hour))},
			patchRoute: &ghRoute{
				Status:   500,
				Body:     `{"message":"internal error"}`,
				ExitCode: 1,
			},
		}))
		out, err := runCleanup(gh, "false")
		require.Error(t, err)
		assert.Contains(t, out, "HTTP 500")
	})

	t.Run("ContinuesOtherDraftsWhenPostCloseCommentFails", func(t *testing.T) {
		gh := newFakeGH(t, draftPRRoutes(t,
			draftPRSpec{
				number:        29,
				draft:         true,
				createdAt:     ts(-129 * time.Hour),
				files:         []string{"internal/app.go"},
				commitDates:   []string{ts(-129 * time.Hour)},
				issueComments: []map[string]any{warningComment(ts(-47 * time.Hour))},
				commentRoute: &ghRoute{
					Status:   500,
					Body:     `{"message":"comment failed"}`,
					ExitCode: 1,
				},
			},
			draftPRSpec{
				number:        30,
				draft:         true,
				createdAt:     ts(-129 * time.Hour),
				files:         []string{"internal/app.go"},
				commitDates:   []string{ts(-129 * time.Hour)},
				issueComments: []map[string]any{warningComment(ts(-47 * time.Hour))},
			},
		))
		out, err := runCleanup(gh, "false")
		require.Error(t, err, "must still exit non-zero when post-close comment fails")
		assert.Contains(t, out, "failed to post closure comment")

		var patched []string
		for _, c := range gh.mutatingCalls(t) {
			if c.Method == "PATCH" {
				patched = append(patched, c.Endpoint)
			}
		}
		assert.Equal(t, []string{
			"repos/owner/repo/pulls/29",
			"repos/owner/repo/pulls/30",
		}, patched)
	})
}
