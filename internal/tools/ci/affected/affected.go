package affected

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
)

func NewCmd() *cobra.Command {
	var runAll bool
	cmd := &cobra.Command{
		Use:   "affected",
		Short: "List packages affected by changes relative to base git ref",
		Long: `Inspects git diffs against the base git reference (including working tree changes)
and uses reverse transitive dependency analysis to list all affected packages.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if shared.IsFullRun(runAll) {
				fmt.Println("--> [Full Mode] Listing all repository packages...")
				allPkgs, err := shared.LoadModulePackagesAST(shared.FindModuleRoot())
				if err != nil {
					return fmt.Errorf("failed to load module packages: %w", err)
				}
				var allList []string
				for _, p := range allPkgs {
					allList = append(allList, p.ImportPath)
				}
				sort.Strings(allList)
				for _, p := range allList {
					fmt.Printf("    * %s\n", p)
				}
				return nil
			}

			baseRefFlag, _ := cmd.Flags().GetString("base-ref")
			baseRef := shared.ResolveBaseRef(baseRefFlag)
			fmt.Printf("--> Resolving affected packages relative to base: %s (including uncommitted changes)\n", baseRef)

			affected, err := FindAffectedPackages(baseRef)
			if err != nil {
				return fmt.Errorf("failed to calculate affected packages: %w", err)
			}

			if len(affected) == 0 {
				fmt.Println("--> No packages affected.")
				return nil
			}

			fmt.Println("--> Affected packages:")
			for _, p := range affected {
				fmt.Printf("    * %s\n", p)
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&runAll, "all", "a", false, "List all repository packages regardless of git diff")
	return cmd
}

func NewTestCmd() *cobra.Command {
	var runAll bool
	cmd := &cobra.Command{
		Use:     "test-affected",
		Aliases: []string{"pre-build-test"},
		Short:   "Run unit tests strictly on affected packages with CI reporting",
		Long: `Identifies packages affected by changes relative to base git ref and runs
unit tests only on those packages, exporting metrics and status messages to CI runners.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("=== [Testing Affected Packages] ====")

			if err := checkCleanWorkspace(); err != nil {
				return err
			}

			var affected []string
			if shared.IsFullRun(runAll) {
				fmt.Println("--> [Full Run Mode] Nightly/Release or --all detected; testing all packages...")
				allPkgs, err := shared.LoadModulePackagesAST(shared.FindModuleRoot())
				if err != nil {
					return fmt.Errorf("failed to load module packages: %w", err)
				}
				for _, p := range allPkgs {
					affected = append(affected, p.ImportPath)
				}
				sort.Strings(affected)
			} else {
				baseRefFlag, _ := cmd.Flags().GetString("base-ref")
				baseRef := shared.ResolveBaseRef(baseRefFlag)
				fmt.Printf("--> Resolving affected packages relative to base: %s\n", baseRef)

				var err error
				affected, err = FindAffectedPackages(baseRef)
				if err != nil {
					return fmt.Errorf("failed to calculate affected packages: %w", err)
				}
			}

			isCI := os.Getenv("CI") != ""
			var filtered []string
			for _, p := range affected {
				if isCI && strings.Contains(p, "tests/system") {
					continue
				}
				filtered = append(filtered, p)
			}

			saveAffectedPackagesFile(filtered)

			if len(filtered) == 0 {
				fmt.Println("--> No application packages affected. Test suite successfully skipped.")
				return nil
			}

			fmt.Println("--> Affected packages to test:")
			for _, p := range filtered {
				fmt.Printf("    * %s\n", p)
			}

			testArgs := append([]string{"test", "-race"}, filtered...)
			return shared.RunTestsWithReporting(testArgs, "report.xml")
		},
	}
	cmd.Flags().BoolVarP(&runAll, "all", "a", false, "Run tests on all packages regardless of git diff")
	return cmd
}

func FindAffectedPackages(baseRef string) ([]string, error) {
	changedFiles, err := CollectAllChangedFiles(baseRef)
	if err != nil {
		return nil, fmt.Errorf("failed to collect changed files: %w", err)
	}

	if len(changedFiles) == 0 {
		return nil, nil
	}

	fmt.Println("    [Scope Engine] Using in-process Go AST parser & transitive graph analyzer...")
	return FindAffectedPackagesFromFiles(changedFiles)
}

func FindAffectedPackagesFromFiles(changedFiles []string) ([]string, error) {
	return runASTAffectedAnalysisWithFiles(changedFiles)
}

