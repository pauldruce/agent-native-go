// White-box package plan tests unexported planning helpers (computeIncrementalPlan,
// detectOSSpecificNeeds, splitChangedFiles) without widening the package's public API.
package plan

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
)

func TestComputePlan_FullRun(t *testing.T) {
	plan, err := ComputePlan(PlanOptions{
		RunAll: true,
	})
	require.NoError(t, err)

	assert.True(t, plan.HasChanges)
	assert.True(t, plan.IsFullRun)
	assert.True(t, plan.Builds.PreBuildLinux)
	assert.True(t, plan.Builds.PreBuildDarwin)
	assert.True(t, plan.Builds.PreBuildWindows)
	assert.True(t, plan.Builds.CompileBinaries)
	assert.True(t, plan.Builds.PostBuildLinux)
	assert.True(t, plan.Builds.PostBuildDarwin)
	assert.True(t, plan.Builds.PostBuildWindows)
	assert.NotEmpty(t, plan.Dependencies)

	expectedChecks := []string{
		"pre-build-linux",
		"pre-build-darwin",
		"pre-build-windows",
		"build-binaries",
		"post-build-linux",
		"post-build-darwin",
		"post-build-windows",
		"test-claude",
		"test-matlab",
	}
	assert.Equal(t, expectedChecks, plan.RequiredChecks)
}

func TestComputeIncrementalPlan_WorkerOnly(t *testing.T) {
	root := shared.FindModuleRoot()
	allPkgs, err := shared.LoadModulePackagesAST(root)
	require.NoError(t, err)
	modInfo, err := shared.ReadGoMod(root)
	require.NoError(t, err)
	mains, err := shared.DiscoverRuntimeMains(root)
	require.NoError(t, err)

	changedFiles := []string{filepath.Join(root, "cmd", "worker", "main.go")}
	affectedPkgs := []string{
		"github.com/pauldruce/agent-native-go/cmd/worker",
		"github.com/pauldruce/agent-native-go/tests/system/worker",
	}

	plan := computeIncrementalPlan(changedFiles, affectedPkgs, allPkgs, modInfo.ModulePath, mains, false)

	assert.True(t, plan.HasChanges)
	assert.False(t, plan.IsFullRun)
	assert.True(t, plan.Builds.PreBuildLinux)
	assert.False(t, plan.Builds.PreBuildDarwin)
	assert.False(t, plan.Builds.PreBuildWindows)
	assert.True(t, plan.Builds.CompileBinaries)
	assert.True(t, plan.Builds.PostBuildLinux)
	assert.True(t, plan.Builds.PostBuildDarwin)
	assert.True(t, plan.Builds.PostBuildWindows)

	assert.Contains(t, plan.RequiredChecks, "pre-build-linux")
	assert.Contains(t, plan.RequiredChecks, "build-binaries")
	assert.Contains(t, plan.RequiredChecks, "post-build-linux")
	assert.NotContains(t, plan.RequiredChecks, "pre-build-windows")
	assert.NotContains(t, plan.RequiredChecks, "pre-build-darwin")
}

