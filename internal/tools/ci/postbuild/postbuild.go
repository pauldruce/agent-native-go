package postbuild

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/affected"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
)

// NewCmd constructs the post-build-test command.
func NewCmd() *cobra.Command {
	var runAll bool
	cmd := &cobra.Command{
		Use:   "post-build-test",
		Short: "Run post-build system fidelity tests against compiled binaries",
		Long: `Stage 3 fidelity testing that validates compiled target binaries on the
actual host operating system, ensuring filesystem operations and entrypoint flags execute correctly.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("=== [Stage 3: Post-Build Fidelity System Tests] ===")

			baseRefFlag, _ := cmd.Flags().GetString("base-ref")
			baseRef := shared.ResolveBaseRef(baseRefFlag)
			root := shared.FindModuleRoot()
			isFull := shared.IsFullRun(runAll)
			if isFull {
				fmt.Println("--> [Full Run Mode] Nightly/Release or --all detected; running all system tests...")
			}

			selected, err := SelectSystemTestPackages(root, baseRef, isFull)
			if err != nil {
				return err
			}
			if len(selected) == 0 {
				fmt.Println("--> System fidelity tests not affected by changes. Skipping Stage 3.")
				return nil
			}

			fmt.Println("--> System fidelity packages to test:")
			for _, p := range selected {
				fmt.Printf("    * %s\n", p)
			}

			argsToRun := append([]string{"test", "-v"}, selected...)
			return shared.RunTestsWithReporting(argsToRun, "system-report.xml")
		},
	}
	cmd.Flags().BoolVarP(&runAll, "all", "a", false, "Run system tests on all binaries regardless of git diff")
	return cmd
}

// SelectSystemTestPackages determines which system test packages should run for baseRef or full regression.
func SelectSystemTestPackages(root, baseRef string, runAll bool) ([]string, error) {
	if runAll {
		return SelectSystemTestPackagesFromAffected(root, nil, true)
	}
	affectedPkgs, err := affected.FindAffectedPackages(baseRef)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve affected packages: %w", err)
	}
	return SelectSystemTestPackagesFromAffected(root, affectedPkgs, false)
}

// SelectSystemTestPackagesFromAffected filters affectedPkgs (or selects all system suites when runAll is true)
// by matching `tests/system/...` paths or packages declaring `+ci:artifact` directives.
func SelectSystemTestPackagesFromAffected(root string, affectedPkgs []string, runAll bool) ([]string, error) {
	modInfo, err := shared.ReadGoMod(root)
	if err != nil {
		return nil, err
	}
	allPkgs, err := shared.LoadModulePackagesAST(root)
	if err != nil {
		return nil, err
	}

	isSystemPkg := make(map[string]bool, len(allPkgs))
	for _, p := range allPkgs {
		rel := shared.RelImportPath(modInfo.ModulePath, p.ImportPath)
		if rel == "tests/system" || strings.HasPrefix(rel, "tests/system/") || len(p.Artifacts) > 0 {
			isSystemPkg[p.ImportPath] = true
		}
	}

	var selected []string
	if runAll {
		for imp := range isSystemPkg {
			selected = append(selected, imp)
		}
	} else {
		seen := make(map[string]bool)
		for _, imp := range affectedPkgs {
			if isSystemPkg[imp] && !seen[imp] {
				seen[imp] = true
				selected = append(selected, imp)
			}
		}
	}
	sort.Strings(selected)
	return selected, nil
}

