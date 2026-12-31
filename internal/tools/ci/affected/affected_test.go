package affected_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/affected"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v failed: %s", args, string(out))
}

func TestFindAffectedPackages_IncludesUntrackedFiles(t *testing.T) {
	tmp := t.TempDir()
	runGit(t, tmp, "init", "-b", "main")
	runGit(t, tmp, "config", "user.name", "Test")
	runGit(t, tmp, "config", "user.email", "test@example.com")

	require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/demo\n\ngo 1.26.0\n"), 0644))
	vibeDir := filepath.Join(tmp, "internal", "adaptors", "calculator", "vibe")
	require.NoError(t, os.MkdirAll(vibeDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(vibeDir, "vibe.go"), []byte("package vibe\nfunc Ping() {}\n"), 0644))
	runGit(t, tmp, "add", ".")
	runGit(t, tmp, "commit", "-m", "initial")

	untrackedFile := filepath.Join(vibeDir, "scratch_untracked_test_probe.go")
	content := []byte("//go:build testprobe\n\npackage vibe\n\nfunc UntrackedProbe() {}\n")
	require.NoError(t, os.WriteFile(untrackedFile, content, 0644))
	t.Chdir(tmp)

	pkgs, err := affected.FindAffectedPackages("HEAD")
	require.NoError(t, err)
	assert.Contains(t, pkgs, "example.com/demo/internal/adaptors/calculator/vibe")
}

func TestFindAffectedPackages_IncludesModifiedUnstagedFiles(t *testing.T) {
	tmp := t.TempDir()
	runGit(t, tmp, "init", "-b", "main")
	runGit(t, tmp, "config", "user.name", "Test")
	runGit(t, tmp, "config", "user.email", "test@example.com")

	require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/demo\n\ngo 1.26.0\n"), 0644))
	pkgDir := filepath.Join(tmp, "pkg", "calc")
	require.NoError(t, os.MkdirAll(pkgDir, 0755))
	goFile := filepath.Join(pkgDir, "calc.go")
	require.NoError(t, os.WriteFile(goFile, []byte("package calc\nfunc Add(a, b int) int { return a + b }\n"), 0644))
	runGit(t, tmp, "add", ".")
	runGit(t, tmp, "commit", "-m", "initial")

	// Modify committed file without staging.
	require.NoError(t, os.WriteFile(goFile, []byte("package calc\nfunc Add(a, b int) int { return a + b + 0 }\n"), 0644))
	t.Chdir(tmp)

	pkgs, err := affected.FindAffectedPackages("HEAD")
	require.NoError(t, err)
	assert.Equal(t, []string{"example.com/demo/pkg/calc"}, pkgs)
}

func TestCollectAllChangedFilesUnfiltered_SeparatesDocsAndConfig(t *testing.T) {
	tmp := t.TempDir()
	runGit(t, tmp, "init", "-b", "main")
	runGit(t, tmp, "config", "user.name", "Test")
	runGit(t, tmp, "config", "user.email", "test@example.com")

	require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/demo\n\ngo 1.26.0\n"), 0644))
	require.NoError(t, os.MkdirAll(filepath.Join(tmp, "docs"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "docs/arch.md"), []byte("# Arch\n"), 0644))
	runGit(t, tmp, "add", ".")
	runGit(t, tmp, "commit", "-m", "initial")

	require.NoError(t, os.WriteFile(filepath.Join(tmp, "docs/arch.md"), []byte("# Arch\nTypo fixed.\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(tmp, ".golangci.yml"), []byte("version: \"2\"\n"), 0644))
	t.Chdir(tmp)

	unfiltered, err := affected.CollectAllChangedFilesUnfiltered("HEAD")
	require.NoError(t, err)
	assert.Len(t, unfiltered, 2)

	filtered, err := affected.CollectAllChangedFiles("HEAD")
	require.NoError(t, err)
	assert.Empty(t, filtered, "code filter must exclude docs and .golangci.yml from FindAffectedPackages")
}

