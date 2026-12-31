package shared

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/build"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/mod/modfile"
)

var nonRuntimeDirPrefixes = []string{
	"internal",
	"tests",
	"test",
	"e2e",
	"examples",
	"scripts",
	"tools",
	"hack",
	"benchmarks",
}

// FindModuleRoot resolves the repository root using git, falling back to ".".
func FindModuleRoot() string {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	if out, err := cmd.Output(); err == nil {
		if root := strings.TrimSpace(string(out)); root != "" {
			return root
		}
	}
	return "."
}

// ReadGoMod parses the module path from root/go.mod.
func ReadGoMod(root string) (GoModInfo, error) {
	goModPath := filepath.Join(root, "go.mod")
	data, err := os.ReadFile(goModPath)
	if err != nil {
		return GoModInfo{}, fmt.Errorf("failed to read go.mod: %w", err)
	}
	f, err := modfile.ParseLax("go.mod", data, nil)
	if err != nil {
		return GoModInfo{}, fmt.Errorf("failed to parse go.mod: %w", err)
	}
	if f.Module == nil || f.Module.Mod.Path == "" {
		return GoModInfo{}, fmt.Errorf("unable to determine module path from go.mod")
	}
	return GoModInfo{
		ModulePath: f.Module.Mod.Path,
	}, nil
}

// RelImportPath normalizes an import path relative to modPath, mapping modPath itself to ".".
func RelImportPath(modPath, importPath string) string {
	if importPath == modPath {
		return "."
	}
	return strings.TrimPrefix(importPath, modPath+"/")
}

// LoadModulePackagesAST scans all Go source files within rootDir unfiltered.
func LoadModulePackagesAST(rootDir string) ([]PackageInfo, error) {
	return LoadModulePackagesForTargets(rootDir, nil)
}

// LoadModulePackagesForTargets walks rootDir and loads Go packages via in-process AST parsing.
// When targets is non-nil, only files matching at least one target build.Context (with
// CgoEnabled: false and default !wireinject tags) are loaded; HasWireInject is recorded before filtering.
func LoadModulePackagesForTargets(rootDir string, targets []TargetOSArch) ([]PackageInfo, error) {
	modInfo, err := ReadGoMod(rootDir)
	if err != nil {
		return nil, err
	}

	var contexts []build.Context
	for _, t := range targets {
		ctx := build.Default
		ctx.GOOS = t.OS
		ctx.GOARCH = t.Arch
		ctx.CgoEnabled = false
		contexts = append(contexts, ctx)
	}

	fset := token.NewFileSet()
	var packages []PackageInfo

	err = filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil //nolint:nilerr // skip unreadable paths during package discovery
		}
		if !d.IsDir() {
			return nil
		}

		name := d.Name()
		if path != rootDir && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" || name == "dist" || name == "vendor") {
			return filepath.SkipDir
		}

		pkgInfo, ok, parseDirErr := parsePackageDir(rootDir, path, modInfo.ModulePath, targets, contexts, fset)
		if parseDirErr != nil {
			return parseDirErr
		}
		if ok {
			packages = append(packages, pkgInfo)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(packages, func(i, j int) bool {
		return packages[i].ImportPath < packages[j].ImportPath
	})
	return packages, nil
}

func parsePackageDir(
	rootDir, path, modPath string,
	targets []TargetOSArch,
	contexts []build.Context,
	fset *token.FileSet,
) (PackageInfo, bool, error) {
	matchedFiles, hasWireInject, ok := matchDirGoFiles(path, targets, contexts)
	if !ok {
		return PackageInfo{}, false, nil
	}

	relDir, err := filepath.Rel(rootDir, path)
	if err != nil {
		return PackageInfo{}, false, err
	}
	relDir = filepath.ToSlash(relDir)
	importPath := modPath
	if relDir != "." {
		importPath = modPath + "/" + relDir
	}

	pkgName, goFiles, prodImports, testImports, testFiles, artifacts, requires := parseMatchedFiles(fset, path, matchedFiles)
	if pkgName == "" {
		return PackageInfo{}, false, nil
	}

	absDir, err := filepath.Abs(path)
	if err != nil {
		return PackageInfo{}, false, err
	}
	return PackageInfo{
		ImportPath:    importPath,
		Dir:           absDir,
		PackageName:   pkgName,
		GoFiles:       goFiles,
		Imports:       prodImports,
		TestImports:   testImports,
		TestFiles:     testFiles,
		Artifacts:     artifacts,
		Requires:      requires,
		HasWireInject: hasWireInject,
	}, true, nil
}

