package checkapi

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
	"golang.org/x/exp/apidiff"
)

// NewCmd constructs the check-api command.
func NewCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check-api",
		Short: "Verify backward compatibility of public pkg/ APIs via apidiff",
		Long: `Inspects all exported Go APIs in public packages (pkg/...) and compares
them against the base git reference to ensure no breaking changes were introduced.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			baseRef, err := cmd.Flags().GetString("base-ref")
			if err != nil {
				return err
			}
			return CheckAPICompatibility(shared.ResolveBaseRef(baseRef))
		},
	}
}

// CheckAPICompatibility checks all public packages under pkg/ for breaking API changes against baseRef.
func CheckAPICompatibility(baseRef string) error {
	fmt.Println("--> Checking public API compatibility (apidiff)...")

	root := shared.FindModuleRoot()
	pkgRoot := filepath.Join(root, "pkg")
	resolvedRef, hasBase := shared.ResolveGitRef(root, baseRef)
	basePkgFiles := map[string][]string{}
	if hasBase {
		var err error
		basePkgFiles, err = listBasePkgGoFiles(root, resolvedRef)
		if err != nil {
			return fmt.Errorf("failed to inspect pkg/ at base ref %s: %w", resolvedRef, err)
		}
	}

	_, statErr := os.Stat(pkgRoot)
	if os.IsNotExist(statErr) && len(basePkgFiles) == 0 {
		fmt.Println("    [INFO] No public 'pkg/' directory detected.")
		fmt.Println("    [INFO] (Repository strictly uses 'cmd/' for binaries and 'internal/' for private packages).")
		fmt.Println("    [INFO] If a public SDK is added to 'pkg/', apidiff will automatically guard it against breaking changes.")
		return nil
	}

	diskPkgDirs, err := collectDiskPkgDirs(root, pkgRoot, statErr == nil)
	if err != nil {
		return err
	}

	allDirs := mergeAndSortPkgDirs(diskPkgDirs, basePkgFiles)
	if len(allDirs) == 0 {
		fmt.Println("    [INFO] 'pkg/' directory exists but contains no Go packages.")
		return nil
	}

	hasIncompatible, removedCount, err := evaluatePkgDirs(root, baseRef, resolvedRef, hasBase, allDirs, diskPkgDirs, basePkgFiles)
	if err != nil {
		return err
	}

	if hasIncompatible {
		if removedCount > 0 {
			return fmt.Errorf("breaking API changes (%d package(s) removed) detected in public 'pkg/' packages against %s", removedCount, baseRef)
		}
		return fmt.Errorf("breaking API changes detected in public 'pkg/' packages against %s", baseRef)
	}

	fmt.Println("    [OK] All public API changes are backward-compatible.")
	return nil
}

func collectDiskPkgDirs(root, pkgRoot string, hasPkgRoot bool) (map[string]bool, error) {
	diskPkgDirs := map[string]bool{}
	if !hasPkgRoot {
		return diskPkgDirs, nil
	}
	err := filepath.WalkDir(pkgRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			if ok, matchErr := build.Default.MatchFile(path, e.Name()); matchErr == nil && ok {
				rel, relErr := filepath.Rel(root, path)
				if relErr == nil {
					diskPkgDirs[filepath.ToSlash(rel)] = true
				}
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to scan pkg directory: %w", err)
	}
	return diskPkgDirs, nil
}

func mergeAndSortPkgDirs(diskPkgDirs map[string]bool, basePkgFiles map[string][]string) []string {
	allDirSet := map[string]bool{}
	for d := range diskPkgDirs {
		allDirSet[d] = true
	}
	for d := range basePkgFiles {
		allDirSet[d] = true
	}
	allDirs := make([]string, 0, len(allDirSet))
	for d := range allDirSet {
		allDirs = append(allDirs, d)
	}
	sort.Strings(allDirs)
	return allDirs
}

func evaluatePkgDirs(
	root, baseRef, resolvedRef string,
	hasBase bool,
	allDirs []string,
	diskPkgDirs map[string]bool,
	basePkgFiles map[string][]string,
) (bool, int, error) {
	var hasIncompatible bool
	removedCount := 0
	for _, relDir := range allDirs {
		if !diskPkgDirs[relDir] && len(basePkgFiles[relDir]) > 0 {
			fmt.Printf("    --> %s changes against %s:\n", relDir, baseRef)
			fmt.Printf("        [BREAKING]   package %s was removed\n", relDir)
			hasIncompatible = true
			removedCount++
			continue
		}

		report, err := diffPackage(root, relDir, resolvedRef, hasBase, basePkgFiles[relDir])
		if err != nil {
			return false, 0, fmt.Errorf("API diff failed for %s: %w", relDir, err)
		}

		if len(report.Changes) == 0 {
			fmt.Printf("    [OK] %s: No public API changes detected.\n", relDir)
			continue
		}

		fmt.Printf("    --> %s changes against %s:\n", relDir, baseRef)
		for _, change := range report.Changes {
			if change.Compatible {
				fmt.Printf("        [COMPATIBLE] %s\n", change.Message)
			} else {
				fmt.Printf("        [BREAKING]   %s\n", change.Message)
				hasIncompatible = true
			}
		}
	}
	return hasIncompatible, removedCount, nil
}

func listBasePkgGoFiles(root, resolvedRef string) (map[string][]string, error) {
	cmd := exec.Command("git", "ls-tree", "-r", "--name-only", resolvedRef, "--", "pkg")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-tree failed: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	byDir := make(map[string][]string)
	for line := range strings.SplitSeq(string(out), "\n") {
		rel := strings.TrimSpace(line)
		if rel == "" || !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(rel))
		byDir[dir] = append(byDir[dir], rel)
	}
	return byDir, nil
}

func diffPackage(root, relDir, resolvedRef string, hasBase bool, baseRelFiles []string) (apidiff.Report, error) {
	fset := token.NewFileSet()
	absDir := filepath.Join(root, filepath.FromSlash(relDir))

	entries, err := os.ReadDir(absDir)
	if err != nil {
		return apidiff.Report{}, err
	}

	var newFiles []*ast.File
	pkgName := ""
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		if ok, matchErr := build.Default.MatchFile(absDir, e.Name()); matchErr != nil || !ok {
			continue
		}
		filePath := filepath.Join(absDir, e.Name())
		f, err := parser.ParseFile(fset, filePath, nil, 0)
		if err != nil {
			return apidiff.Report{}, fmt.Errorf("failed to parse current file %s: %w", filePath, err)
		}
		pkgName = f.Name.Name
		newFiles = append(newFiles, f)
	}

	if len(newFiles) == 0 {
		return apidiff.Report{}, nil
	}

	if !hasBase || len(baseRelFiles) == 0 {
		return apidiff.Report{
			Changes: []apidiff.Change{
				{Message: fmt.Sprintf("package %s: newly created package", pkgName), Compatible: true},
			},
		}, nil
	}

	tmpOldDir, err := os.MkdirTemp("", "checkapi-base-*")
	if err != nil {
		return apidiff.Report{}, err
	}
	defer func() { _ = os.RemoveAll(tmpOldDir) }() //nolint:errcheck // best-effort temp cleanup

	var oldFiles []*ast.File
	for _, relPath := range baseRelFiles {
		cmd := exec.Command("git", "show", fmt.Sprintf("%s:%s", resolvedRef, relPath))
		cmd.Dir = root
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return apidiff.Report{}, fmt.Errorf("failed to read baseRef file %s: %w (%s)", relPath, err, strings.TrimSpace(stderr.String()))
		}
		baseName := filepath.Base(relPath)
		tmpFile := filepath.Join(tmpOldDir, baseName)
		if err := os.WriteFile(tmpFile, stdout.Bytes(), 0600); err != nil {
			return apidiff.Report{}, err
		}
		if ok, matchErr := build.Default.MatchFile(tmpOldDir, baseName); matchErr != nil || !ok {
			continue
		}
		f, err := parser.ParseFile(fset, relPath, stdout.Bytes(), 0)
		if err != nil {
			return apidiff.Report{}, fmt.Errorf("failed to parse baseRef file %s: %w", relPath, err)
		}
		oldFiles = append(oldFiles, f)
	}

	if len(oldFiles) == 0 {
		return apidiff.Report{
			Changes: []apidiff.Change{
				{Message: fmt.Sprintf("package %s: newly created package", pkgName), Compatible: true},
			},
		}, nil
	}

	conf := types.Config{
		Importer: importer.ForCompiler(fset, "source", nil),
	}

	oldPkg, err := conf.Check(pkgName, fset, oldFiles, nil)
	if err != nil {
		return apidiff.Report{}, fmt.Errorf("failed to type-check baseRef package %s: %w", pkgName, err)
	}

	newPkg, err := conf.Check(pkgName, fset, newFiles, nil)
	if err != nil {
		return apidiff.Report{}, fmt.Errorf("failed to type-check current package %s: %w", pkgName, err)
	}

	return apidiff.Changes(oldPkg, newPkg), nil
}
