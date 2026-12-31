package shared_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadGoModAndRelImportPath(t *testing.T) {
	tmp := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/my-app\n\ngo 1.26.0\n"), 0644))

	info, err := shared.ReadGoMod(tmp)
	require.NoError(t, err)
	assert.Equal(t, "example.com/my-app", info.ModulePath)

	assert.Equal(t, ".", shared.RelImportPath("example.com/my-app", "example.com/my-app"))
	assert.Equal(t, "cmd/app", shared.RelImportPath("example.com/my-app", "example.com/my-app/cmd/app"))
}

func TestLoadModulePackagesAST(t *testing.T) {
	root := shared.FindModuleRoot()
	start := time.Now()
	pkgs, err := shared.LoadModulePackagesAST(root)
	elapsed := time.Since(start)

	require.NoError(t, err)
	assert.NotEmpty(t, pkgs)
	t.Logf("Discovered and parsed %d packages via in-process AST in %s", len(pkgs), elapsed)

	found := make(map[string]shared.PackageInfo)
	for _, p := range pkgs {
		found[p.ImportPath] = p
	}

	assert.Contains(t, found, "github.com/pauldruce/agent-native-go/cmd/app")
	assert.True(t, found["github.com/pauldruce/agent-native-go/cmd/app"].HasWireInject)
	assert.Contains(t, found, "github.com/pauldruce/agent-native-go/cmd/worker")
	assert.Contains(t, found, "github.com/pauldruce/agent-native-go/internal/adaptors/calculator/vibe")
	assert.Contains(t, found, "github.com/pauldruce/agent-native-go/internal/entities")

	sysPkg := found["github.com/pauldruce/agent-native-go/tests/system/app"]
	assert.Contains(t, sysPkg.TestImports, "github.com/pauldruce/agent-native-go/cmd/app")
	assert.Contains(t, sysPkg.Artifacts, "dist/app")

	workerSysPkg := found["github.com/pauldruce/agent-native-go/tests/system/worker"]
	assert.Contains(t, workerSysPkg.TestImports, "github.com/pauldruce/agent-native-go/cmd/worker")
	assert.Contains(t, workerSysPkg.Artifacts, "dist/worker")
}

