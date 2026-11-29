package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCIGateAndPreCommitContracts(t *testing.T) {
	root := shared.FindModuleRoot()
	ghaBytes, err := os.ReadFile(filepath.Join(root, ".github/workflows/ci.yml"))
	require.NoError(t, err)
	gha := string(ghaBytes)

	start := strings.Index(gha, `if [ "${{ needs.plan.result }}" != "success" ]; then`)
	require.Positive(t, start, "ci-gate script block missing from .github/workflows/ci.yml")
	scriptTmpl := strings.TrimSpace(gha[start:])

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
}

func TestGitLabCIGateAndDownstreamGuards(t *testing.T) {
	root := shared.FindModuleRoot()
	glBytes, err := os.ReadFile(filepath.Join(root, ".gitlab-ci.yml"))
	require.NoError(t, err)
	gl := string(glBytes)

	// Extract ci-gate shell block from `if [ "$ARCH_OK" != "true" ] || [ -z "$HAS_CHANGES" ]; then`
	start := strings.Index(gl, `if [ "$ARCH_OK" != "true" ] || [ -z "$HAS_CHANGES" ]; then`)
	require.Positive(t, start, "ci-gate guard missing in .gitlab-ci.yml")
	gateScript := strings.TrimSpace(gl[start:])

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

	runGateWithServer := func(planContent *string, serverURL, mode string) (string, error) {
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
		cmd := exec.Command("sh", "-c", script)
		cmd.Dir = tmp
		pathVal := binDir + ":" + os.Getenv("PATH")
		cmd.Env = append(os.Environ(), "PATH="+pathVal, "GATE_POLL_INTERVAL=0", "GATE_POLL_ATTEMPTS=5", "FAKE_MODE="+mode)
		err := cmd.Run()
		pollData, _ := os.ReadFile(pollFile)
		return strings.TrimSpace(string(pollData)), err
	}

	strPtr := func(s string) *string { return &s }
	_, err = runGateWithServer(nil, "%teamcity.serverUrl%", "offline")
	require.Error(t, err, "missing plan.json must fail SmartGatekeeper")
	_, err = runGateWithServer(strPtr(`{"arch_ok":false,"has_changes":true,"required_checks":["pre-build-linux"]}`), "%teamcity.serverUrl%", "offline")
	require.Error(t, err, "arch_ok=false with changes must fail")
	_, err = runGateWithServer(strPtr(`{"arch_ok":false,"has_changes":false,"required_checks":[]}`), "%teamcity.serverUrl%", "offline")
	require.Error(t, err, "arch_ok=false doc-only must fail")
	_, err = runGateWithServer(strPtr(`{"arch_ok":true,"has_changes":false,"required_checks":[]}`), "%teamcity.serverUrl%", "offline")
	require.NoError(t, err, "arch_ok=true doc-only must pass")
	_, err = runGateWithServer(strPtr(`{"arch_ok":true,"has_changes":true,"required_checks":["pre-build-linux"]}`), "%teamcity.serverUrl%", "offline")
	require.NoError(t, err, "arch_ok=true with changes must pass when offline")

	_, err = runGateWithServer(strPtr(`{"arch_ok":true,"has_changes":true,"required_checks":["pre-build-linux","pre-build-darwin"]}`), "http://teamcity.local", "online")
	require.Error(t, err, "failed PreBuildTestsMac build status must fail SmartGatekeeper")

	pollCount, err := runGateWithServer(strPtr(`{"arch_ok":true,"has_changes":true,"required_checks":["pre-build-linux","post-build-windows"]}`), "http://teamcity.local", "online")
	require.NoError(t, err, "all required builds SUCCESS must pass SmartGatekeeper")
	assert.Equal(t, "3", pollCount, "SmartGatekeeper must retry transient curl errors and poll until finished")
}

