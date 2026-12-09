package main_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConventions_RootSubcommandsOnePerPackage(t *testing.T) {
	root := shared.FindModuleRoot()
	rootFile := filepath.Join(root, "internal/tools/ci/root.go")

	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, rootFile, nil, 0)
	require.NoError(t, err)

	imports := make(map[string]string) // alias/pkgName -> import path
	for _, imp := range f.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		name := filepath.Base(p)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		imports[name] = p
	}

	const ciPrefix = "github.com/pauldruce/agent-native-go/internal/tools/ci/"
	seenPkgs := make(map[string]bool)
	checked := 0

	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "AddCommand" {
			return true
		}
		for _, arg := range call.Args {
			subCall, ok := arg.(*ast.CallExpr)
			require.True(t, ok, "AddCommand arg in root.go must be <pkg>.NewCmd()")
			subSel, ok := subCall.Fun.(*ast.SelectorExpr)
			require.True(t, ok, "AddCommand arg in root.go must be <pkg>.NewCmd()")
			pkgIdent, ok := subSel.X.(*ast.Ident)
			require.True(t, ok, "AddCommand receiver in root.go must be a package identifier")

			assert.Equal(t, "NewCmd", subSel.Sel.Name,
				"subcommand %s.%s must export NewCmd() in its own package; fix: split into internal/tools/ci/<pkg>", pkgIdent.Name, subSel.Sel.Name)

			impPath := imports[pkgIdent.Name]
			assert.True(t, strings.HasPrefix(impPath, ciPrefix),
				"subcommand %s must live under %s (got %s)", pkgIdent.Name, ciPrefix, impPath)
			assert.False(t, seenPkgs[impPath],
				"package %s is registered more than once in root.go; fix: 1 package per top-level subcommand", impPath)
			seenPkgs[impPath] = true
			checked++
		}
		return true
	})

	assert.GreaterOrEqual(t, checked, 10, "expected to inspect all root subcommands in root.go")
}

func TestConventions_CISubpackagesHaveTests(t *testing.T) {
	ciDir := filepath.Join(shared.FindModuleRoot(), "internal/tools/ci")
	entries, err := os.ReadDir(ciDir)
	require.NoError(t, err)

	for _, e := range entries {
		if !e.IsDir() || e.Name() == "shared" || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		subDir := filepath.Join(ciDir, e.Name())
		files, err := os.ReadDir(subDir)
		require.NoError(t, err)

		hasTest := false
		for _, f := range files {
			if !f.IsDir() && strings.HasSuffix(f.Name(), "_test.go") {
				hasTest = true
				break
			}
		}
		assert.True(t, hasTest,
			"internal/tools/ci/%s has no co-located *_test.go file; fix: add %s_test.go inside internal/tools/ci/%s", e.Name(), e.Name(), e.Name())
	}
}

func TestConventions_SystemTestsMatchCmdBinaries(t *testing.T) {
	root := shared.FindModuleRoot()
	cmdEntries, err := os.ReadDir(filepath.Join(root, "cmd"))
	require.NoError(t, err)

	for _, e := range cmdEntries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		suiteDir := filepath.Join(root, "tests/system", e.Name())
		info, statErr := os.Stat(suiteDir)
		require.NoError(t, statErr,
			"cmd/%s is missing symmetric system test directory tests/system/%s; fix: place system tests under tests/system/%s/", e.Name(), e.Name(), e.Name())
		assert.True(t, info.IsDir())
	}
}
