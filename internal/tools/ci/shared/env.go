package shared

import (
	"os"
	"os/exec"
	"strings"
)

// ResolveBaseRef identifies the target git base branch from a CLI flag or generic CI environment variable.
func ResolveBaseRef(flagVal string) string {
	if val := strings.TrimSpace(flagVal); val != "" {
		return val
	}
	if val := strings.TrimSpace(os.Getenv("CI_BASE_REF")); val != "" && strings.Trim(val, "0") != "" {
		return val
	}
	return "main"
}

// ResolveGitRef resolves ref (or origin/<ref> on detached CI checkouts) to an existing commit ref.
func ResolveGitRef(root, ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", false
	}
	candidates := []string{ref}
	if !strings.HasPrefix(ref, "origin/") && !strings.HasPrefix(ref, "refs/") && !strings.HasPrefix(ref, "HEAD") {
		candidates = append(candidates, "origin/"+ref)
	}
	for _, cand := range candidates {
		cmd := exec.Command("git", "rev-parse", "--verify", "--quiet", cand+"^{commit}")
		cmd.Dir = root
		if cmd.Run() == nil {
			return cand, true
		}
	}
	return "", false
}

// GitCommitSHA returns the resolved full commit SHA for ref in root, or "" if unavailable.
func GitCommitSHA(root, ref string) string {
	cmd := exec.Command("git", "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// IsFullRun determines if the pipeline is executing a full regression (e.g. Nightly or Release)
// rather than an incremental pull request affected-package run.
func IsFullRun(flagVal bool) bool {
	if flagVal {
		return true
	}
	for _, env := range []string{
		"CI_RUN_ALL",
		"TEST_ALL",
		"NIGHTLY",
		"RELEASE",
	} {
		if val := os.Getenv(env); val == "true" || val == "1" {
			return true
		}
	}
	pipelineType := strings.ToLower(os.Getenv("CI_PIPELINE_TYPE"))
	return pipelineType == "nightly" || pipelineType == "release" || pipelineType == "full"
}