func TestPreCommitHook_FastExitAndPartialStaging(t *testing.T) {
	root := shared.FindModuleRoot()
	hookPath := filepath.Join(root, ".githooks", "pre-commit")
	info, err := os.Stat(hookPath)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode().Perm()&0111, ".githooks/pre-commit must be executable")

	tmp := t.TempDir()
	runGit := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = tmp
		out, gerr := cmd.CombinedOutput()
		require.NoError(t, gerr, "git %v failed: %s", args, string(out))
	}
	runGit("init", "-b", "main")
	runGit("config", "user.name", "Test")
	runGit("config", "user.email", "test@example.com")
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "note.txt"), []byte("hello\n"), 0644))
	runGit("add", "note.txt")

	cmd := exec.Command(hookPath)
	cmd.Dir = tmp
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "pre-commit should exit 0 immediately for non-code/non-doc files; got:\n%s", string(out))
}

func copyWorkingRepoToTempGit(t *testing.T, srcRoot string) string {
	t.Helper()
	tmp := t.TempDir()

	lsCmd := exec.Command("git", "ls-files", "--cached", "--others", "--exclude-standard")
	lsCmd.Dir = srcRoot
	lsOut, err := lsCmd.Output()
	require.NoError(t, err)

	for rel := range strings.SplitSeq(strings.TrimSpace(string(lsOut)), "\n") {
		if rel == "" || strings.HasPrefix(rel, "dist/") {
			continue
		}
		src := filepath.Join(srcRoot, filepath.FromSlash(rel))
		info, statErr := os.Stat(src)
		if statErr != nil || info.IsDir() {
			continue
		}
		dst := filepath.Join(tmp, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(dst), 0755))
		data, rerr := os.ReadFile(src)
		require.NoError(t, rerr)
		require.NoError(t, os.WriteFile(dst, data, info.Mode().Perm()))
	}

	runGit := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = tmp
		out, gerr := cmd.CombinedOutput()
		require.NoError(t, gerr, "git %v failed: %s", args, string(out))
	}
	runGit("init", "-b", "main")
	runGit("config", "user.name", "Test")
	runGit("config", "user.email", "test@example.com")
	runGit("add", ".")
	runGit("commit", "-m", "snapshot")
	return tmp
}