func TestFindAffectedPackages_PropagatesToSystemTests(t *testing.T) {
	tmp := t.TempDir()
	runGit(t, tmp, "init", "-b", "main")
	runGit(t, tmp, "config", "user.name", "Test")
	runGit(t, tmp, "config", "user.email", "test@example.com")

	require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/demo\n\ngo 1.26.0\n"), 0644))
	cmdDir := filepath.Join(tmp, "cmd", "app")
	sysDir := filepath.Join(tmp, "tests", "system")
	require.NoError(t, os.MkdirAll(cmdDir, 0755))
	require.NoError(t, os.MkdirAll(sysDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(cmdDir, "main.go"), []byte("package main\nfunc main() {}\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(sysDir, "suite_test.go"), []byte("// +ci:depends_on example.com/demo/cmd/app\npackage system_test\n"), 0644))
	runGit(t, tmp, "add", ".")
	runGit(t, tmp, "commit", "-m", "initial")

	untrackedFile := filepath.Join(cmdDir, "probe_untracked.go")
	content := []byte("//go:build testprobe\n\npackage main\n\nfunc Probe() {}\n")
	require.NoError(t, os.WriteFile(untrackedFile, content, 0644))
	t.Chdir(tmp)

	pkgs, err := affected.FindAffectedPackages("HEAD")
	require.NoError(t, err)
	assert.Contains(t, pkgs, "example.com/demo/cmd/app")
	assert.Contains(t, pkgs, "example.com/demo/tests/system")
}

func TestCollectAllChangedFilesUnfiltered_ErrorWhenGitFails(t *testing.T) {
	tmp := t.TempDir()
	t.Chdir(tmp)

	_, err := affected.CollectAllChangedFilesUnfiltered("HEAD")
	require.Error(t, err)
}

func TestFindAffectedPackages_DistArtifactModificationTriggersSystemTests(t *testing.T) {
	tmp := t.TempDir()
	runGit(t, tmp, "init", "-b", "main")
	runGit(t, tmp, "config", "user.name", "Test")
	runGit(t, tmp, "config", "user.email", "test@example.com")

	require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/demo\n\ngo 1.26.0\n"), 0644))
	for rel, src := range map[string]string{
		"internal/usecases/app/app.go":   "package app\nfunc Run() {}\n",
		"tests/system/suite_test.go":     "// +ci:artifact dist/app\npackage system_test\n",
		"tests/system/admin/suite_test.go": "// +ci:artifact app-admin\npackage admin_test\n",
	} {
		p := filepath.Join(tmp, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0755))
		require.NoError(t, os.WriteFile(p, []byte(src), 0644))
	}
	runGit(t, tmp, "add", ".")
	runGit(t, tmp, "commit", "-m", "initial")

	t.Chdir(tmp)

	// Editing unrelated usecases package must NOT false-match bare "+ci:artifact app" on admin suite.
	pkgsNoArtifact, err := affected.FindAffectedPackagesFromFiles([]string{filepath.Join(tmp, "internal/usecases/app/app.go")})
	require.NoError(t, err)
	assert.Equal(t, []string{"example.com/demo/internal/usecases/app"}, pkgsNoArtifact)

	// Touching dist/app-linux-amd64 triggers tests/system only, not tests/system/admin.
	distDir := filepath.Join(tmp, "dist")
	require.NoError(t, os.MkdirAll(distDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(distDir, "app-linux-amd64"), []byte("bin"), 0755))

	pkgs, err := affected.FindAffectedPackages("HEAD")
	require.NoError(t, err)
	assert.Contains(t, pkgs, "example.com/demo/tests/system")
	assert.NotContains(t, pkgs, "example.com/demo/tests/system/admin")
}

func TestFindAffectedPackages_MultiCmdWireAndTools(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	require.NoError(t, err)

	workerFile := filepath.Join(root, "cmd", "worker", "main.go")
	appFile := filepath.Join(root, "cmd", "app", "main.go")
	wireFile := filepath.Join(root, "cmd", "app", "wire.go")
	entitiesFile := filepath.Join(root, "internal", "entities", "types.go")
	archFile := filepath.Join(root, "internal", "tools", "ci", "arch", "arch.go")

	t.Run("WorkerChange_OnlyAffectsWorker", func(t *testing.T) {
		pkgs, err := affected.FindAffectedPackagesFromFiles([]string{workerFile})
		require.NoError(t, err)
		assert.Contains(t, pkgs, "github.com/pauldruce/agent-native-go/cmd/worker")
		assert.Contains(t, pkgs, "github.com/pauldruce/agent-native-go/tests/system/worker")
		assert.NotContains(t, pkgs, "github.com/pauldruce/agent-native-go/cmd/app")
	})

	t.Run("AppAndWireChange_AffectAppAndSystemTests", func(t *testing.T) {
		for _, f := range []string{appFile, wireFile} {
			pkgs, err := affected.FindAffectedPackagesFromFiles([]string{f})
			require.NoError(t, err)
			assert.Contains(t, pkgs, "github.com/pauldruce/agent-native-go/cmd/app")
			assert.Contains(t, pkgs, "github.com/pauldruce/agent-native-go/tests/system/app")
			assert.NotContains(t, pkgs, "github.com/pauldruce/agent-native-go/cmd/worker")
		}
	})

	t.Run("EntitiesChange_PropagatesToBothCommands", func(t *testing.T) {
		pkgs, err := affected.FindAffectedPackagesFromFiles([]string{entitiesFile})
		require.NoError(t, err)
		assert.Contains(t, pkgs, "github.com/pauldruce/agent-native-go/cmd/worker")
		assert.Contains(t, pkgs, "github.com/pauldruce/agent-native-go/cmd/app")
	})

	t.Run("ToolingArchEdit_MarksArchAffected", func(t *testing.T) {
		pkgs, err := affected.FindAffectedPackagesFromFiles([]string{archFile})
		require.NoError(t, err)
		assert.Contains(t, pkgs, "github.com/pauldruce/agent-native-go/internal/tools/ci/arch")
		assert.Contains(t, pkgs, "github.com/pauldruce/agent-native-go/internal/tools/ci")
	})
}

func TestNewCmd_Test_DirtyLayoutAgnosticWorkspaceFailsOnCI(t *testing.T) {
	tmp := t.TempDir()
	runGit(t, tmp, "init", "-b", "main")
	runGit(t, tmp, "config", "user.name", "Test")
	runGit(t, tmp, "config", "user.email", "test@example.com")

	require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/rootcli\n\ngo 1.26.0\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "main.go"), []byte("package main\nfunc main() {}\n"), 0644))
	pkgDir := filepath.Join(tmp, "pkg", "calc")
	require.NoError(t, os.MkdirAll(pkgDir, 0755))
	calcGo := filepath.Join(pkgDir, "calc.go")
	require.NoError(t, os.WriteFile(calcGo, []byte("package calc\nfunc Add(a, b int) int { return a + b }\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(pkgDir, "calc_test.go"), []byte("package calc\nimport \"testing\"\nfunc TestAdd(t *testing.T) { if Add(1, 2) != 3 { t.Fatal() } }\n"), 0644))
	runGit(t, tmp, "add", ".")
	runGit(t, tmp, "commit", "-m", "initial")

	require.NoError(t, os.WriteFile(calcGo, []byte("package calc\nfunc Add(a, b int) int { return a + b + 1 }\n"), 0644))
	t.Setenv("CI", "true")
	t.Chdir(tmp)

	cmd := affected.NewCmd()
	cmd.PersistentFlags().String("base-ref", "", "")
	cmd.SetArgs([]string{"test"})
	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "uncommitted changes detected on CI runner")
}

