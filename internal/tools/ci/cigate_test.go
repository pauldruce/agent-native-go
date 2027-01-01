package main_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// extractYAMLJobBlock returns the lines belonging to jobName at jobIndent spaces,
// stopping at the next non-empty, non-comment line with indentation <= jobIndent.
func extractYAMLJobBlock(doc, jobName string, jobIndent int) string {
	header := strings.Repeat(" ", jobIndent) + jobName + ":"
	lines := strings.Split(doc, "\n")
	startIdx := -1
	for i, line := range lines {
		if line == header || strings.HasPrefix(line, header+" ") {
			startIdx = i
			break
		}
	}
	if startIdx < 0 {
		return ""
	}

	endIdx := len(lines)
	for i := startIdx + 1; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent <= jobIndent {
			endIdx = i
			break
		}
	}
	return strings.Join(lines[startIdx:endIdx], "\n")
}

func TestGitHubActionsCIGateContracts(t *testing.T) {
	root := shared.FindModuleRoot()
	ghaBytes, err := os.ReadFile(filepath.Join(root, ".github/workflows/ci.yml"))
	require.NoError(t, err)
	ghaBlock := extractYAMLJobBlock(string(ghaBytes), "ci-gate", 2)
	require.NotEmpty(t, ghaBlock, "ci-gate job block missing from .github/workflows/ci.yml")

	start := strings.Index(ghaBlock, `if [ "${{ needs.plan.result }}" != "success" ]; then`)
	require.Positive(t, start, "ci-gate script block missing from .github/workflows/ci.yml")
	scriptTmpl := strings.TrimSpace(ghaBlock[start:])

	evalGate := func(planResult, archOK, hasChanges, reqJSON, preLinuxResult, buildResult, postLinuxResult string) error {
		s := scriptTmpl
		s = strings.ReplaceAll(s, "${{ needs.plan.result }}", planResult)
		s = strings.ReplaceAll(s, "${{ needs.plan.outputs.arch_ok }}", archOK)
		s = strings.ReplaceAll(s, "${{ needs.plan.outputs.has_changes }}", hasChanges)
		s = strings.ReplaceAll(s, "${{ needs.plan.outputs.required_checks }}", reqJSON)
		s = strings.ReplaceAll(s, "${{ needs.pre-build-linux.result }}", preLinuxResult)
		s = strings.ReplaceAll(s, "${{ needs.pre-build-darwin.result }}", "skipped")
		s = strings.ReplaceAll(s, "${{ needs.pre-build-windows.result }}", "skipped")
		s = strings.ReplaceAll(s, "${{ needs.build-binaries.result }}", buildResult)
		s = strings.ReplaceAll(s, "${{ needs.post-build-linux.result }}", postLinuxResult)
		s = strings.ReplaceAll(s, "${{ needs.post-build-darwin.result }}", "skipped")
		s = strings.ReplaceAll(s, "${{ needs.post-build-windows.result }}", "skipped")

		cmd := exec.Command("sh", "-c", s)
		return cmd.Run()
	}

	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq not installed; skipping ci-gate shell evaluation")
	}

	require.Error(t, evalGate("failure", "", "", "[]", "skipped", "skipped", "skipped"), "plan failure must fail ci-gate")
	require.Error(t, evalGate("success", "false", "true", `["pre-build-linux"]`, "success", "skipped", "skipped"), "arch_ok=false with changes must fail ci-gate")
	require.Error(t, evalGate("success", "false", "false", "[]", "skipped", "skipped", "skipped"), "arch_ok=false doc-only PR must fail ci-gate")
	require.Error(t, evalGate("success", "true", "true", `["pre-build-linux"]`, "failure", "skipped", "skipped"), "failed required check must fail ci-gate")

	require.NoError(t, evalGate("success", "true", "false", "[]", "skipped", "skipped", "skipped"), "clean doc-only PR must pass ci-gate")
	require.NoError(t, evalGate("success", "true", "true", `["pre-build-linux","build-binaries","post-build-linux"]`, "success", "success", "success"), "all required checks passing must pass ci-gate")

	// post-build-* jobs depend on build-binaries, whose upstream pre-build-* jobs may be skipped.
	// Without an explicit status check function (!cancelled() or always()), GitHub Actions wraps
	// job-level `if:` in an implicit success() that evaluates to false whenever any transitive
	// ancestor was skipped. With a status check function, they must also explicitly require
	// needs.build-binaries.result == 'success'.
	ghaDoc := string(ghaBytes)
	for _, tc := range []struct {
		job    string
		output string
	}{
		{job: "post-build-linux", output: "needs.plan.outputs.post_build_linux == 'true'"},
		{job: "post-build-darwin", output: "needs.plan.outputs.post_build_darwin == 'true'"},
		{job: "post-build-windows", output: "needs.plan.outputs.post_build_windows == 'true'"},
	} {
		jobBlock := extractYAMLJobBlock(ghaDoc, tc.job, 2)
		require.NotEmpty(t, jobBlock, "%s job block missing from .github/workflows/ci.yml", tc.job)
		assert.True(t,
			strings.Contains(jobBlock, "!cancelled()") || strings.Contains(jobBlock, "always()"),
			"%s must include !cancelled() or always() so skipped pre-build-* ancestors do not skip it", tc.job,
		)
		assert.Contains(t, jobBlock, "needs.plan.result == 'success'", "%s must require plan success", tc.job)
		assert.Contains(t, jobBlock, "needs.build-binaries.result == 'success'", "%s must explicitly require build-binaries success", tc.job)
		assert.Contains(t, jobBlock, "needs.plan.outputs.arch_ok == 'true'", "%s must require arch_ok == 'true'", tc.job)
		assert.Contains(t, jobBlock, tc.output, "%s must check its planner output flag", tc.job)
	}
}