func TestPreCommitHook_EndToEndStagedChecks(t *testing.T) {
	runHook := func(t *testing.T, repoDir string) (string, error) {
		t.Helper()
		cmd := exec.Command(filepath.Join(repoDir, ".githooks", "pre-commit"))
		cmd.Dir = repoDir
		cmd.Env = append(os.Environ(), "MISE_TRUSTED_CONFIG_PATHS="+repoDir)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	runGit := func(t *testing.T, dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "git %v failed: %s", args, string(out))
	}

	repoRoot := shared.FindModuleRoot()

	t.Run("StagedCleanGoLeafPasses", func(t *testing.T) {
		dir := copyWorkingRepoToTempGit(t, repoRoot)
		target := filepath.Join(dir, "internal/adaptors/calculator/basic/basic.go")
		orig, err := os.ReadFile(target)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(target, append(orig, []byte("\n// benign comment\n")...), 0644))
		runGit(t, dir, "add", "internal/adaptors/calculator/basic/basic.go")

		out, err := runHook(t, dir)
		require.NoError(t, err, "pre-commit must pass on clean staged leaf package even without `mise exec` wrapper;\n%s", out)
	})

	t.Run("StagedCleanGoLeafWithNonMiseShimPathPasses", func(t *testing.T) {
		miseBin, err := exec.LookPath("mise")
		require.NoError(t, err)

		dir := copyWorkingRepoToTempGit(t, repoRoot)
		target := filepath.Join(dir, "internal/adaptors/calculator/basic/basic.go")
		orig, err := os.ReadFile(target)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(target, append(orig, []byte("\n// benign comment\n")...), 0644))
		runGit(t, dir, "add", "internal/adaptors/calculator/basic/basic.go")

		strippedPath := filepath.Dir(miseBin) + ":/usr/local/bin:/usr/bin:/bin"
		cmd := exec.Command(filepath.Join(dir, ".githooks", "pre-commit"))
		cmd.Dir = dir
		var env []string
		for _, kv := range os.Environ() {
			if strings.HasPrefix(kv, "PATH=") {
				continue
			}
			env = append(env, kv)
		}
		env = append(env, "PATH="+strippedPath, "MISE_TRUSTED_CONFIG_PATHS="+dir)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "pre-commit must pass using mise-pinned golangci-lint even when mise shims are absent from PATH;\n%s", string(out))
	})

	t.Run("PartialStagingEmitsWarning", func(t *testing.T) {
		dir := copyWorkingRepoToTempGit(t, repoRoot)
		target := filepath.Join(dir, "AGENTS.md")
		orig, err := os.ReadFile(target)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(target, append(orig, []byte("\n<!-- staged -->\n")...), 0644))
		runGit(t, dir, "add", "AGENTS.md")
		require.NoError(t, os.WriteFile(target, append(orig, []byte("\n<!-- staged -->\n<!-- unstaged -->\n")...), 0644))

		out, err := runHook(t, dir)
		require.NoError(t, err, "unexpected failure on partial staging warning check:\n%s", out)
		assert.Contains(t, out, "partially staged edits")
	})

	t.Run("StagedRootMarkdownViolationFails", func(t *testing.T) {
		dir := copyWorkingRepoToTempGit(t, repoRoot)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "UNALLOWED_ROOT.md"), []byte("# Bad\n"), 0644))
		runGit(t, dir, "add", "UNALLOWED_ROOT.md")

		out, err := runHook(t, dir)
		require.Error(t, err)
		assert.Contains(t, out, "DOC_POLICY")
	})

	t.Run("StagedLayerViolationFails", func(t *testing.T) {
		dir := copyWorkingRepoToTempGit(t, repoRoot)
		badFile := filepath.Join(dir, "internal/entities/bad.go")
		require.NoError(t, os.WriteFile(badFile, []byte("package entities\nimport \"github.com/pauldruce/agent-native-go/internal/dependencies\"\nvar _ = dependencies.Catalog\n"), 0644))
		runGit(t, dir, "add", "internal/entities/bad.go")

		out, err := runHook(t, dir)
		require.Error(t, err)
		assert.Contains(t, out, "depguard", "expected depguard failure:\n%s", out)
	})

	t.Run("StagedWireDriftFails", func(t *testing.T) {
		dir := copyWorkingRepoToTempGit(t, repoRoot)
		wirePath := filepath.Join(dir, "cmd/app/wire.go")
		orig, err := os.ReadFile(wirePath)
		require.NoError(t, err)
		mutated := strings.Replace(string(orig), "basic.New,\n", "", 1)
		require.NoError(t, os.WriteFile(wirePath, []byte(mutated), 0644))
		runGit(t, dir, "add", "cmd/app/wire.go")

		out, err := runHook(t, dir)
		require.Error(t, err)
		assert.Contains(t, out, "wire", "expected wire-check failure when wire.go is staged without wire_gen.go:\n%s", out)
	})

	t.Run("StagedDeletedFileInWireDirStillTriggersWireCheck", func(t *testing.T) {
		dir := copyWorkingRepoToTempGit(t, repoRoot)
		// Staged deletion of a non-wire file in cmd/app/ plus an unregenerated wire.go edit should still trigger wire:check on the staged deletion if wire_gen.go is out of sync.
		extra := filepath.Join(dir, "cmd/app/extra_dep.go")
		require.NoError(t, os.WriteFile(extra, []byte("package main\n"), 0644))
		runGit(t, dir, "add", "cmd/app/extra_dep.go")
		runGit(t, dir, "commit", "-m", "add extra file in wire dir")

		wirePath := filepath.Join(dir, "cmd/app/wire.go")
		orig, err := os.ReadFile(wirePath)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(wirePath, []byte(strings.Replace(string(orig), "basic.New,\n", "", 1)), 0644))
		runGit(t, dir, "add", "cmd/app/wire.go")
		runGit(t, dir, "commit", "-m", "stale wire_gen left intentionally")

		runGit(t, dir, "rm", "cmd/app/extra_dep.go")
		out, err := runHook(t, dir)
		require.Error(t, err)
		assert.Contains(t, out, "wire", "expected staged deletion inside wireinject dir to trigger wire:check;\n%s", out)
	})
}
