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