func matchDirGoFiles(path string, targets []TargetOSArch, contexts []build.Context) ([]string, bool, bool) {
	entries, readErr := os.ReadDir(path)
	if readErr != nil {
		return nil, false, false
	}

	hasWireInject := false
	var matchedFiles []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		fname := entry.Name()
		if fileHasWireInject(filepath.Join(path, fname)) {
			hasWireInject = true
		}
		if targets == nil {
			matchedFiles = append(matchedFiles, fname)
			continue
		}
		for i := range contexts {
			ok, matchErr := contexts[i].MatchFile(path, fname)
			if matchErr == nil && ok {
				matchedFiles = append(matchedFiles, fname)
				break
			}
		}
	}
	return matchedFiles, hasWireInject, len(matchedFiles) > 0
}

func parseMatchedFiles(fset *token.FileSet, path string, matchedFiles []string) (pkgName string, goFiles, prodImports, testImports, testFiles, artifacts, requires []string) {
	var nonTestPkgName string
	var testPkgName string
	goFilesMap := make(map[string]bool)
	prodImportsMap := make(map[string]bool)
	testImportsMap := make(map[string]bool)
	artifactsMap := make(map[string]bool)
	requiresMap := make(map[string]bool)
	testFilesMap := make(map[string]bool)

	for _, fname := range matchedFiles {
		astFile, parseErr := parser.ParseFile(fset, filepath.Join(path, fname), nil, parser.ImportsOnly|parser.ParseComments)
		if parseErr != nil {
			continue
		}

		isTest := strings.HasSuffix(fname, "_test.go")
		if isTest {
			testFilesMap[fname] = true
			if testPkgName == "" && astFile.Name != nil {
				testPkgName = astFile.Name.Name
			}
		} else {
			goFilesMap[fname] = true
			if nonTestPkgName == "" && astFile.Name != nil {
				nonTestPkgName = astFile.Name.Name
			}
		}

		for _, imp := range astFile.Imports {
			rawPath := strings.Trim(imp.Path.Value, `"`)
			if isTest {
				testImportsMap[rawPath] = true
			} else {
				prodImportsMap[rawPath] = true
			}
		}

		dependsOn, fileArtifacts := ParseCIDirectives(astFile)
		for _, target := range dependsOn {
			testImportsMap[target] = true
		}
		for _, artifact := range fileArtifacts {
			artifactsMap[artifact] = true
		}
		for _, req := range ParseCIRequires(astFile) {
			requiresMap[req] = true
		}
	}

	pkgName = nonTestPkgName
	if pkgName == "" {
		pkgName = testPkgName
	}
	return pkgName, sortedKeys(goFilesMap), sortedKeys(prodImportsMap), sortedKeys(testImportsMap), sortedKeys(testFilesMap), sortedKeys(artifactsMap), sortedKeys(requiresMap)
}

// DiscoverRuntimeMains finds runtime `package main` binaries outside non-runtime directories.
func DiscoverRuntimeMains(rootDir string) ([]RuntimeBinary, error) {
	modInfo, err := ReadGoMod(rootDir)
	if err != nil {
		return nil, err
	}
	pkgs, err := LoadModulePackagesForTargets(rootDir, DefaultBuildTargets)
	if err != nil {
		return nil, err
	}
	return RuntimeMainsFromPackages(modInfo.ModulePath, pkgs)
}

// RuntimeMainsFromPackages extracts runtime `package main` binaries from preloaded target packages.
func RuntimeMainsFromPackages(modPath string, pkgs []PackageInfo) ([]RuntimeBinary, error) {
	var bins []RuntimeBinary
	seenNames := make(map[string]string)

	for _, p := range pkgs {
		if p.PackageName != "main" {
			continue
		}
		rel := RelImportPath(modPath, p.ImportPath)
		if IsNonRuntimeRelPath(rel) {
			continue
		}
		binName := filepath.Base(rel)
		if rel == "." {
			binName = filepath.Base(modPath)
		}
		if prev, exists := seenNames[binName]; exists {
			return nil, fmt.Errorf("duplicate binary output basename %q produced by both %q and %q", binName, prev, rel)
		}
		seenNames[binName] = rel
		bins = append(bins, RuntimeBinary{
			Name:       binName,
			RelPath:    rel,
			ImportPath: p.ImportPath,
		})
	}

	sort.Slice(bins, func(i, j int) bool {
		if bins[i].Name != bins[j].Name {
			return bins[i].Name < bins[j].Name
		}
		return bins[i].RelPath < bins[j].RelPath
	})
	return bins, nil
}

// ToolingMainsFromPackages extracts `package main` paths under internal/tools/... from preloaded packages.
func ToolingMainsFromPackages(modPath string, pkgs []PackageInfo) []string {
	var mains []string
	for _, p := range pkgs {
		if p.PackageName != "main" {
			continue
		}
		rel := RelImportPath(modPath, p.ImportPath)
		if rel == "internal/tools" || strings.HasPrefix(rel, "internal/tools/") {
			mains = append(mains, rel)
		}
	}
	sort.Strings(mains)
	return mains
}

