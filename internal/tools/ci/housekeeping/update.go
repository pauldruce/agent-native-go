package housekeeping

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// UpdateOptions configures open non-draft PR branch updates.
type UpdateOptions struct {
	BaseRef string
	DryRun  bool
}

type pullRequestSummary struct {
	Number    int       `json:"number"`
	State     string    `json:"state"`
	Draft     bool      `json:"draft"`
	CreatedAt string    `json:"created_at"`
	Labels    []prLabel `json:"labels"`
	Head      prHead    `json:"head"`
}

type prLabel struct {
	Name string `json:"name"`
}

type prHead struct {
	Ref  string  `json:"ref"`
	SHA  string  `json:"sha"`
	Repo *prRepo `json:"repo"`
}

type prRepo struct {
	FullName string `json:"full_name"`
}

type compareResult struct {
	BehindBy int `json:"behind_by"`
}

// UpdateOpenPRs updates open non-draft same-repo PRs targeting opts.BaseRef that are behind base.
func UpdateOpenPRs(ctx context.Context, client *Client, opts UpdateOptions, out io.Writer) error {
	if opts.BaseRef == "" {
		opts.BaseRef = "main"
	}
	path := fmt.Sprintf("/repos/%s/pulls?state=open&base=%s&per_page=100", client.Repo, opts.BaseRef)
	pulls, err := getPaginated[pullRequestSummary](ctx, client, path)
	if err != nil {
		return fmt.Errorf("list open pull requests: %w", err)
	}

	var candidates []pullRequestSummary
	for _, pr := range pulls {
		if pr.Draft || pr.Head.Repo == nil || pr.Head.Repo.FullName != client.Repo {
			continue
		}
		candidates = append(candidates, pr)
	}
	if len(candidates) == 0 {
		_, _ = fmt.Fprintf(out, "No open non-draft same-repo PRs targeting %s.\n", opts.BaseRef)
		return nil
	}

	for _, pr := range candidates {
		cmpPath := fmt.Sprintf("/repos/%s/compare/%s...%s", client.Repo, opts.BaseRef, pr.Head.SHA)
		var cmp compareResult
		if _, err := client.doJSON(ctx, http.MethodGet, cmpPath, nil, &cmp); err != nil {
			_, _ = fmt.Fprintf(out, "Skipping PR #%d (%s): unable to compare %s...%s (%v).\n", pr.Number, pr.Head.Ref, opts.BaseRef, pr.Head.SHA, err)
			continue
		}
		if cmp.BehindBy <= 0 {
			_, _ = fmt.Fprintf(out, "PR #%d (%s) is already up to date with %s; skipping.\n", pr.Number, pr.Head.Ref, opts.BaseRef)
			continue
		}
		if opts.DryRun {
			_, _ = fmt.Fprintf(out, "[DRY RUN] Would update PR #%d (%s) at %s (%d commit(s) behind %s).\n", pr.Number, pr.Head.Ref, pr.Head.SHA, cmp.BehindBy, opts.BaseRef)
			continue
		}

		updatePath := fmt.Sprintf("/repos/%s/pulls/%d/update-branch", client.Repo, pr.Number)
		body := map[string]string{"expected_head_sha": pr.Head.SHA}
		_, err := client.doJSON(ctx, http.MethodPut, updatePath, body, nil)
		if err == nil {
			_, _ = fmt.Fprintf(out, "Updated PR #%d (%s) with latest %s (%d commit(s) behind).\n", pr.Number, pr.Head.Ref, opts.BaseRef, cmp.BehindBy)
			continue
		}
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusUnprocessableEntity {
			_, _ = fmt.Fprintf(out, "Skipping PR #%d (%s) (HTTP 422): merge conflict or stale head SHA race.\n", pr.Number, pr.Head.Ref)
			continue
		}
		return fmt.Errorf("failed to update PR #%d (%s): %w", pr.Number, pr.Head.Ref, err)
	}
	return nil
}