func TestFindAffectedPackages_DetachedHeadOriginMainAndCIPushToMain(t *testing.T) {
	setupRepo := func(t *testing.T) (string, string) {
		t.Helper()
		tmp := t.TempDir()
		runGit(t, tmp, "init", "-b", "main")
		runGit(t, tmp, "config", "user.name", "Test")
		runGit(t, tmp, "config", "user.email", "test@example.com")

		require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/demo\n\ngo 1.26.0\n"), 0644))
		for rel, src := range map[string]string{
			"pkg/a/a.go": "package a\nfunc A() int { return 1 }\n",
			"pkg/b/b.go": "package b\nfunc B() int { return 1 }\n",
		} {
			p := filepath.Join(tmp, filepath.FromSlash(rel))
			require.NoError(t, os.MkdirAll(filepath.Dir(p), 0755))
			require.NoError(t, os.WriteFile(p, []byte(src), 0644))
		}
		runGit(t, tmp, "add", ".")
		runGit(t, tmp, "commit", "-m", "initial")

		out, err := exec.Command("git", "-C", tmp, "rev-parse", "HEAD").Output()
		require.NoError(t, err)
		return tmp, string(out[:len(out)-1])
	}

	t.Run("DetachedHeadResolvesOriginMain", func(t *testing.T) {
		tmp, baseSHA := setupRepo(t)
		runGit(t, tmp, "update-ref", "refs/remotes/origin/main", baseSHA)
		runGit(t, tmp, "checkout", "--detach", "HEAD")
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "pkg/a/a.go"), []byte("package a\nfunc A() int { return 2 }\n"), 0644))
		runGit(t, tmp, "add", "pkg/a/a.go")
		runGit(t, tmp, "commit", "-m", "change a")
		runGit(t, tmp, "branch", "-D", "main")

		t.Chdir(tmp)
		pkgs, err := affected.FindAffectedPackages("main")
		require.NoError(t, err)
		assert.Equal(t, []string{"example.com/demo/pkg/a"}, pkgs)
	})

	t.Run("CIPushToMainDiffsAgainstParent", func(t *testing.T) {
		tmp, _ := setupRepo(t)
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "pkg/b/b.go"), []byte("package b\nfunc B() int { return 2 }\n"), 0644))
		runGit(t, tmp, "add", "pkg/b/b.go")
		runGit(t, tmp, "commit", "-m", "push change b")

		t.Setenv("CI", "true")
		t.Chdir(tmp)
		pkgs, err := affected.FindAffectedPackages("main")
		require.NoError(t, err)
		assert.Equal(t, []string{"example.com/demo/pkg/b"}, pkgs)
	})
}

func TestFilterPackagesByRequires(t *testing.T) {
	allPkgs := []shared.PackageInfo{
		{ImportPath: "example.com/mod/plain"},
		{ImportPath: "example.com/mod/claude", Requires: []string{"claude"}},
		{ImportPath: "example.com/mod/matlab", Requires: []string{"matlab"}},
	}
	input := []string{
		"example.com/mod/plain",
		"example.com/mod/claude",
		"example.com/mod/matlab",
	}

	t.Run("NoFilterReturnsAll", func(t *testing.T) {
		assert.Equal(t, input, affected.FilterPackagesByRequires(input, allPkgs, affected.TestFilterOptions{}))
	})

	t.Run("ExcludeDepsSkipsRequiredPackages", func(t *testing.T) {
		got := affected.FilterPackagesByRequires(input, allPkgs, affected.TestFilterOptions{ExcludeDeps: true})
		assert.Equal(t, []string{"example.com/mod/plain"}, got)
	})

	t.Run("OnlyDepSelectsMatchingPackage", func(t *testing.T) {
		got := affected.FilterPackagesByRequires(input, allPkgs, affected.TestFilterOptions{OnlyDep: "matlab"})
		assert.Equal(t, []string{"example.com/mod/matlab"}, got)
	})
}