func checkCleanWorkspace() error {
	fmt.Println("--> Checking for uncommitted diffs in source directories...")
	root := shared.FindModuleRoot()
	cmd := exec.Command("git", "status", "--porcelain")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("failed to check git status: %w", err)
	}

	var dirty []string
	for _, line := range strings.Split(string(out), "\n") {
		trimmed := strings.TrimRight(line, "\r\n")
		if len(trimmed) < 4 {
			continue
		}
		path := strings.Trim(strings.TrimSpace(trimmed[3:]), "\"")
		if path == "affected_packages.txt" || path == "report.xml" {
			continue
		}
		dirty = append(dirty, trimmed)
	}

	if len(dirty) > 0 {
		if os.Getenv("CI") != "" {
			return fmt.Errorf("uncommitted changes detected on CI runner:\n%s", strings.Join(dirty, "\n"))
		}
		fmt.Println("--> [Local Dev Mode] Detected uncommitted changes; including them in test scope...")
	}
	return nil
}

func saveAffectedPackagesFile(packages []string) {
	flat := strings.Join(packages, " ")
	_ = os.WriteFile("affected_packages.txt", []byte(flat), 0644)
}

// CollectAllChangedFilesUnfiltered inspects git diffs and working tree status, returning
// all changed absolute file paths (including docs and root config files) sorted deterministically.
func CollectAllChangedFilesUnfiltered(baseRef string) ([]string, error) {
	root := shared.FindModuleRoot()
	filesMap := make(map[string]bool)

	if resolvedRef, ok := shared.ResolveGitRef(root, baseRef); ok {
		diffBase := resolvedRef
		if os.Getenv("CI") != "" && !strings.HasPrefix(baseRef, "HEAD") {
			if baseSHA := shared.GitCommitSHA(root, resolvedRef); baseSHA != "" && baseSHA == shared.GitCommitSHA(root, "HEAD") {
				if _, hasParent := shared.ResolveGitRef(root, "HEAD~1"); hasParent {
					diffBase = "HEAD~1"
				}
			}
		}
		cmd := exec.Command("git", "diff", "--name-only", diffBase+"...HEAD")
		cmd.Dir = root
		if out, err := cmd.Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				if t := strings.TrimSpace(line); t != "" {
					filesMap[filepath.Join(root, filepath.FromSlash(t))] = true
				}
			}
		}
	}

	var diffArgSets [][]string
	if _, hasHead := shared.ResolveGitRef(root, "HEAD"); hasHead {
		diffArgSets = [][]string{{"diff", "--name-only", "HEAD"}}
	} else {
		diffArgSets = [][]string{{"diff", "--name-only"}, {"diff", "--name-only", "--cached"}}
	}
	for _, diffCmdArgs := range diffArgSets {
		cmd := exec.Command("git", diffCmdArgs...)
		cmd.Dir = root
		if out, err := cmd.Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				if t := strings.TrimSpace(line); t != "" {
					filesMap[filepath.Join(root, filepath.FromSlash(t))] = true
				}
			}
		}
	}

	statusCmd := exec.Command("git", "status", "--porcelain", "-uall")
	statusCmd.Dir = root
	if out, err := statusCmd.Output(); err == nil {
		for _, rawLine := range strings.Split(string(out), "\n") {
			line := strings.TrimRight(rawLine, "\r\n")
			if len(line) < 4 {
				continue
			}
			entry := strings.TrimSpace(line[3:])
			var candidates []string
			if strings.Contains(entry, " -> ") {
				candidates = append(candidates, strings.Split(entry, " -> ")...)
			} else {
				candidates = append(candidates, entry)
			}

			for _, c := range candidates {
				c = strings.Trim(strings.TrimSpace(c), "\"")
				if c == "" {
					continue
				}
				fullPath := filepath.Join(root, filepath.FromSlash(c))
				info, statErr := os.Stat(fullPath)
				if statErr == nil && info.IsDir() {
					_ = filepath.Walk(fullPath, func(path string, fi os.FileInfo, walkErr error) error {
						if walkErr == nil && !fi.IsDir() {
							filesMap[path] = true
						}
						return nil
					})
				} else {
					filesMap[fullPath] = true
				}
			}
		}
	}

	distDir := filepath.Join(root, "dist")
	if entries, err := os.ReadDir(distDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			target := filepath.Join(distDir, entry.Name())
			if info, err := entry.Info(); err == nil {
				if isDistModified(root, baseRef, info.ModTime()) {
					filesMap[target] = true
				}
			}
		}
	}

	out := make([]string, 0, len(filesMap))
	for f := range filesMap {
		out = append(out, f)
	}
	sort.Strings(out)
	return out, nil
}

// CollectAllChangedFiles returns changed Go, module, and dist artifact paths (absolute).
func CollectAllChangedFiles(baseRef string) ([]string, error) {
	allFiles, err := CollectAllChangedFilesUnfiltered(baseRef)
	if err != nil {
		return nil, err
	}
	var changedFiles []string
	for _, f := range allFiles {
		base := filepath.Base(f)
		clean := filepath.ToSlash(f)
		if strings.HasSuffix(clean, ".go") || base == "go.mod" || base == "go.sum" || strings.Contains(clean, "/dist/") || strings.HasPrefix(clean, "dist/") {
			changedFiles = append(changedFiles, f)
		}
	}
	return changedFiles, nil
}