func TestComputeIncrementalPlan_ToolingConfigAndWire(t *testing.T) {
	rootMains := []shared.RuntimeBinary{{Name: "mytool", RelPath: ".", ImportPath: "example.com/mytool"}}

	t.Run("ConfigOnlyOnRootMainRepoDoesNotTriggerCompileBinaries", func(t *testing.T) {
		p := computeIncrementalPlan(nil, nil, nil, "example.com/mytool", rootMains, true)
		assert.True(t, p.HasChanges)
		assert.True(t, p.Builds.PreBuildLinux)
		assert.False(t, p.Builds.PreBuildDarwin)
		assert.False(t, p.Builds.PreBuildWindows)
		assert.False(t, p.Builds.CompileBinaries)
		assert.Equal(t, []string{"pre-build-linux"}, p.RequiredChecks)
	})

	t.Run("InternalToolsEditSchedulesLinuxOnly", func(t *testing.T) {
		p := computeIncrementalPlan(
			[]string{"/repo/internal/tools/ci/arch/arch.go"},
			[]string{"github.com/pauldruce/agent-native-go/internal/tools/ci/arch"},
			nil,
			"github.com/pauldruce/agent-native-go",
			[]shared.RuntimeBinary{{Name: "app", RelPath: "cmd/app", ImportPath: "github.com/pauldruce/agent-native-go/cmd/app"}},
			false,
		)
		assert.True(t, p.HasChanges)
		assert.True(t, p.Builds.PreBuildLinux)
		assert.False(t, p.Builds.PreBuildDarwin)
		assert.False(t, p.Builds.PreBuildWindows)
		assert.False(t, p.Builds.CompileBinaries)
		assert.Equal(t, []string{"pre-build-linux"}, p.RequiredChecks)
	})

	t.Run("WireGoTriggersPreBuildLinuxAndCompileBinaries", func(t *testing.T) {
		p := computeIncrementalPlan(
			[]string{"/repo/cmd/app/wire.go"},
			[]string{"github.com/pauldruce/agent-native-go/cmd/app", "github.com/pauldruce/agent-native-go/tests/system"},
			nil,
			"github.com/pauldruce/agent-native-go",
			[]shared.RuntimeBinary{{Name: "app", RelPath: "cmd/app", ImportPath: "github.com/pauldruce/agent-native-go/cmd/app"}},
			false,
		)
		assert.True(t, p.HasChanges)
		assert.True(t, p.Builds.PreBuildLinux)
		assert.True(t, p.Builds.CompileBinaries)
	})
}

func TestComputeIncrementalPlan_SystemTestOnlyEditSchedulesCompileBinaries(t *testing.T) {
	p := computeIncrementalPlan(
		[]string{"/repo/tests/system/suite_test.go"},
		[]string{"github.com/pauldruce/agent-native-go/tests/system"},
		nil,
		"github.com/pauldruce/agent-native-go",
		[]shared.RuntimeBinary{{Name: "app", RelPath: "cmd/app", ImportPath: "github.com/pauldruce/agent-native-go/cmd/app"}},
		false,
	)
	assert.True(t, p.Builds.PostBuildLinux)
	assert.True(t, p.Builds.CompileBinaries, "post-build jobs depend on build-binaries uploading dist/ when CI=true")
	assert.Contains(t, p.RequiredChecks, "build-binaries")

	// Layout-agnostic system test package (e.g., e2e/) identified via Artifacts directive.
	pLayout := computeIncrementalPlan(
		[]string{"/repo/e2e/cli_test.go"},
		[]string{"example.com/mod/e2e"},
		[]shared.PackageInfo{{ImportPath: "example.com/mod/e2e", Artifacts: []string{"dist/cli"}}},
		"example.com/mod",
		[]shared.RuntimeBinary{{Name: "cli", RelPath: ".", ImportPath: "example.com/mod"}},
		false,
	)
	assert.True(t, pLayout.Builds.PostBuildLinux, "layout-agnostic artifact suite should schedule post-build-linux")
	assert.True(t, pLayout.Builds.CompileBinaries)
}

func TestComputePlan_EndToEndGitRepo(t *testing.T) {
	runGit := func(dir string, args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "git %v failed: %s", args, string(out))
	}

	tmp := t.TempDir()
	runGit(tmp, "init", "-b", "main")
	runGit(tmp, "config", "user.name", "Test")
	runGit(tmp, "config", "user.email", "test@example.com")

	require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/rootcli\n\ngo 1.26.0\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "main.go"), []byte("package main\nfunc main() {}\n"), 0644))
	require.NoError(t, os.MkdirAll(filepath.Join(tmp, "docs"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "docs/architecture.md"), []byte("# Architecture\n"), 0644))
	runGit(tmp, "add", ".")
	runGit(tmp, "commit", "-m", "initial")

	t.Chdir(tmp)

	// MW-14: Prose-only edit -> HasChanges: false, empty RequiredChecks.
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "docs/architecture.md"), []byte("# Architecture\nTypo fixed.\n"), 0644))
	pDoc, err := ComputePlan(PlanOptions{BaseRef: "HEAD"})
	require.NoError(t, err)
	assert.False(t, pDoc.HasChanges)
	assert.Empty(t, pDoc.RequiredChecks)

	// Adding .golangci.yml edit on a root "." package main module -> PreBuildLinux only, no CompileBinaries.
	require.NoError(t, os.WriteFile(filepath.Join(tmp, ".golangci.yml"), []byte("version: \"2\"\n"), 0644))
	pCfg, err := ComputePlan(PlanOptions{BaseRef: "HEAD"})
	require.NoError(t, err)
	assert.True(t, pCfg.HasChanges)
	assert.True(t, pCfg.Builds.PreBuildLinux)
	assert.False(t, pCfg.Builds.CompileBinaries)
	assert.Equal(t, []string{"pre-build-linux"}, pCfg.RequiredChecks)
}

