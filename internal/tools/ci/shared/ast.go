package shared

import (
	"fmt"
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

// ReadGoMod parses module path and Go toolchain version from root/go.mod.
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
	goVer := ""
	if f.Go != nil {
		goVer = f.Go.Version
	}
	return GoModInfo{
		ModulePath: f.Module.Mod.Path,
		GoVersion:  goVer,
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

		entries, readErr := os.ReadDir(path)
		if readErr != nil {
			return nil //nolint:nilerr // skip unreadable directories during package discovery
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

		if len(matchedFiles) == 0 {
			return nil
		}

		relDir, _ := filepath.Rel(rootDir, path)
		relDir = filepath.ToSlash(relDir)
		importPath := modInfo.ModulePath
		if relDir != "." {
			importPath = modInfo.ModulePath + "/" + relDir
		}

		var nonTestPkgName string
		var testPkgName string
		goFilesMap := make(map[string]bool)
		prodImportsMap := make(map[string]bool)
		testImportsMap := make(map[string]bool)
		artifactsMap := make(map[string]bool)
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

			for _, commentGroup := range astFile.Comments {
				for _, comment := range commentGroup.List {
					text := strings.TrimSpace(strings.TrimPrefix(comment.Text, "//"))
					text = strings.TrimSpace(strings.TrimPrefix(text, "/*"))
					text = strings.TrimSpace(strings.TrimSuffix(text, "*/"))
					for line := range strings.SplitSeq(text, "\n") {
						line = strings.TrimSpace(line)
						if strings.HasPrefix(line, "+ci:depends_on ") || strings.HasPrefix(line, "ci:depends_on ") {
							target := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "+ci:depends_on "), "ci:depends_on "))
							if target != "" {
								testImportsMap[target] = true
							}
						} else if strings.HasPrefix(line, "+ci:artifact ") || strings.HasPrefix(line, "ci:artifact ") {
							artifact := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "+ci:artifact "), "ci:artifact "))
							if artifact != "" {
								artifactsMap[artifact] = true
							}
						}
					}
				}
			}
		}

		pkgName := nonTestPkgName
		if pkgName == "" {
			pkgName = testPkgName
		}
		if pkgName == "" {
			return nil
		}

		absDir, _ := filepath.Abs(path)
		packages = append(packages, PackageInfo{
			ImportPath:    importPath,
			Dir:           absDir,
			PackageName:   pkgName,
			GoFiles:       sortedKeys(goFilesMap),
			Imports:       sortedKeys(prodImportsMap),
			TestImports:   sortedKeys(testImportsMap),
			TestFiles:     sortedKeys(testFilesMap),
			Artifacts:     sortedKeys(artifactsMap),
			HasWireInject: hasWireInject,
		})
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

// DiscoverToolingMains returns module-relative paths of `package main` packages under internal/tools/...
func DiscoverToolingMains(rootDir string) ([]string, error) {
	modInfo, err := ReadGoMod(rootDir)
	if err != nil {
		return nil, err
	}
	pkgs, err := LoadModulePackagesForTargets(rootDir, DefaultBuildTargets)
	if err != nil {
		return nil, err
	}
	return ToolingMainsFromPackages(modInfo.ModulePath, pkgs), nil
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

func fileHasWireInject(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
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
