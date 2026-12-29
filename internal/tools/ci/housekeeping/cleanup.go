package housekeeping

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

const (
	// WarnMarker identifies automated inactivity warning comments so they do not reset activity clocks.
	WarnMarker = "<!-- pr-housekeeping:stale-draft-warning -->"
	// CloseMarker identifies automated stale-draft closure comments so they do not reset activity clocks.
	CloseMarker = "<!-- pr-housekeeping:stale-draft-closed -->"
)

// CleanupOptions configures stale Draft PR warning and closure thresholds.
type CleanupOptions struct {
	DryRun             bool
	Now                time.Time
	WarnAfter          time.Duration
	CloseAfter         time.Duration
	MinWarnGrace       time.Duration
	ExemptLabels       []string
	ExemptPathPrefixes []string
}

type prFile struct {
	Filename string `json:"filename"`
}

type prCommit struct {
	Commit struct {
		Author    struct{ Date string } `json:"author"`
		Committer struct{ Date string } `json:"committer"`
	} `json:"commit"`
}

type prComment struct {
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type prReview struct {
	SubmittedAt string `json:"submitted_at"`
}

// CleanupStaleDrafts warns idle Draft PRs after WarnAfter and closes them after CloseAfter
// (requiring at least MinWarnGrace after a warning posted since the last real activity).
func CleanupStaleDrafts(ctx context.Context, client *Client, opts CleanupOptions, out io.Writer) error {
	opts = applyCleanupDefaults(opts)
	pulls, err := getPaginated[pullRequestSummary](ctx, client, fmt.Sprintf("/repos/%s/pulls?state=open&per_page=100", client.Repo))
	if err != nil {
		return fmt.Errorf("list open pull requests: %w", err)
	}

	var drafts []pullRequestSummary
	for _, pr := range pulls {
		if pr.Draft {
			drafts = append(drafts, pr)
		}
	}
	if len(drafts) == 0 {
		_, _ = fmt.Fprintln(out, "No open Draft PRs found.")
		return nil
	}

	var postCloseErrs []error
	for _, pr := range drafts {
		if err := processDraftPR(ctx, client, pr, opts, out); err != nil {
			var postClose *postCloseCommentError
			if errors.As(err, &postClose) {
				postCloseErrs = append(postCloseErrs, err)
				_, _ = fmt.Fprintf(out, "Error: %v\n", err)
				continue
			}
			return err
		}
	}
	return errors.Join(postCloseErrs...)
}

type postCloseCommentError struct {
	number int
	err    error
}

func (e *postCloseCommentError) Error() string {
	return fmt.Sprintf("closed stale Draft PR #%d, but failed to post closure comment: %v", e.number, e.err)
}

func (e *postCloseCommentError) Unwrap() error { return e.err }

func applyCleanupDefaults(opts CleanupOptions) CleanupOptions {
	if opts.Now.IsZero() {
		opts.Now = time.Now().UTC()
	}
	if opts.WarnAfter == 0 {
		opts.WarnAfter = 48 * time.Hour
	}
	if opts.CloseAfter == 0 {
		opts.CloseAfter = 96 * time.Hour
	}
	if opts.MinWarnGrace == 0 {
		opts.MinWarnGrace = 24 * time.Hour
	}
	if len(opts.ExemptLabels) == 0 {
		opts.ExemptLabels = []string{"keep-open", "ep-review"}
	}
	if len(opts.ExemptPathPrefixes) == 0 {
		opts.ExemptPathPrefixes = []string{"docs/eps/"}
	}
	return opts
}

func processDraftPR(ctx context.Context, client *Client, pr pullRequestSummary, opts CleanupOptions, out io.Writer) error {
	if lbl := findExemptLabel(pr.Labels, opts.ExemptLabels); lbl != "" {
		_, _ = fmt.Fprintf(out, "Skipping Draft PR #%d: exempt via label '%s'.\n", pr.Number, lbl)
		return nil
	}

	files, err := getPaginated[prFile](ctx, client, fmt.Sprintf("/repos/%s/pulls/%d/files?per_page=100", client.Repo, pr.Number))
	if err != nil {
		return fmt.Errorf("list files for PR #%d: %w", pr.Number, err)
	}
	if isExemptPathOnly(files, opts.ExemptPathPrefixes) {
		_, _ = fmt.Fprintf(out, "Skipping Draft PR #%d: touches only exempt path prefix.\n", pr.Number)
		return nil
	}

	lastActivity, lastWarn, err := fetchDraftActivity(ctx, client, pr)
	if err != nil {
		return err
	}
	idle := opts.Now.Sub(lastActivity)
	idleHours := int(idle.Hours())
	lastTS := lastActivity.UTC().Format(time.RFC3339)

	if idle <= opts.WarnAfter {
		_, _ = fmt.Fprintf(out, "Draft PR #%d is active (last activity %s, idle %dh); skipping.\n", pr.Number, lastTS, idleHours)
		return nil
	}

	warnedSinceActivity := !lastWarn.IsZero() && lastWarn.After(lastActivity)
	warnAge := opts.Now.Sub(lastWarn)

	if warnedSinceActivity && idle > opts.CloseAfter && warnAge >= opts.MinWarnGrace {
		return closeStaleDraft(ctx, client, pr.Number, lastTS, idleHours, opts, out)
	}
	if warnedSinceActivity {
		_, _ = fmt.Fprintf(out, "Draft PR #%d was already warned %dh ago (idle %dh); awaiting activity or close threshold.\n", pr.Number, int(warnAge.Hours()), idleHours)
		return nil
	}
	return warnStaleDraft(ctx, client, pr.Number, lastTS, idleHours, opts, out)
}

func findExemptLabel(labels []prLabel, exempt []string) string {
	for _, l := range labels {
		if slices.Contains(exempt, l.Name) {
			return l.Name
		}
	}
	return ""
}

func isExemptPathOnly(files []prFile, prefixes []string) bool {
	if len(files) == 0 {
		return false
	}
	for _, f := range files {
		matched := false
		for _, p := range prefixes {
			if strings.HasPrefix(f.Filename, p) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func fetchDraftActivity(ctx context.Context, client *Client, pr pullRequestSummary) (time.Time, time.Time, error) {
	lastActivity, err := parseTimestamp(pr.CreatedAt)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("parse created_at for PR #%d: %w", pr.Number, err)
	}
	updateMax := func(raw string) error {
		if raw == "" {
			return nil
		}
		ts, parseErr := parseTimestamp(raw)
		if parseErr != nil {
			return parseErr
		}
		if ts.After(lastActivity) {
			lastActivity = ts
		}
		return nil
	}

	commits, err := getPaginated[prCommit](ctx, client, fmt.Sprintf("/repos/%s/pulls/%d/commits?per_page=100", client.Repo, pr.Number))
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("list commits for PR #%d: %w", pr.Number, err)
	}
	for _, cm := range commits {
		if err := updateMax(cm.Commit.Author.Date); err != nil {
			return time.Time{}, time.Time{}, err
		}
		if err := updateMax(cm.Commit.Committer.Date); err != nil {
			return time.Time{}, time.Time{}, err
		}
	}

	issueComments, err := getPaginated[prComment](ctx, client, fmt.Sprintf("/repos/%s/issues/%d/comments?per_page=100", client.Repo, pr.Number))
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("list issue comments for PR #%d: %w", pr.Number, err)
	}
	var lastWarn time.Time
	for _, ic := range issueComments {
		if strings.Contains(ic.Body, WarnMarker) {
			if ic.CreatedAt != "" {
				ts, parseErr := parseTimestamp(ic.CreatedAt)
				if parseErr != nil {
					return time.Time{}, time.Time{}, parseErr
				}
				if ts.After(lastWarn) {
					lastWarn = ts
				}
			}
			continue
		}
		if strings.Contains(ic.Body, CloseMarker) {
			continue
		}
		if err := updateMax(ic.CreatedAt); err != nil {
			return time.Time{}, time.Time{}, err
		}
		if err := updateMax(ic.UpdatedAt); err != nil {
			return time.Time{}, time.Time{}, err
		}
	}

	reviews, err := getPaginated[prReview](ctx, client, fmt.Sprintf("/repos/%s/pulls/%d/reviews?per_page=100", client.Repo, pr.Number))
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("list reviews for PR #%d: %w", pr.Number, err)
	}
	for _, r := range reviews {
		if err := updateMax(r.SubmittedAt); err != nil {
			return time.Time{}, time.Time{}, err
		}
	}

	reviewComments, err := getPaginated[prComment](ctx, client, fmt.Sprintf("/repos/%s/pulls/%d/comments?per_page=100", client.Repo, pr.Number))
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("list review comments for PR #%d: %w", pr.Number, err)
	}
	for _, rc := range reviewComments {
		if err := updateMax(rc.CreatedAt); err != nil {
			return time.Time{}, time.Time{}, err
		}
		if err := updateMax(rc.UpdatedAt); err != nil {
			return time.Time{}, time.Time{}, err
		}
	}

	return lastActivity, lastWarn, nil
}

