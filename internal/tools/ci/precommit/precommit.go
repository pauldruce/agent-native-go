package precommit

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/arch"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/depsinject"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"

	"github.com/spf13/cobra"
)

// Plan describes what checks need to run for the current staged index.
type Plan struct {
	HasRelevant     bool
	PartiallyStaged []string
	LintTargets     []string
	NeedWireCheck   bool
}

// NewCmd constructs the `ci pre-commit` subcommand.
func NewCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "pre-commit",
		Short: "Run staged architecture, depguard, and wire pre-commit checks",
		RunE: func(cmd *cobra.Command, args []string) error {
			return Run(shared.FindModuleRoot())
		},
	}
}

// AnalyzeStaged determines relevant changes, partial staging warnings, depguard targets, and wire checks.
func AnalyzeStaged(root string, staged, unstaged, wirePkgs []string) Plan {
	var plan Plan

	unstagedSet := make(map[string]struct{}, len(unstaged))
	for _, f := range unstaged {
		if f != "" {
			unstagedSet[filepath.ToSlash(strings.TrimSuffix(f, "\r"))] = struct{}{}
		}
	}

	wireSet := make(map[string]struct{}, len(wirePkgs))
	for _, wp := range wirePkgs {
		if wp != "" {
			wireSet[filepath.ToSlash(wp)] = struct{}{}
		}
	}

	lintFull := false
	dirSet := make(map[string]struct{})

	for _, raw := range staged {
		f := filepath.ToSlash(strings.TrimSuffix(raw, "\r"))
		if f == "" {
			continue
		}
		if isRelevantFile(f) {
			plan.HasRelevant = true
		}
		if _, ok := unstagedSet[f]; ok {
			plan.PartiallyStaged = append(plan.PartiallyStaged, f)
		}
		if f == ".golangci.yml" {
			lintFull = true
			continue
		}
		if !strings.HasSuffix(f, ".go") {
			continue
		}

		dir := path.Dir(f)
		if _, isWire := wireSet[dir]; isWire {
			plan.NeedWireCheck = true
		}
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(dir))); err == nil && info.IsDir() {
			dirSet[dir] = struct{}{}
		}
	}

	if !plan.HasRelevant {
		return Plan{}
	}

	sort.Strings(plan.PartiallyStaged)
	if lintFull {
		plan.LintTargets = []string{"./..."}
	} else if len(dirSet) > 0 {
		plan.LintTargets = make([]string, 0, len(dirSet))
		for d := range dirSet {
			if d == "." {
				plan.LintTargets = append(plan.LintTargets, ".")
			} else {
				plan.LintTargets = append(plan.LintTargets, "./"+d)
			}
		}
		sort.Strings(plan.LintTargets)
	}

	return plan
}

// Run executes pre-commit checks against staged changes under root.
func Run(root string) error {
	staged, err := gitNameOnly(root, "diff", "--cached", "--name-only")
	if err != nil {
		return err
	}
	if len(staged) == 0 {
		return nil
	}

	unstaged, err := gitNameOnly(root, "diff", "--name-only")
	if err != nil {
		return err
	}

	wirePkgs, err := shared.DiscoverWirePackages(root)
	if err != nil {
		return fmt.Errorf("discover wire packages: %w", err)
	}

	plan := AnalyzeStaged(root, staged, unstaged, wirePkgs)
	if !plan.HasRelevant {
		return nil
	}

	for _, f := range plan.PartiallyStaged {
		fmt.Fprintf(os.Stderr, "pre-commit warning: partially staged edits in %s (working tree will be checked)\n", f)
	}

	rep, err := arch.Check(root, "docs/arch.yaml")
	if err != nil {
		return err
	}
	if !rep.OK {
		fmt.Printf("Architecture verification failed (%d diagnostics):\n", len(rep.Diagnostics))
		for _, d := range rep.Diagnostics {
			fmt.Printf("  [%s] %s: %s\n", d.Code, d.Subject, d.Message)
			if d.FixHint != "" {
				fmt.Printf("     fix: %s\n", d.FixHint)
			}
		}
		return fmt.Errorf("%d architecture diagnostic(s) failed", len(rep.Diagnostics))
	}
	fmt.Println("  [OK] Architecture manifest, doc links, SVG diagrams, entrypoints, reachability, and toolchain verified.")

	if len(plan.LintTargets) > 0 {
		if err := runDepguard(root, plan.LintTargets); err != nil {
			return err
		}
	}

	if plan.NeedWireCheck {
		if err := depsinject.RunWireCheck(root); err != nil {
			return err
		}
	}

	return nil
}

func isRelevantFile(rel string) bool {
	if strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, ".md") || strings.HasPrefix(rel, "docs/") {
		return true
	}
	switch rel {
	case "go.mod", "go.sum", "mise.toml", ".golangci.yml":
		return true
	default:
		return false
	}
}

func gitNameOnly(root string, args ...string) ([]string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %v: %w", args, err)
	}
	var lines []string
	for line := range strings.SplitSeq(string(out), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

func runDepguard(root string, targets []string) error {
	args := append([]string{"run", "--enable-only=depguard"}, targets...)
	bin, err := exec.LookPath("golangci-lint")
	var cmd *exec.Cmd
	if err == nil {
		cmd = exec.Command(bin, args...)
	} else {
		cmd = exec.Command("mise", append([]string{"exec", "--", "golangci-lint"}, args...)...)
	}
	cmd.Dir = root
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
