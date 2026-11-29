package plan

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/pauldruce/agent-native-go/internal/dependencies"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/affected"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
)

type PlanOptions struct {
	BaseRef string
	RunAll  bool
}

type BuildsPlan struct {
	PreBuildLinux    bool `json:"pre_build_linux"`
	PreBuildDarwin   bool `json:"pre_build_darwin"`
	PreBuildWindows  bool `json:"pre_build_windows"`
	CompileBinaries  bool `json:"compile_binaries"`
	PostBuildLinux   bool `json:"post_build_linux"`
	PostBuildDarwin  bool `json:"post_build_darwin"`
	PostBuildWindows bool `json:"post_build_windows"`
}

type DependencyPlan struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Version     string `json:"version"`
}

type Plan struct {
	HasChanges     bool             `json:"has_changes"`
	IsFullRun      bool             `json:"is_full_run"`
	Builds         BuildsPlan       `json:"builds"`
	Dependencies   []DependencyPlan `json:"dependencies"`
	RequiredChecks []string         `json:"required_checks"`
}

func NewCmd() *cobra.Command {
	var runAll bool
	var asJSON bool
	var outputFile string

	cmd := &cobra.Command{
		Use:   "plan",
		Short: "Generate deterministic execution plan for CI runners and gatekeepers",
		Long: `Analyzes git diffs and Go AST dependency graphs to output an execution plan.
Specifies which platform builds (Linux, macOS, Windows) and dependencies (MATLAB, Claude)
require execution, and defines the required checks for the gatekeeper.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			baseRefFlag, _ := cmd.Flags().GetString("base-ref")
			plan, err := ComputePlan(PlanOptions{
				BaseRef: baseRefFlag,
				RunAll:  runAll,
			})
			if err != nil {
				return err
			}

			data, err := json.MarshalIndent(plan, "", "  ")
			if err != nil {
				return fmt.Errorf("failed to marshal plan to JSON: %w", err)
			}

			if outputFile != "" {
				if err := os.WriteFile(outputFile, data, 0644); err != nil {
					return fmt.Errorf("failed to write output file: %w", err)
				}
			}

			if asJSON || outputFile == "" {
				fmt.Println(string(data))
			} else {
				printHumanSummary(plan)
			}
			return nil
		},
	}

	cmd.Flags().BoolVarP(&runAll, "all", "a", false, "Generate full regression plan testing all packages on all platforms")
	cmd.Flags().BoolVar(&asJSON, "json", true, "Output plan as formatted JSON (default true)")
	cmd.Flags().StringVarP(&outputFile, "output", "o", "", "Optional path to write plan JSON file")

	return cmd
}

func ComputePlan(opts PlanOptions) (*Plan, error) {
	baseRef := shared.ResolveBaseRef(opts.BaseRef)
	isFull := shared.IsFullRun(opts.RunAll)

	root := shared.FindModuleRoot()
	modInfo, err := shared.ReadGoMod(root)
	if err != nil {
		return nil, fmt.Errorf("failed to read go.mod: %w", err)
	}
	allPkgs, err := shared.LoadModulePackagesAST(root)
	if err != nil {
		return nil, fmt.Errorf("failed to load repository packages: %w", err)
	}
	runtimeMains, err := shared.DiscoverRuntimeMains(root)
	if err != nil {
		return nil, fmt.Errorf("failed to discover runtime binaries: %w", err)
	}

	if isFull {
		return computeFullPlan(allPkgs), nil
	}

	changedFiles, err := affected.CollectAllChangedFilesUnfiltered(baseRef)
	if err != nil {
		return nil, fmt.Errorf("failed to collect changed files: %w", err)
	}

	codeFiles, configFiles := splitChangedFiles(changedFiles)
	if len(codeFiles) == 0 && len(configFiles) == 0 {
		return &Plan{
			HasChanges:     false,
			IsFullRun:      false,
			Builds:         BuildsPlan{},
			Dependencies:   []DependencyPlan{},
			RequiredChecks: []string{},
		}, nil
	}

	var affectedPkgs []string
	if len(codeFiles) > 0 {
		affectedPkgs = affected.ComputeAffectedPackages(allPkgs, codeFiles)
	}

	return computeIncrementalPlan(codeFiles, affectedPkgs, allPkgs, modInfo.ModulePath, runtimeMains, len(configFiles) > 0), nil
}

func computeFullPlan(allPkgs []shared.PackageInfo) *Plan {
	var deps []DependencyPlan
	for toolID, spec := range dependencies.Catalog {
		version := "latest"
		if len(spec.Versions) > 0 {
			version = spec.Versions[len(spec.Versions)-1]
		}
		deps = append(deps, DependencyPlan{
			ID:          toolID,
			DisplayName: spec.DisplayName,
			Version:     version,
		})
	}
	sort.Slice(deps, func(i, j int) bool {
		return deps[i].ID < deps[j].ID
	})

	checks := []string{
		"pre-build-linux",
		"pre-build-darwin",
		"pre-build-windows",
		"build-binaries",
		"post-build-linux",
		"post-build-darwin",
		"post-build-windows",
	}

	return &Plan{
		HasChanges: true,
		IsFullRun:  true,
		Builds: BuildsPlan{
			PreBuildLinux:    true,
			PreBuildDarwin:   true,
			PreBuildWindows:  true,
			CompileBinaries:  true,
			PostBuildLinux:   true,
			PostBuildDarwin:  true,
			PostBuildWindows: true,
		},
		Dependencies:   deps,
		RequiredChecks: checks,
	}
}

func computeIncrementalPlan(
	changedFiles, affectedPkgs []string,
	allPkgs []shared.PackageInfo,
	modPath string,
	runtimeMains []shared.RuntimeBinary,
	hasConfigChanges bool,
) *Plan {
	var hasUnitTests bool
	var hasToolingOrConfig bool
	var hasBinaries bool
	var hasSystemTests bool
	depsMap := make(map[string]bool)

	if hasConfigChanges {
		hasToolingOrConfig = true
	}

	binaryImports := make(map[string]bool, len(runtimeMains))
	for _, b := range runtimeMains {
		binaryImports[b.ImportPath] = true
	}

	pkgMap := make(map[string]shared.PackageInfo, len(allPkgs))
	for _, p := range allPkgs {
		pkgMap[p.ImportPath] = p
	}

	toolsPrefix := modPath + "/internal/tools"
	sysTestPrefix := modPath + "/tests/system"

	for _, p := range affectedPkgs {
		if p == toolsPrefix || strings.HasPrefix(p, toolsPrefix+"/") {
			hasToolingOrConfig = true
			continue
		}
		if pkgInfo, ok := pkgMap[p]; p == sysTestPrefix || strings.HasPrefix(p, sysTestPrefix+"/") || (ok && len(pkgInfo.Artifacts) > 0) {
			hasSystemTests = true
			continue
		}
		if binaryImports[p] {
			hasBinaries = true
		}
		hasUnitTests = true

		if pkgInfo, ok := pkgMap[p]; ok {
			for _, imp := range append(pkgInfo.Imports, pkgInfo.TestImports...) {
				if strings.Contains(imp, "matlab") {
					depsMap["matlab"] = true
				}
				if strings.Contains(imp, "claudecode") || strings.Contains(imp, "vibe") {
					depsMap["claude"] = true
				}
			}
		}
	}

	deps := []DependencyPlan{}
	for toolID := range depsMap {
		if spec, ok := dependencies.Catalog[toolID]; ok {
			version := "latest"
			if len(spec.Versions) > 0 {
				version = spec.Versions[len(spec.Versions)-1]
			}
			deps = append(deps, DependencyPlan{
				ID:          toolID,
				DisplayName: spec.DisplayName,
				Version:     version,
			})
		}
	}
	sort.Slice(deps, func(i, j int) bool {
		return deps[i].ID < deps[j].ID
	})

	hasDarwin, hasWindows := detectOSSpecificNeeds(changedFiles)

	builds := BuildsPlan{
		PreBuildLinux:    hasUnitTests || hasToolingOrConfig,
		PreBuildDarwin:   hasUnitTests && hasDarwin,
		PreBuildWindows:  hasUnitTests && hasWindows,
		CompileBinaries:  hasBinaries || hasSystemTests,
		PostBuildLinux:   hasSystemTests,
		PostBuildDarwin:  hasSystemTests && (hasDarwin || hasBinaries),
		PostBuildWindows: hasSystemTests && (hasWindows || hasBinaries),
	}

	var checks []string
	if builds.PreBuildLinux {
		checks = append(checks, "pre-build-linux")
	}
	if builds.PreBuildDarwin {
		checks = append(checks, "pre-build-darwin")
	}
	if builds.PreBuildWindows {
		checks = append(checks, "pre-build-windows")
	}
	if builds.CompileBinaries {
		checks = append(checks, "build-binaries")
	}
	if builds.PostBuildLinux {
		checks = append(checks, "post-build-linux")
	}
	if builds.PostBuildDarwin {
		checks = append(checks, "post-build-darwin")
	}
	if builds.PostBuildWindows {
		checks = append(checks, "post-build-windows")
	}

	return &Plan{
		HasChanges:     true,
		IsFullRun:      false,
		Builds:         builds,
		Dependencies:   deps,
		RequiredChecks: checks,
	}
}

func detectOSSpecificNeeds(changedFiles []string) (bool, bool) {
	hasDarwin := false
	hasWindows := false

	for _, f := range changedFiles {
		base := filepath.Base(f)
		if strings.HasSuffix(base, "_windows.go") {
			hasWindows = true
		}
		if strings.HasSuffix(base, "_darwin.go") {
			hasDarwin = true
		}
		if strings.HasSuffix(base, "_posix.go") {
			hasDarwin = true
		}
		if strings.HasSuffix(f, ".go") && !strings.HasSuffix(base, "_windows.go") && !strings.HasSuffix(base, "_darwin.go") {
			if content, err := os.ReadFile(f); err == nil {
				headerLen := len(content)
				if headerLen > 1024 {
					headerLen = 1024
				}
				header := string(content[:headerLen])
				if strings.Contains(header, "//go:build") {
					if strings.Contains(header, "windows") {
						hasWindows = true
					}
					if strings.Contains(header, "darwin") {
						hasDarwin = true
					}
				}
			}
		}
	}

	for _, f := range changedFiles {
		base := filepath.Base(f)
		if strings.HasSuffix(base, "_windows.go") || strings.HasSuffix(base, "_darwin.go") || strings.HasSuffix(base, "_posix.go") {
			continue
		}
		clean := filepath.ToSlash(f)
		if strings.Contains(clean, "internal/adaptors/external/platform") ||
			strings.Contains(clean, "internal/adaptors/external/filesystems") ||
			strings.Contains(clean, "internal/adaptors/updater/filesystem") {
			hasDarwin = true
			hasWindows = true
			break
		}
	}

	return hasDarwin, hasWindows
}

func splitChangedFiles(files []string) (codeFiles []string, configFiles []string) {
	for _, f := range files {
		clean := filepath.ToSlash(f)
		base := filepath.Base(clean)
		switch {
		case base == ".golangci.yml" || base == "mise.toml":
			configFiles = append(configFiles, f)
		case strings.HasSuffix(clean, ".go") ||
			base == "go.mod" ||
			base == "go.sum" ||
			strings.Contains(clean, "/dist/") ||
			strings.HasPrefix(clean, "dist/"):
			codeFiles = append(codeFiles, f)
		}
	}
	return codeFiles, configFiles
}

func printHumanSummary(p *Plan) {
	fmt.Printf("==> Plan Summary (FullRun: %t)\n", p.IsFullRun)
	fmt.Printf("    Has Changes: %t\n", p.HasChanges)
	fmt.Printf("    Pre-Build Tests: Linux=%t, Darwin=%t, Windows=%t\n",
		p.Builds.PreBuildLinux, p.Builds.PreBuildDarwin, p.Builds.PreBuildWindows)
	fmt.Printf("    Compile Binaries: %t\n", p.Builds.CompileBinaries)
	fmt.Printf("    Post-Build Tests: Linux=%t, Darwin=%t, Windows=%t\n",
		p.Builds.PostBuildLinux, p.Builds.PostBuildDarwin, p.Builds.PostBuildWindows)
	fmt.Printf("    Dependencies to Get: %v\n", p.Dependencies)
	fmt.Printf("    Gatekeeper Required Checks: %v\n", p.RequiredChecks)
}