func TestGitLabCIGateAndDownstreamGuards(t *testing.T) {
	root := shared.FindModuleRoot()
	glBytes, err := os.ReadFile(filepath.Join(root, ".gitlab-ci.yml"))
	require.NoError(t, err)
	gl := string(glBytes)

	glBlock := extractYAMLJobBlock(gl, "ci-gate", 0)
	require.NotEmpty(t, glBlock, "ci-gate job block missing in .gitlab-ci.yml")

	// Extract ci-gate shell block from `if [ "$ARCH_OK" != "true" ] || [ -z "$HAS_CHANGES" ]; then`
	start := strings.Index(glBlock, `if [ "$ARCH_OK" != "true" ] || [ -z "$HAS_CHANGES" ]; then`)
	require.Positive(t, start, "ci-gate guard missing in .gitlab-ci.yml")
	gateScript := strings.TrimSpace(glBlock[start:])

	runScript := func(script string, env ...string) error {
		cmd := exec.Command("sh", "-c", script)
		cmd.Env = append(os.Environ(), env...)
		return cmd.Run()
	}

	require.Error(t, runScript(gateScript, "ARCH_OK=", "HAS_CHANGES="), "empty plan outputs must fail GitLab ci-gate")
	require.Error(t, runScript(gateScript, "ARCH_OK=false", "HAS_CHANGES=true"), "ARCH_OK=false with changes must fail GitLab ci-gate")
	require.Error(t, runScript(gateScript, "ARCH_OK=false", "HAS_CHANGES=false"), "ARCH_OK=false doc-only must fail GitLab ci-gate")
	require.NoError(t, runScript(gateScript, "ARCH_OK=true", "HAS_CHANGES=false"), "ARCH_OK=true doc-only must pass GitLab ci-gate")
	require.NoError(t, runScript(gateScript, "ARCH_OK=true", "HAS_CHANGES=true"), "ARCH_OK=true with changes must pass GitLab ci-gate")

	// Extract downstream early-exit guards for build:cross-compile and system-test:linux.
	buildGuard := `if [ "$ARCH_OK" != "true" ] || [ "$RUN_BUILD" != "true" ]; then exit 0; fi; exit 2`
	assert.Contains(t, gl, `if [ "$ARCH_OK" != "true" ] || [ "$RUN_BUILD" != "true" ]; then`)
	require.NoError(t, runScript(buildGuard, "ARCH_OK=false", "RUN_BUILD=true"), "build:cross-compile must exit 0 early when ARCH_OK=false")

	sysGuard := `if [ "$ARCH_OK" != "true" ] || [ "$RUN_POST_BUILD_LINUX" != "true" ]; then exit 0; fi; exit 2`
	assert.Contains(t, gl, `if [ "$ARCH_OK" != "true" ] || [ "$RUN_POST_BUILD_LINUX" != "true" ]; then`)
	require.NoError(t, runScript(sysGuard, "ARCH_OK=false", "RUN_POST_BUILD_LINUX=true"), "system-test:linux must exit 0 early when ARCH_OK=false")
}