// DiscoverWirePackages returns module-relative paths of packages containing //go:build wireinject files.
func DiscoverWirePackages(rootDir string) ([]string, error) {
	modInfo, err := ReadGoMod(rootDir)
	if err != nil {
		return nil, err
	}
	pkgs, err := LoadModulePackagesForTargets(rootDir, DefaultBuildTargets)
	if err != nil {
		return nil, err
	}

	var wirePkgs []string
	for _, p := range pkgs {
		if p.HasWireInject {
			wirePkgs = append(wirePkgs, RelImportPath(modInfo.ModulePath, p.ImportPath))
		}
	}
	sort.Strings(wirePkgs)
	return wirePkgs, nil
}

// IsNonRuntimeRelPath reports whether rel lies inside a non-runtime support directory.
func IsNonRuntimeRelPath(rel string) bool {
	for _, prefix := range nonRuntimeDirPrefixes {
		if rel == prefix || strings.HasPrefix(rel, prefix+"/") {
			return true
		}
	}
	return false
}

// ParseCIDirectives extracts +ci:depends_on and +ci:artifact directive values from an AST file's comments.
func ParseCIDirectives(f *ast.File) (dependsOn, artifacts []string) {
	if f == nil {
		return nil, nil
	}
	for _, commentGroup := range f.Comments {
		for _, comment := range commentGroup.List {
			text := strings.TrimSpace(strings.TrimPrefix(comment.Text, "//"))
			text = strings.TrimSpace(strings.TrimPrefix(text, "/*"))
			text = strings.TrimSpace(strings.TrimSuffix(text, "*/"))
			for line := range strings.SplitSeq(text, "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "+ci:depends_on ") || strings.HasPrefix(line, "ci:depends_on ") {
					target := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "+ci:depends_on "), "ci:depends_on "))
					if target != "" {
						dependsOn = append(dependsOn, target)
					}
				} else if strings.HasPrefix(line, "+ci:artifact ") || strings.HasPrefix(line, "ci:artifact ") {
					artifact := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "+ci:artifact "), "ci:artifact "))
					if artifact != "" {
						artifacts = append(artifacts, artifact)
					}
				}
			}
		}
	}
	return dependsOn, artifacts
}

// ParseCIRequires extracts +ci:requires directive values from an AST file's comments.
func ParseCIRequires(f *ast.File) []string {
	if f == nil {
		return nil
	}
	var requires []string
	for _, commentGroup := range f.Comments {
		for _, comment := range commentGroup.List {
			text := strings.TrimSpace(strings.TrimPrefix(comment.Text, "//"))
			text = strings.TrimSpace(strings.TrimPrefix(text, "/*"))
			text = strings.TrimSpace(strings.TrimSuffix(text, "*/"))
			for line := range strings.SplitSeq(text, "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "+ci:requires ") || strings.HasPrefix(line, "ci:requires ") {
					req := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "+ci:requires "), "ci:requires "))
					if req != "" {
						requires = append(requires, req)
					}
				}
			}
		}
	}
	return requires
}

// IsCodeOrArtifactFile reports whether path is a Go source, module manifest, or dist artifact file.
func IsCodeOrArtifactFile(path string) bool {
	clean := filepath.ToSlash(path)
	base := filepath.Base(clean)
	return strings.HasSuffix(clean, ".go") ||
		base == "go.mod" ||
		base == "go.sum" ||
		strings.Contains(clean, "/dist/") ||
		strings.HasPrefix(clean, "dist/")
}

// IsSystemTestPackage reports whether a module-relative package path is a system test suite.
func IsSystemTestPackage(rel string, artifacts []string) bool {
	return rel == "tests/system" || strings.HasPrefix(rel, "tests/system/") || len(artifacts) > 0
}

func fileHasWireInject(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		trimmed := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(trimmed, "package ") {
			break
		}
		if constraint.IsGoBuild(trimmed) || constraint.IsPlusBuild(trimmed) {
			expr, err := constraint.Parse(trimmed)
			if err != nil {
				continue
			}
			for _, t := range DefaultBuildTargets {
				evalFor := func(withWire bool) bool {
					return expr.Eval(func(tag string) bool {
						switch tag {
						case "wireinject":
							return withWire
						case t.OS, t.Arch:
							return true
						case "unix":
							return t.OS == "linux" || t.OS == "darwin"
						default:
							return false
						}
					})
				}
				if evalFor(true) && !evalFor(false) {
					return true
				}
			}
		}
	}
	return false
}

func sortedKeys(m map[string]bool) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