func parseTimestamp(raw string) (time.Time, error) {
	if ts, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return ts, nil
	}
	return time.Parse(time.RFC3339, raw)
}

func isStillOpenDraft(ctx context.Context, client *Client, number int, out io.Writer) bool {
	var live pullRequestSummary
	_, err := client.doJSON(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/pulls/%d", client.Repo, number), nil, &live)
	if err != nil {
		_, _ = fmt.Fprintf(out, "Skipping Draft PR #%d: unable to re-fetch PR (%v).\n", number, err)
		return false
	}
	if live.State != "open" || !live.Draft {
		_, _ = fmt.Fprintf(out, "Skipping PR #%d: no longer an open Draft PR.\n", number)
		return false
	}
	return true
}

func warnStaleDraft(ctx context.Context, client *Client, number int, lastTS string, idleHours int, opts CleanupOptions, out io.Writer) error {
	if opts.DryRun {
		_, _ = fmt.Fprintf(out, "[DRY RUN] Would warn stale Draft PR #%d (last activity %s, idle %dh).\n", number, lastTS, idleHours)
		return nil
	}
	if !isStillOpenDraft(ctx, client, number, out) {
		return nil
	}
	body := fmt.Sprintf(
		"%s\nHeads up: this Draft PR has had no commits, comments, or reviews for ~%d hours (last activity: `%s`). It will be closed automatically after %d hours of total inactivity so any linked issue returns to the unblocked `-linked:pr` queue. Push a commit, leave a comment, mark ready for review, or add the `keep-open` / `ep-review` label to keep it open.",
		WarnMarker, idleHours, lastTS, int(opts.CloseAfter.Hours()),
	)
	commentPath := fmt.Sprintf("/repos/%s/issues/%d/comments", client.Repo, number)
	if _, err := client.doJSON(ctx, http.MethodPost, commentPath, map[string]string{"body": body}, nil); err != nil {
		return fmt.Errorf("post inactivity warning on PR #%d: %w", number, err)
	}
	_, _ = fmt.Fprintf(out, "Posted inactivity warning on Draft PR #%d (idle %dh, last activity %s).\n", number, idleHours, lastTS)
	return nil
}

func closeStaleDraft(ctx context.Context, client *Client, number int, lastTS string, idleHours int, opts CleanupOptions, out io.Writer) error {
	if opts.DryRun {
		_, _ = fmt.Fprintf(out, "[DRY RUN] Would close stale Draft PR #%d (last activity %s, idle %dh).\n", number, lastTS, idleHours)
		return nil
	}
	if !isStillOpenDraft(ctx, client, number, out) {
		return nil
	}
	pullPath := fmt.Sprintf("/repos/%s/pulls/%d", client.Repo, number)
	_, err := client.doJSON(ctx, http.MethodPatch, pullPath, map[string]string{"state": "closed"}, nil)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && (apiErr.StatusCode == http.StatusNotFound || apiErr.StatusCode == http.StatusUnprocessableEntity) {
			_, _ = fmt.Fprintf(out, "Skipping Draft PR #%d (HTTP %d): concurrently updated or closed.\n", number, apiErr.StatusCode)
			return nil
		}
		return fmt.Errorf("failed to close stale Draft PR #%d: %w", number, err)
	}

	body := fmt.Sprintf(
		"%s\nClosing this Draft PR automatically after %d hours of inactivity (last commit, comment, or review activity: `%s`, ~%dh ago). Any linked issue is now back in the unblocked `-linked:pr` queue. Reopen this PR when active work resumes, or add the `keep-open` / `ep-review` label to exempt long-running drafts.",
		CloseMarker, int(opts.CloseAfter.Hours()), lastTS, idleHours,
	)
	commentPath := fmt.Sprintf("/repos/%s/issues/%d/comments", client.Repo, number)
	if _, err := client.doJSON(ctx, http.MethodPost, commentPath, map[string]string{"body": body}, nil); err != nil {
		return &postCloseCommentError{number: number, err: err}
	}
	_, _ = fmt.Fprintf(out, "Closed stale Draft PR #%d (idle %dh, last activity %s).\n", number, idleHours, lastTS)
	return nil
}
