package plan

import (
	"encoding/json"
	"fmt"
	"io"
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
			var baseRefFlag string
			if cmd.Flags().Lookup("base-ref") != nil {
				var err error
				baseRefFlag, err = cmd.Flags().GetString("base-ref")
				if err != nil {
					return err
				}
			}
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

			if asJSON {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), string(data))
			} else {
				printHumanSummary(cmd.OutOrStdout(), plan)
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
	if shared.IsFullRun(opts.RunAll) {
		return computeFullPlan(), nil
	}

	baseRef := shared.ResolveBaseRef(opts.BaseRef)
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

func computeFullPlan() *Plan {
	var deps []DependencyPlan
	for toolID := range dependencies.Catalog {
		if dep, ok := resolveCatalogDependency(toolID); ok {
			deps = append(deps, dep)
		}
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
	hasUnitTests, hasToolingOrConfig, hasBinaries, hasSystemTests, depsMap := collectAffectedSignals(
		affectedPkgs, allPkgs, modPath, runtimeMains, hasConfigChanges,
	)

	deps := resolveDependencies(depsMap)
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

	return &Plan{
		HasChanges:     true,
		IsFullRun:      false,
		Builds:         builds,
		Dependencies:   deps,
		RequiredChecks: buildChecksList(builds),
	}
}

func collectAffectedSignals(
	affectedPkgs []string,
	allPkgs []shared.PackageInfo,
	modPath string,
	runtimeMains []shared.RuntimeBinary,
	hasConfigChanges bool,
) (hasUnitTests, hasToolingOrConfig, hasBinaries, hasSystemTests bool, depsMap map[string]bool) {
	depsMap = make(map[string]bool)
	hasToolingOrConfig = hasConfigChanges

	binaryImports := make(map[string]bool, len(runtimeMains))
	for _, b := range runtimeMains {
		binaryImports[b.ImportPath] = true
	}

	pkgMap := make(map[string]shared.PackageInfo, len(allPkgs))
	for _, p := range allPkgs {
		pkgMap[p.ImportPath] = p
	}

	toolsPrefix := modPath + "/internal/tools"
	markDep := func(imp string) {
		if strings.Contains(imp, "matlab") {
			depsMap["matlab"] = true
		}
		if strings.Contains(imp, "claudecode") || strings.Contains(imp, "vibe") {
			depsMap["claude"] = true
		}
	}

	for _, p := range affectedPkgs {
		if p == toolsPrefix || strings.HasPrefix(p, toolsPrefix+"/") {
			hasToolingOrConfig = true
			continue
		}
		pkgInfo, hasPkg := pkgMap[p]
		var artifacts []string
		if hasPkg {
			artifacts = pkgInfo.Artifacts
		}
		if shared.IsSystemTestPackage(shared.RelImportPath(modPath, p), artifacts) {
			hasSystemTests = true
			continue
		}
		if binaryImports[p] {
			hasBinaries = true
		}
		hasUnitTests = true

		if hasPkg {
			for _, imp := range pkgInfo.Imports {
				markDep(imp)
			}
			for _, imp := range pkgInfo.TestImports {
				markDep(imp)
			}
		}
	}
	return hasUnitTests, hasToolingOrConfig, hasBinaries, hasSystemTests, depsMap
}

func resolveDependencies(depsMap map[string]bool) []DependencyPlan {
	deps := []DependencyPlan{}
	for toolID := range depsMap {
		if dep, ok := resolveCatalogDependency(toolID); ok {
			deps = append(deps, dep)
		}
	}
	sort.Slice(deps, func(i, j int) bool {
		return deps[i].ID < deps[j].ID
	})
	return deps
}

func buildChecksList(builds BuildsPlan) []string {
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
	return checks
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
				headerLen := min(len(content), 1024)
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
		base := filepath.Base(filepath.ToSlash(f))
		switch {
		case base == ".golangci.yml" || base == "mise.toml":
			configFiles = append(configFiles, f)
		case shared.IsCodeOrArtifactFile(f):
			codeFiles = append(codeFiles, f)
		}
	}
	return codeFiles, configFiles
}

func resolveCatalogDependency(toolID string) (DependencyPlan, bool) {
	spec, ok := dependencies.Catalog[toolID]
	if !ok {
		return DependencyPlan{}, false
	}
	version := "latest"
	if len(spec.Versions) > 0 {
		version = spec.Versions[len(spec.Versions)-1]
	}
	return DependencyPlan{
		ID:          toolID,
		DisplayName: spec.DisplayName,
		Version:     version,
	}, true
}

func printHumanSummary(w io.Writer, p *Plan) {
	_, _ = fmt.Fprintf(w, "==> Plan Summary (FullRun: %t)\n", p.IsFullRun)
	_, _ = fmt.Fprintf(w, "    Has Changes: %t\n", p.HasChanges)
	_, _ = fmt.Fprintf(w, "    Pre-Build Tests: Linux=%t, Darwin=%t, Windows=%t\n",
		p.Builds.PreBuildLinux, p.Builds.PreBuildDarwin, p.Builds.PreBuildWindows)
	_, _ = fmt.Fprintf(w, "    Compile Binaries: %t\n", p.Builds.CompileBinaries)
	_, _ = fmt.Fprintf(w, "    Post-Build Tests: Linux=%t, Darwin=%t, Windows=%t\n",
		p.Builds.PostBuildLinux, p.Builds.PostBuildDarwin, p.Builds.PostBuildWindows)
	_, _ = fmt.Fprintf(w, "    Dependencies to Get: %v\n", p.Dependencies)
	_, _ = fmt.Fprintf(w, "    Gatekeeper Required Checks: %v\n", p.RequiredChecks)
}