func TestLoadModulePackagesForTargets_BuildTagsAndWireInject(t *testing.T) {
	tmp := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/testmod\n\ngo 1.26.0\n"), 0644))

	appDir := filepath.Join(tmp, "cmd", "app")
	winDir := filepath.Join(tmp, "internal", "plat")
	cgoDir := filepath.Join(tmp, "internal", "cgopkg")
	testOnlyDir := filepath.Join(tmp, "tests", "system")
	ignoredDir := filepath.Join(tmp, "testdata", "sample")
	underscoreDir := filepath.Join(tmp, "_scratch")

	for _, d := range []string{appDir, winDir, cgoDir, testOnlyDir, ignoredDir, underscoreDir} {
		require.NoError(t, os.MkdirAll(d, 0755))
	}

	require.NoError(t, os.WriteFile(filepath.Join(appDir, "main.go"), []byte("package main\nfunc main() {}\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(appDir, "wire.go"), []byte("//go:build wireinject && linux\n\npackage main\nimport \"example.com/testmod/internal/plat\"\nfunc initApp() {}\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(appDir, "main_test.go"), []byte("package main_test\nimport \"testing\"\nfunc TestApp(t *testing.T) {}\n"), 0644))

	require.NoError(t, os.WriteFile(filepath.Join(winDir, "win.go"), []byte("//go:build windows\n\npackage plat\nimport \"os/exec\"\nvar _ = exec.ErrNotFound\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(winDir, "posix.go"), []byte("//go:build unix\n\npackage plat\nfunc Name() string { return \"unix\" }\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(cgoDir, "cgo.go"), []byte("//go:build cgo\n\npackage cgopkg\nfunc OnlyCgo() {}\n"), 0644))

	testFile := "// +ci:depends_on example.com/testmod/cmd/app\n// +ci:artifact dist/app\npackage system_test\nimport \"testing\"\nfunc TestDummy(t *testing.T) {}\n"
	require.NoError(t, os.WriteFile(filepath.Join(testOnlyDir, "suite_test.go"), []byte(testFile), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(ignoredDir, "main.go"), []byte("package main\nfunc main() {}\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(underscoreDir, "main.go"), []byte("package main\nfunc main() {}\n"), 0644))

	// Target-filtered loading excludes wire.go imports and Cgo-only files, includes windows + unix files,
	// prefers non-_test.go PackageName ("main" rather than "main_test"), and skips testdata/underscore dirs.
	pkgs, err := shared.LoadModulePackagesForTargets(tmp, shared.DefaultBuildTargets)
	require.NoError(t, err)

	byRel := make(map[string]shared.PackageInfo)
	for _, p := range pkgs {
		byRel[shared.RelImportPath("example.com/testmod", p.ImportPath)] = p
	}

	assert.Contains(t, byRel, "cmd/app")
	assert.Contains(t, byRel, "internal/plat")
	assert.Contains(t, byRel, "tests/system")
	assert.NotContains(t, byRel, "internal/cgopkg", "CgoEnabled: false should exclude //go:build cgo packages")
	assert.NotContains(t, byRel, "testdata/sample")
	assert.NotContains(t, byRel, "_scratch")

	assert.Equal(t, "main", byRel["cmd/app"].PackageName)
	assert.True(t, byRel["cmd/app"].HasWireInject)
	assert.Equal(t, []string{"main.go"}, byRel["cmd/app"].GoFiles)
	assert.Empty(t, byRel["cmd/app"].Imports, "wireinject file imports must be excluded under !wireinject targets")
	assert.Contains(t, byRel["cmd/app"].TestFiles, "main_test.go")

	mainsFromPkgs, err := shared.RuntimeMainsFromPackages("example.com/testmod", pkgs)
	require.NoError(t, err)
	require.Len(t, mainsFromPkgs, 1)
	assert.Equal(t, "app", mainsFromPkgs[0].Name)
	assert.Empty(t, shared.ToolingMainsFromPackages("example.com/testmod", pkgs))

	assert.Contains(t, byRel["internal/plat"].Imports, "os/exec")
	assert.Equal(t, "system_test", byRel["tests/system"].PackageName)
	assert.Contains(t, byRel["tests/system"].TestImports, "example.com/testmod/cmd/app")
	assert.Contains(t, byRel["tests/system"].Artifacts, "dist/app")

	// Unfiltered loading (targets == nil) includes wire.go imports and cgo files for affected analysis.
	unfiltered, err := shared.LoadModulePackagesAST(tmp)
	require.NoError(t, err)
	unfilteredByRel := make(map[string]shared.PackageInfo)
	for _, p := range unfiltered {
		unfilteredByRel[shared.RelImportPath("example.com/testmod", p.ImportPath)] = p
	}
	assert.Contains(t, unfilteredByRel["cmd/app"].Imports, "example.com/testmod/internal/plat")
	assert.Contains(t, unfilteredByRel, "internal/cgopkg")
}

func TestDiscoverBinariesAndWirePackages(t *testing.T) {
	t.Run("LiveRepo", func(t *testing.T) {
		root := shared.FindModuleRoot()

		runtimeBins, err := shared.DiscoverRuntimeMains(root)
		require.NoError(t, err)
		names := make([]string, 0, len(runtimeBins))
		for _, b := range runtimeBins {
			names = append(names, b.Name+":"+b.RelPath)
		}
		assert.Equal(t, []string{"app:cmd/app", "worker:cmd/worker"}, names)

		wirePkgs, err := shared.DiscoverWirePackages(root)
		require.NoError(t, err)
		assert.Equal(t, []string{"cmd/app"}, wirePkgs)
	})

	t.Run("RootMainNamedFromGoModAndExcludesNonRuntime", func(t *testing.T) {
		tmp := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module github.com/acme/my-cli\n\ngo 1.26.0\n"), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "main.go"), []byte("package main\nfunc main() {}\n"), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "wire.go"), []byte("//go:build wireinject\n\npackage main\n"), 0644))

		for _, ignored := range []string{"examples/demo", "scripts/gen", "tools/helper", "internal/tools/ci", "tests/e2e", "hack/check", "benchmarks/bench"} {
			dir := filepath.Join(tmp, filepath.FromSlash(ignored))
			require.NoError(t, os.MkdirAll(dir, 0755))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main() {}\n"), 0644))
		}

		bins, err := shared.DiscoverRuntimeMains(tmp)
		require.NoError(t, err)
		require.Len(t, bins, 1)
		assert.Equal(t, "my-cli", bins[0].Name)
		assert.Equal(t, ".", bins[0].RelPath)
		assert.Equal(t, "github.com/acme/my-cli", bins[0].ImportPath)

		wirePkgs, err := shared.DiscoverWirePackages(tmp)
		require.NoError(t, err)
		assert.Equal(t, []string{"."}, wirePkgs)
	})

	t.Run("DuplicateBinaryBasenamesError", func(t *testing.T) {
		tmp := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/dup\n\ngo 1.26.0\n"), 0644))
		for _, dir := range []string{"cmd/api", "apps/api"} {
			p := filepath.Join(tmp, filepath.FromSlash(dir))
			require.NoError(t, os.MkdirAll(p, 0755))
			require.NoError(t, os.WriteFile(filepath.Join(p, "main.go"), []byte("package main\nfunc main() {}\n"), 0644))
		}
		_, err := shared.DiscoverRuntimeMains(tmp)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate", "got error: %v", err)
	})

	t.Run("LibraryOnlyModuleReturnsEmpty", func(t *testing.T) {
		tmp := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/lib\n\ngo 1.26.0\n"), 0644))
		pkgDir := filepath.Join(tmp, "pkg", "calc")
		require.NoError(t, os.MkdirAll(pkgDir, 0755))
		require.NoError(t, os.WriteFile(filepath.Join(pkgDir, "calc.go"), []byte("package calc\nfunc Add(a, b int) int { return a + b }\n"), 0644))

		bins, err := shared.DiscoverRuntimeMains(tmp)
		require.NoError(t, err)
		assert.Empty(t, bins)
	})
}

func TestParseCIRequires(t *testing.T) {
	tmp := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/deps\n\ngo 1.26.0\n"), 0644))
	pkgDir := filepath.Join(tmp, "internal", "adaptors", "matlab")
	require.NoError(t, os.MkdirAll(pkgDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(pkgDir, "client_test.go"), []byte("// +ci:requires matlab\npackage matlab_test\n"), 0644))

	pkgs, err := shared.LoadModulePackagesAST(tmp)
	require.NoError(t, err)
	require.Len(t, pkgs, 1)
	assert.Equal(t, []string{"matlab"}, pkgs[0].Requires)
}