func runASTAffectedAnalysisWithFiles(changedGoFiles []string) ([]string, error) {
	root := shared.FindModuleRoot()
	pkgs, err := shared.LoadModulePackagesAST(root)
	if err != nil {
		fmt.Println("    [Scope Engine] AST parsing warning, falling back to go list...")
		return runNativeAffectedAnalysisWithFiles(changedGoFiles)
	}

	return computeAffectedPackages(pkgs, changedGoFiles), nil
}

func runNativeAffectedAnalysisWithFiles(changedGoFiles []string) ([]string, error) {
	listCmd := exec.Command("go", "list", "-e", "-json", "./...")
	listOut, err := listCmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list failed: %w", err)
	}

	var pkgs []shared.PackageInfo
	dec := json.NewDecoder(bytes.NewReader(listOut))
	for dec.More() {
		var p shared.PackageInfo
		if err := dec.Decode(&p); err == nil {
			pkgs = append(pkgs, p)
		}
	}

	return computeAffectedPackages(pkgs, changedGoFiles), nil
}

// ComputeAffectedPackages calculates the transitive closure of affected Go packages from preloaded AST metadata.
func ComputeAffectedPackages(pkgs []shared.PackageInfo, changedGoFiles []string) []string {
	return computeAffectedPackages(pkgs, changedGoFiles)
}

func computeAffectedPackages(pkgs []shared.PackageInfo, changedGoFiles []string) []string {
	directlyChanged := make(map[string]bool)
	hasModuleWideChange := false

	for _, f := range changedGoFiles {
		if strings.HasSuffix(f, "go.mod") || strings.HasSuffix(f, "go.sum") {
			hasModuleWideChange = true
			break
		}
	}

	if hasModuleWideChange {
		for _, p := range pkgs {
			directlyChanged[p.ImportPath] = true
		}
	} else {
		resolveClean := func(p string) string {
			c := filepath.Clean(p)
			if r, err := filepath.EvalSymlinks(c); err == nil {
				return r
			}
			return c
		}
		for _, p := range pkgs {
			cleanPkgDir := resolveClean(p.Dir)
			for _, f := range changedGoFiles {
				cleanFileDir := resolveClean(filepath.Dir(f))
				if cleanFileDir == cleanPkgDir || cleanPkgDir == resolveClean(f) {
					directlyChanged[p.ImportPath] = true
					break
				}
				for _, artifact := range p.Artifacts {
					if matchesArtifactPath(f, artifact) {
						directlyChanged[p.ImportPath] = true
						break
					}
				}
			}
		}
	}

	affected := make(map[string]bool)
	for k := range directlyChanged {
		affected[k] = true
	}

	changed := true
	for changed {
		changed = false
		for _, p := range pkgs {
			if affected[p.ImportPath] {
				continue
			}
			allImports := make([]string, 0, len(p.Imports)+len(p.TestImports)+len(p.XTestImports))
			allImports = append(allImports, p.Imports...)
			allImports = append(allImports, p.TestImports...)
			allImports = append(allImports, p.XTestImports...)
			for _, imp := range allImports {
				if affected[imp] {
					affected[p.ImportPath] = true
					changed = true
					break
				}
			}
		}
	}

	var result []string
	for p := range affected {
		result = append(result, p)
	}
	sort.Strings(result)

	return result
}

func matchesArtifactPath(changedFile, artifact string) bool {
	cleanFile := filepath.ToSlash(changedFile)
	var relToDist string
	switch {
	case strings.HasPrefix(cleanFile, "dist/"):
		relToDist = strings.TrimPrefix(cleanFile, "dist/")
	case strings.Contains(cleanFile, "/dist/"):
		idx := strings.LastIndex(cleanFile, "/dist/")
		relToDist = cleanFile[idx+len("/dist/"):]
	default:
		return false
	}
	if relToDist == "" || strings.Contains(relToDist, "/") {
		return false
	}
	binName := strings.TrimPrefix(strings.Trim(filepath.ToSlash(artifact), "/"), "dist/")
	if binName == "" {
		return false
	}
	if relToDist == binName || relToDist == binName+".exe" {
		return true
	}
	for _, osPrefix := range []string{"-linux-", "-darwin-", "-windows-"} {
		if strings.HasPrefix(relToDist, binName+osPrefix) {
			return true
		}
	}
	return false
}

func isDistModified(root, baseRef string, distModTime time.Time) bool {
	resolvedRef, ok := shared.ResolveGitRef(root, baseRef)
	if !ok {
		return true
	}
	cmd := exec.Command("git", "log", "-1", "--format=%ct", resolvedRef)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return true
	}
	commitSec, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return true
	}
	return distModTime.Unix() > commitSec
}
