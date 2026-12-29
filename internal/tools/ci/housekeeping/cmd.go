package housekeeping

import (
	"errors"
	"os"
	"time"

	"github.com/spf13/cobra"
)

const tokenEnvVar = "PR_HOUSEKEEPING_API_TOKEN" //nolint:gosec // env var name, not a hardcoded credential

// NewCmd builds the `ci housekeeping` command group with vendor-neutral flags.
func NewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "housekeeping",
		Short: "Automate open PR branch updates and stale Draft PR cleanup",
	}
	cmd.AddCommand(newUpdatePRsCmd(), newCleanupDraftsCmd())
	return cmd
}

func newUpdatePRsCmd() *cobra.Command {
	var (
		repo    string
		apiURL  string
		baseRef string
		dryRun  bool
	)
	cmd := &cobra.Command{
		Use:   "update-prs",
		Short: "Update open non-draft same-repo PRs that are behind the base branch",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if repo == "" {
				return errors.New("--repo is required (owner/repo)")
			}
			token := os.Getenv(tokenEnvVar)
			if !dryRun && token == "" {
				return errors.New("missing " + tokenEnvVar + " (required unless --dry-run is set)")
			}
			client := &Client{BaseURL: apiURL, Repo: repo, Token: token}
			return UpdateOpenPRs(cmd.Context(), client, UpdateOptions{
				BaseRef: baseRef,
				DryRun:  dryRun,
			}, cmd.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&repo, "repo", "", "Repository in owner/repo format")
	cmd.Flags().StringVar(&apiURL, "api-url", "https://api.github.com", "Repository REST API base URL")
	cmd.Flags().StringVar(&baseRef, "base", "main", "Target base branch")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview updates without mutating PRs")
	return cmd
}

func newCleanupDraftsCmd() *cobra.Command {
	var (
		repo         string
		apiURL       string
		dryRun       bool
		warnAfter    time.Duration
		closeAfter   time.Duration
		minWarnGrace time.Duration
		exemptLabels []string
		exemptPaths  []string
	)
	cmd := &cobra.Command{
		Use:   "cleanup-drafts",
		Short: "Warn idle Draft PRs and close abandoned drafts after grace period",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if repo == "" {
				return errors.New("--repo is required (owner/repo)")
			}
			client := &Client{BaseURL: apiURL, Repo: repo, Token: os.Getenv(tokenEnvVar)}
			return CleanupStaleDrafts(cmd.Context(), client, CleanupOptions{
				DryRun:             dryRun,
				WarnAfter:          warnAfter,
				CloseAfter:         closeAfter,
				MinWarnGrace:       minWarnGrace,
				ExemptLabels:       exemptLabels,
				ExemptPathPrefixes: exemptPaths,
			}, cmd.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&repo, "repo", "", "Repository in owner/repo format")
	cmd.Flags().StringVar(&apiURL, "api-url", "https://api.github.com", "Repository REST API base URL")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview warnings and closures without mutating PRs")
	cmd.Flags().DurationVar(&warnAfter, "warn-after", 48*time.Hour, "Inactivity duration before posting a warning")
	cmd.Flags().DurationVar(&closeAfter, "close-after", 96*time.Hour, "Total inactivity duration before closing a warned draft")
	cmd.Flags().DurationVar(&minWarnGrace, "min-warn-grace", 24*time.Hour, "Minimum time after warning before closing")
	cmd.Flags().StringSliceVar(&exemptLabels, "exempt-label", []string{"keep-open", "ep-review"}, "Labels that exempt Draft PRs from cleanup")
	cmd.Flags().StringSliceVar(&exemptPaths, "exempt-path-prefix", []string{"docs/eps/"}, "Path prefixes that exempt Draft PRs when all changed files match")
	return cmd
}