func TestDetectOSSpecificNeeds(t *testing.T) {
	t.Run("PureGo_NoOSNeeds", func(t *testing.T) {
		darwin, windows := detectOSSpecificNeeds(
			[]string{"cmd/app/main.go", "internal/entities/types.go"},
		)
		assert.False(t, darwin)
		assert.False(t, windows)
	})

	t.Run("WindowsFile_TriggersWindows", func(t *testing.T) {
		darwin, windows := detectOSSpecificNeeds(
			[]string{"internal/adaptors/external/platform/display/formatter_windows.go"},
		)
		assert.False(t, darwin)
		assert.True(t, windows)
	})

	t.Run("FilesystemsPackage_TriggersBoth", func(t *testing.T) {
		darwin, windows := detectOSSpecificNeeds(
			[]string{"internal/adaptors/external/filesystems/storage/history/store.go"},
		)
		assert.True(t, darwin)
		assert.True(t, windows)
	})
}

func TestSplitChangedFiles(t *testing.T) {
	files := []string{
		"/repo/README.md",
		"/repo/docs/architecture.md",
		"/repo/.gitignore",
		"/repo/cmd/app/main.go",
		"/repo/go.mod",
		"/repo/go.sum",
		"/repo/mise.toml",
		"/repo/.golangci.yml",
	}
	codeFiles, configFiles := splitChangedFiles(files)

	assert.ElementsMatch(t, []string{
		"/repo/cmd/app/main.go",
		"/repo/go.mod",
		"/repo/go.sum",
	}, codeFiles)
	assert.ElementsMatch(t, []string{
		"/repo/mise.toml",
		"/repo/.golangci.yml",
	}, configFiles)

	// MW-14: prose-only doc changes return both slices empty -> HasChanges: false.
	proseCode, proseCfg := splitChangedFiles([]string{"/repo/docs/architecture.md", "/repo/AGENTS.md"})
	assert.Empty(t, proseCode)
	assert.Empty(t, proseCfg)
}

func TestNewCmd_JSONFalsePrintsHumanSummary(t *testing.T) {
	var out bytes.Buffer
	cmd := NewCmd()
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--all", "--json=false"})

	require.NoError(t, cmd.Execute())
	got := out.String()
	assert.Contains(t, got, "==> Plan Summary (FullRun: true)")
	assert.Contains(t, got, "Gatekeeper Required Checks:")
	assert.NotContains(t, got, `"is_full_run"`)
}

func TestComputeIncrementalPlan_RequiresDependencies(t *testing.T) {
	allPkgs := []shared.PackageInfo{
		{
			ImportPath: "github.com/pauldruce/agent-native-go/internal/adaptors/external/matlab",
			Requires:   []string{"matlab"},
		},
		{
			ImportPath: "github.com/pauldruce/agent-native-go/internal/adaptors/external/claudecode",
			Requires:   []string{"claude"},
		},
	}
	affectedPkgs := []string{
		"github.com/pauldruce/agent-native-go/internal/adaptors/external/matlab",
	}

	p := computeIncrementalPlan(nil, affectedPkgs, allPkgs, "github.com/pauldruce/agent-native-go", nil, false)
	require.Len(t, p.Dependencies, 1)
	assert.Equal(t, "matlab", p.Dependencies[0].ID)
	assert.Equal(t, "R2025b", p.Dependencies[0].Version)
	assert.Contains(t, p.Dependencies[0].Versions, "R2020b")
	assert.Contains(t, p.Dependencies[0].Versions, "R2025b")
	assert.Contains(t, p.RequiredChecks, "test-matlab")
	assert.NotContains(t, p.RequiredChecks, "test-claude")
}

