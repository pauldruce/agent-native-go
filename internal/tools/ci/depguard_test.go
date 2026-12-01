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

func resolveGolangciLint(t *testing.T, repoRoot string) string {
	t.Helper()
	whichCmd := exec.Command("mise", "which", "golangci-lint")
	whichCmd.Dir = repoRoot
	if out, err := whichCmd.Output(); err == nil {
		if glintBin := strings.TrimSpace(string(out)); glintBin != "" {
			return glintBin
		}
	}
	resolved, err := exec.LookPath("golangci-lint")
	if err != nil {
		t.Skip("golangci-lint not installed on PATH; skipping MW-05 depguard test")
	}
	return resolved
}

func setupDepguardModule(t *testing.T, repoRoot, modName string) string {
	t.Helper()

	cfgBytes, err := os.ReadFile(filepath.Join(repoRoot, ".golangci.yml"))
	require.NoError(t, err)

	tmp := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module "+modName+"\n\ngo 1.26.0\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(tmp, ".golangci.yml"), cfgBytes, 0644))

	stubs := map[string]string{
		"pkg/sdk/sdk.go":                                 "package sdk\nfunc OK() {}\n",
		"cmd/app/main.go":                                "package main\nfunc main() {}\n",
		"cmd/exportedcmd/lib.go":                         "package exportedcmd\nfunc Exported() {}\n",
		"internal/entities/types.go":                     "package entities\ntype E struct{}\n",
		"internal/usecases/app/app.go":                   "package app\nfunc Run() {}\n",
		"internal/dependencies/deps.go":                  "package dependencies\nfunc Resolve() {}\n",
		"internal/adaptors/calculator/calc.go":           "package calculator\nfunc Calc() {}\n",
		"internal/adaptors/calculator/basic/basic.go":    "package basic\nfunc Add(a, b int) int { return a + b }\n",
		"internal/adaptors/calculator/scientific/sci.go": "package scientific\nfunc Pow(a, b int) int { return a }\n",
		"internal/adaptors/calculator/matlab/matlab.go":  "package matlab\nfunc Eval() {}\n",
		"internal/adaptors/calculator/vibe/vibe.go":      "package vibe\nfunc Prompt() {}\n",
		"internal/adaptors/updater/upd.go":               "package updater\nfunc Update() {}\n",
		"internal/adaptors/updater/verifier/verifier.go": "package verifier\nfunc Verify() {}\n",
		"internal/adaptors/updater/filesystem/fs.go":     "package filesystem\nfunc Apply() {}\n",
		"internal/adaptors/external/matlab/client.go":    "package matlab\nfunc Call() {}\n",
		"internal/testutil/helper.go":                    "package testutil\nfunc Help() {}\n",
		"internal/tools/ci/shared/shared.go":             "package shared\nfunc Util() {}\n",
	}

	for rel, src := range stubs {
		p := filepath.Join(tmp, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0755))
		require.NoError(t, os.WriteFile(p, []byte(src), 0644))
	}
	return tmp
}