func TestTeamCitySettingsContracts(t *testing.T) {
	root := shared.FindModuleRoot()
	tcBytes, err := os.ReadFile(filepath.Join(root, ".teamcity/settings.kts"))
	require.NoError(t, err)
	tc := string(tcBytes)

	assert.NotContains(t, tc, "-:docs/**", "SmartTrigger must run on doc edits so arch check validates doc anchors and SVGs")
	assert.NotContains(t, tc, "-:*.md", "SmartTrigger must run on root Markdown edits so DOC_POLICY runs")
	assert.NotContains(t, tc, "Assuming full success", "SmartGatekeeper must fail closed when plan.json is missing")
	assert.Contains(t, tc, "/tmp/ci arch check")
	assert.Contains(t, tc, "mise run wire:check")
	assert.Contains(t, tc, "chmod +x")
	assert.Contains(t, tc, "snapshot(SmartTrigger)")
	assert.Contains(t, tc, "snapshot(CompileBinaries)")
	assert.NotContains(t, tc, "snapshot(PreBuildTestsLinux)", "unconditional snapshot on PreBuildTestsLinux would force builds on doc-only PRs")
	assert.Contains(t, tc, `param("env.CI", "true")`)
	assert.Contains(t, tc, `param("env.CI_BASE_REF"`)
	assert.Contains(t, tc, "PreBuildTestsMac")
	assert.Contains(t, tc, "PostBuildTestsWindows")

	// SmartGatekeeper itself must not hold an unconditional snapshot(CompileBinaries) (PostBuildTestBase owns that).
	gkIdx := strings.Index(tc, "object SmartGatekeeper")
	require.Positive(t, gkIdx)
	assert.NotContains(t, tc[gkIdx:], "snapshot(CompileBinaries)", "SmartGatekeeper must not force CompileBinaries on doc-only runs")

	nightlyIdx := strings.Index(tc, "object NightlyFullRegression")
	require.Positive(t, nightlyIdx)
	assert.Contains(t, tc[nightlyIdx:], "mise run ci:nightly")

	ciSetupBytes, err := os.ReadFile(filepath.Join(root, "docs/ci-setup.md"))
	require.NoError(t, err)
	assert.NotContains(t, string(ciSetupBytes), "ci-post-build-test", "docs/ci-setup.md must reference canonical mise run ci:post-build-test")

	marker := `ARCH_OK=${'$'}(jq -r .arch_ok plan.json)`
	idx := strings.Index(tc, marker)
	require.Positive(t, idx, "SmartGatekeeper fail-closed arch_ok check missing from .teamcity/settings.kts")
	endIdx := strings.Index(tc[idx:], `""".trimIndent()`)
	require.Positive(t, endIdx)

	// Reconstruct the shell body inside SmartGatekeeper by unescaping Kotlin's ${'$'}.
	scriptBody := strings.ReplaceAll(tc[strings.LastIndex(tc[:idx], "set -euo pipefail"):idx+endIdx], "${'$'}", "$")

	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq not installed; skipping SmartGatekeeper shell evaluation")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not installed; skipping SmartGatekeeper shell evaluation")
	}

	runGateWithServer := func(planContent *string, serverURL string) (string, error) {
		tmp := t.TempDir()
		if planContent != nil {
			require.NoError(t, os.WriteFile(filepath.Join(tmp, "plan.json"), []byte(*planContent), 0644))
		}
		binDir := filepath.Join(tmp, "bin")
		require.NoError(t, os.MkdirAll(binDir, 0755))
		pollFile := filepath.Join(tmp, "poll_count")
		reqLog := filepath.Join(tmp, "curl_requests.log")
		fakeCurl := `#!/usr/bin/env sh
url=""
for a in "$@"; do url="$a"; done
printf '%s\n' "$url" >> "` + reqLog + `"
case "$url" in
  *PreBuildTestsMac*)
    printf '%s\n' '{"build":[{"state":"finished","status":"FAILURE"}]}'
    ;;
  *PostBuildTestsWindows*)
    c=0
    if [ -f "` + pollFile + `" ]; then c=$(cat "` + pollFile + `"); fi
    c=$((c + 1))
    printf '%s' "$c" > "` + pollFile + `"
    if [ "$c" -eq 1 ]; then
      exit 22
    elif [ "$c" -eq 2 ]; then
      printf '%s\n' '{"build":[{"state":"running","status":"SUCCESS"}]}'
    else
      printf '%s\n' '{"build":[{"state":"finished","status":"SUCCESS"}]}'
    fi
    ;;
  *)
    printf '%s\n' '{"build":[{"state":"finished","status":"SUCCESS"}]}'
    ;;
esac
`
		require.NoError(t, os.WriteFile(filepath.Join(binDir, "curl"), []byte(fakeCurl), 0755))

		script := strings.ReplaceAll(scriptBody, "%teamcity.serverUrl%", serverURL)
		script = strings.ReplaceAll(script, "%teamcity.auth.userId%", "u")
		script = strings.ReplaceAll(script, "%teamcity.auth.password%", "p")
		script = strings.ReplaceAll(script, "%build.vcs.number%", "abc123")
		script = strings.ReplaceAll(script, "%teamcity.build.branch%", "main")
		cmd := exec.Command("bash", "-c", script)
		cmd.Dir = tmp
		pathVal := binDir + ":" + os.Getenv("PATH")
		cmd.Env = append(os.Environ(), "PATH="+pathVal, "GATE_POLL_INTERVAL=0", "GATE_POLL_ATTEMPTS=5")
		err := cmd.Run()
		pollData, readErr := os.ReadFile(pollFile)
		if !errors.Is(readErr, os.ErrNotExist) {
			require.NoError(t, readErr, "failed to read poll file")
		}
		return strings.TrimSpace(string(pollData)), err
	}

	strPtr := func(s string) *string { return &s }
	_, err = runGateWithServer(nil, "%teamcity.serverUrl%")
	require.Error(t, err, "missing plan.json must fail SmartGatekeeper")
	_, err = runGateWithServer(strPtr(`{"arch_ok":false,"has_changes":true,"required_checks":["pre-build-linux"]}`), "%teamcity.serverUrl%")
	require.Error(t, err, "arch_ok=false with changes must fail")
	_, err = runGateWithServer(strPtr(`{"arch_ok":false,"has_changes":false,"required_checks":[]}`), "%teamcity.serverUrl%")
	require.Error(t, err, "arch_ok=false doc-only must fail")
	_, err = runGateWithServer(strPtr(`{"arch_ok":true,"has_changes":false,"required_checks":[]}`), "%teamcity.serverUrl%")
	require.NoError(t, err, "arch_ok=true doc-only must pass")
	_, err = runGateWithServer(strPtr(`{"arch_ok":true,"has_changes":true,"required_checks":["pre-build-linux"]}`), "%teamcity.serverUrl%")
	require.NoError(t, err, "arch_ok=true with changes must pass when offline")

	_, err = runGateWithServer(strPtr(`{"arch_ok":true,"has_changes":true,"required_checks":["pre-build-linux","pre-build-darwin"]}`), "http://teamcity.local")
	require.Error(t, err, "failed PreBuildTestsMac build status must fail SmartGatekeeper")

	pollCount, err := runGateWithServer(strPtr(`{"arch_ok":true,"has_changes":true,"required_checks":["pre-build-linux","post-build-windows"]}`), "http://teamcity.local")
	require.NoError(t, err, "all required builds SUCCESS must pass SmartGatekeeper")
	assert.Equal(t, "3", pollCount, "SmartGatekeeper must retry transient curl errors and poll until finished")
}