func runDepguard(glintBin, dir string) (string, error) {
	cmd := exec.Command(glintBin, "run", "--allow-parallel-runners", "--enable-only=depguard", "--no-config=false", "./...")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestDepguardRules_MW05(t *testing.T) {
	repoRoot := shared.FindModuleRoot()
	glintBin := resolveGolangciLint(t, repoRoot)
	cleanDir := setupDepguardModule(t, repoRoot, "github.com/pauldruce/agent-native-go")
	out, err := runDepguard(glintBin, cleanDir)
	require.NoError(t, err, "clean stub module must pass depguard; got:\n%s", out)

	cases := []struct {
		name      string
		relFile   string
		content   string
		wantFail  bool
		wantSubst string
	}{
		{
			name:      "PkgCannotImportInternal",
			relFile:   "pkg/sdk/bad.go",
			content:   "package sdk\nimport \"github.com/pauldruce/agent-native-go/internal/entities\"\nvar _ = entities.E{}\n",
			wantFail:  true,
			wantSubst: "guard-pkg-public",
		},
		{
			name:      "CmdCannotImportTools",
			relFile:   "cmd/app/bad.go",
			content:   "package main\nimport \"github.com/pauldruce/agent-native-go/internal/tools/ci/shared\"\nfunc badTool() { shared.Util() }\n",
			wantFail:  true,
			wantSubst: "guard-tools-isolated",
		},
		{
			name:      "CmdProdCannotImportTestutil",
			relFile:   "cmd/app/badtestutil.go",
			content:   "package main\nimport \"github.com/pauldruce/agent-native-go/internal/testutil\"\nfunc f() { testutil.Help() }\n",
			wantFail:  true,
			wantSubst: "guard-prod-no-test-helpers",
		},
		{
			name:      "InternalProdCatchallDeniesTestutil",
			relFile:   "internal/dependencies/bad.go",
			content:   "package dependencies\nimport \"github.com/pauldruce/agent-native-go/internal/testutil\"\nfunc f() { testutil.Help() }\n",
			wantFail:  true,
			wantSubst: "guard-prod-no-test-helpers",
		},
		{
			name:      "EntitiesCannotImportUsecasesInProdOrTest",
			relFile:   "internal/entities/bad_test.go",
			content:   "package entities\nimport \"testing\"\nimport \"github.com/pauldruce/agent-native-go/internal/usecases/app\"\nfunc TestBad(t *testing.T) { app.Run() }\n",
			wantFail:  true,
			wantSubst: "test-entities",
		},
		{
			name:      "UsecasesProdCannotImportAdaptor_MW05",
			relFile:   "internal/usecases/app/bad.go",
			content:   "package app\nimport \"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/basic\"\nfunc f() { _ = basic.Add(1, 2) }\n",
			wantFail:  true,
			wantSubst: "layer-usecases",
		},
		{
			name:     "UsecasesTestCanImportTestutil",
			relFile:  "internal/usecases/app/ok_test.go",
			content:  "package app\nimport \"testing\"\nimport \"github.com/pauldruce/agent-native-go/internal/testutil\"\nfunc TestOK(t *testing.T) { testutil.Help() }\n",
			wantFail: false,
		},
		{
			name:      "AdaptorCannotImportSiblingAdaptor",
			relFile:   "internal/adaptors/calculator/bad.go",
			content:   "package calculator\nimport \"github.com/pauldruce/agent-native-go/internal/adaptors/external/matlab\"\nfunc f() { matlab.Call() }\n",
			wantFail:  true,
			wantSubst: "layer-adaptor-calculator",
		},
		{
			name:      "LeafBasicCannotImportVibe",
			relFile:   "internal/adaptors/calculator/basic/bad.go",
			content:   "package basic\nimport \"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/vibe\"\nfunc f() { vibe.Prompt() }\n",
			wantFail:  true,
			wantSubst: "leaf-basic",
		},
		{
			name:      "LeafVerifierCannotImportFilesystem",
			relFile:   "internal/adaptors/updater/verifier/bad.go",
			content:   "package verifier\nimport \"github.com/pauldruce/agent-native-go/internal/adaptors/updater/filesystem\"\nfunc f() { filesystem.Apply() }\n",
			wantFail:  true,
			wantSubst: "leaf-verifier",
		},
		{
			name:      "UnregisteredInternalSubtreeDenied",
			relFile:   "internal/rogue/rogue.go",
			content:   "package rogue\nimport \"fmt\"\nfunc F() { _ = fmt.Sprint(1) }\n",
			wantFail:  true,
			wantSubst: "guard-unregistered-internal",
		},
		{
			name:      "RecreatedCentralMocksSubtreeDenied",
			relFile:   "internal/mocks/rogue.go",
			content:   "package mocks\nimport \"fmt\"\nfunc F() { _ = fmt.Sprint(1) }\n",
			wantFail:  true,
			wantSubst: "guard-unregistered-internal",
		},
		{
			name:      "UnregisteredAdaptorsSubtreeDenied",
			relFile:   "internal/adaptors/rogue/rogue.go",
			content:   "package rogue\nimport \"fmt\"\nfunc F() { _ = fmt.Sprint(1) }\n",
			wantFail:  true,
			wantSubst: "guard-unregistered-adaptors",
		},
		{
			name:      "UnapprovedExternalSDKBlockedInUsecases",
			relFile:   "internal/usecases/app/extbad.go",
			content:   "package app\nimport _ \"github.com/google/uuid\"\n",
			wantFail:  true,
			wantSubst: "layer-usecases",
		},
		{
			name:      "CalculatorCannotImportDependencies",
			relFile:   "internal/adaptors/calculator/baddeps.go",
			content:   "package calculator\nimport \"github.com/pauldruce/agent-native-go/internal/dependencies\"\nfunc f() { dependencies.Resolve() }\n",
			wantFail:  true,
			wantSubst: "layer-adaptor-calculator",
		},
		{
			name:      "UpdaterCannotImportCalculator",
			relFile:   "internal/adaptors/updater/badcalc.go",
			content:   "package updater\nimport \"github.com/pauldruce/agent-native-go/internal/adaptors/calculator\"\nfunc f() { calculator.Calc() }\n",
			wantFail:  true,
			wantSubst: "layer-adaptor-updater",
		},
		{
			name:      "ExternalCannotImportUpdater",
			relFile:   "internal/adaptors/external/matlab/badupd.go",
			content:   "package matlab\nimport \"github.com/pauldruce/agent-native-go/internal/adaptors/updater\"\nfunc f() { updater.Update() }\n",
			wantFail:  true,
			wantSubst: "layer-adaptor-external",
		},
		{
			name:      "UpdaterTestCannotImportDependencies",
			relFile:   "internal/adaptors/updater/baddeps_test.go",
			content:   "package updater\nimport \"testing\"\nimport \"github.com/pauldruce/agent-native-go/internal/dependencies\"\nfunc TestBad(t *testing.T) { dependencies.Resolve() }\n",
			wantFail:  true,
			wantSubst: "test-adaptor-updater",
		},
		{
			name:      "PkgCannotImportCmd",
			relFile:   "pkg/sdk/badcmd.go",
			content:   "package sdk\nimport \"github.com/pauldruce/agent-native-go/cmd/exportedcmd\"\nfunc f() { exportedcmd.Exported() }\n",
			wantFail:  true,
			wantSubst: "guard-pkg-public",
		},
		{
			name:      "RootGoFileCannotImportTools",
			relFile:   "root_bad.go",
			content:   "package rootpkg\nimport \"github.com/pauldruce/agent-native-go/internal/tools/ci/shared\"\nfunc f() { shared.Util() }\n",
			wantFail:  true,
			wantSubst: "guard-tools-isolated",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := setupDepguardModule(t, repoRoot, "github.com/pauldruce/agent-native-go")
			p := filepath.Join(dir, filepath.FromSlash(tc.relFile))
			require.NoError(t, os.MkdirAll(filepath.Dir(p), 0755))
			require.NoError(t, os.WriteFile(p, []byte(tc.content), 0644))

			gotOut, err := runDepguard(glintBin, dir)
			if tc.wantFail {
				require.Error(t, err, "expected depguard failure for %s", tc.name)
				assert.Contains(t, gotOut, tc.wantSubst, "expected %q in output:\n%s", tc.wantSubst, gotOut)
			} else {
				require.NoError(t, err, "expected depguard pass for %s; got:\n%s", tc.name, gotOut)
			}
		})
	}

	t.Run("ModuleRenameBreaksStrictInternalAllowLists", func(t *testing.T) {
		dir := setupDepguardModule(t, repoRoot, "example.com/renamed")
		p := filepath.Join(dir, "internal/usecases/app/rename_probe.go")
		require.NoError(t, os.WriteFile(p, []byte("package app\nimport \"example.com/renamed/internal/entities\"\nvar _ = entities.E{}\n"), 0644))

		gotOut, err := runDepguard(glintBin, dir)
		require.Error(t, err, "module rename must fail strict .golangci.yml allow-lists")
		assert.Contains(t, gotOut, "layer-usecases")
	})
}
