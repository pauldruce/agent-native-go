package stophook

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/arch"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"

	"github.com/spf13/cobra"
)

const maxReasonLen = 4000

// Input is the Stop hook JSON payload sent on stdin.
type Input struct {
	TerminationReason  string `json:"terminationReason"`
	ExecutionNum       int    `json:"executionNum"`
	ContinuationActive bool   `json:"continuationActive"`
	CWD                string `json:"cwd"`
}

// Output is the Stop hook JSON response written to stdout.
type Output struct {
	Decision string `json:"decision,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// Plan describes which checks should run for a set of changed files.
type Plan struct {
	NeedsArch     bool
	NeedsGoChecks bool
	ChangedPkgs   []string
}

// NewCmd returns the `ci stop-hook` Cobra subcommand.
func NewCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop-hook",
		Short: "Run fast repository checks on Stop hook events and block exit on failure",
		RunE: func(cmd *cobra.Command, _ []string) error {
			var in Input
			if err := json.NewDecoder(cmd.InOrStdin()).Decode(&in); err != nil {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(Output{})
			}
			return json.NewEncoder(cmd.OutOrStdout()).Encode(Run(in))
		},
	}
}

// Run evaluates the Stop hook payload and returns `{}` or a `continue` decision with failure output.
func Run(in Input) Output {
	if in.TerminationReason != "NO_TOOL_CALL" || in.ExecutionNum >= 3 {
		return Output{}
	}

	root := resolveRepoRoot(in.CWD)
	changed, err := gitChangedPaths(root)
	if err != nil || len(changed) == 0 {
		return Output{}
	}

	plan := PlanChecks(changed)
	if !plan.NeedsArch && !plan.NeedsGoChecks && len(plan.ChangedPkgs) == 0 {
		return Output{}
	}

	failures := runPlannedChecks(root, plan)
	if len(failures) == 0 {
		return Output{}
	}

	reason := "Stop hook caught verification failures:\n\n" + strings.Join(failures, "\n\n")
	if len(reason) > maxReasonLen {
		reason = reason[:maxReasonLen-50] + "\n... (truncated)"
	}
	reason += "\n\nFix all issues above before finishing."
	return Output{Decision: "continue", Reason: reason}
}

// PlanChecks determines which verification checks are needed for the given repo-relative paths.
func PlanChecks(changedPaths []string) Plan {
	var p Plan
	pkgSet := make(map[string]bool)

	for _, rel := range changedPaths {
		rel = filepath.ToSlash(strings.TrimSpace(rel))
		if rel == "" {
			continue
		}
		if isArchRelevant(rel) {
			p.NeedsArch = true
		}
		if strings.HasSuffix(rel, ".go") || rel == "go.mod" || rel == ".golangci.yml" {
			p.NeedsGoChecks = true
		}
		if strings.HasSuffix(rel, ".go") {
			dir := path.Dir(rel)
			if dir != "." && dir != "internal/tools/ci" && !strings.HasPrefix(rel, "internal/adaptors/external/matlab") {
				pkgSet["./"+dir] = true
			}
		}
	}

	for pkg := range pkgSet {
		p.ChangedPkgs = append(p.ChangedPkgs, pkg)
	}
	sort.Strings(p.ChangedPkgs)
	return p
}

func isArchRelevant(rel string) bool {
	if strings.HasSuffix(rel, ".go") || rel == "go.mod" || rel == "docs/arch.yaml" || rel == "mise.toml" || rel == ".golangci.yml" {
		return true
	}
	return strings.HasPrefix(rel, "docs/") && strings.HasSuffix(rel, ".md")
}

func resolveRepoRoot(cwd string) string {
	dir := cwd
	if dir == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return "."
		}
	}
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output()
	if err == nil {
		if top := strings.TrimSpace(string(out)); top != "" {
			return top
		}
	}
	return dir
}

func gitChangedPaths(root string) ([]string, error) {
	out, err := exec.Command("git", "-C", root, "status", "--porcelain").Output()
	if err != nil {
		return nil, err
	}
	var paths []string
	for line := range strings.SplitSeq(string(out), "\n") {
		if len(line) < 4 {
			continue
		}
		p := strings.TrimSpace(line[3:])
		if _, after, ok := strings.Cut(p, " -> "); ok {
			p = strings.TrimSpace(after)
		}
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

func runPlannedChecks(root string, plan Plan) []string {
	var failures []string

	if plan.NeedsArch {
		if msg := checkArch(root); msg != "" {
			failures = append(failures, msg)
		}
	}
	if plan.NeedsGoChecks {
		if msg := checkWire(root); msg != "" {
			failures = append(failures, msg)
		}
		if msg := runCmd(root, "golangci-lint run ./...", "golangci-lint", "run", "./..."); msg != "" {
			failures = append(failures, msg)
		}
		if msg := checkDeadcode(root); msg != "" {
			failures = append(failures, msg)
		}
	}
	if len(plan.ChangedPkgs) > 0 {
		args := append([]string{"test", "-count=1"}, plan.ChangedPkgs...)
		label := "go test " + strings.Join(plan.ChangedPkgs, " ")
		if msg := runCmd(root, label, "go", args...); msg != "" {
			failures = append(failures, msg)
		}
	}
	return failures
}

func checkArch(root string) string {
	report, err := arch.Check(root, "docs/arch.yaml")
	if err != nil {
		return fmt.Sprintf("=== arch check ===\n%v", err)
	}
	if report.OK {
		return ""
	}
	var b strings.Builder
	b.WriteString("=== arch check ===\n")
	for _, d := range report.Diagnostics {
		fmt.Fprintf(&b, "[%s] %s: %s\n", d.Code, d.Subject, d.Message)
		if d.FixHint != "" {
			fmt.Fprintf(&b, "  fix: %s\n", d.FixHint)
		}
	}
	return strings.TrimSpace(b.String())
}

func checkWire(root string) string {
	pkgs, err := shared.DiscoverWirePackages(root)
	if err != nil {
		return fmt.Sprintf("=== wire check ===\n%v", err)
	}
	if len(pkgs) == 0 {
		return ""
	}
	args := []string{"tool", "github.com/google/wire/cmd/wire", "diff"}
	for _, p := range pkgs {
		if p == "." {
			args = append(args, ".")
		} else {
			args = append(args, "./"+p)
		}
	}
	return runCmd(root, "wire diff", "go", args...)
}

func checkDeadcode(root string) string {
	cmd := exec.Command("go", "tool", "deadcode", "-test", "./...")
	cmd.Dir = root
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	trimmed := strings.TrimSpace(out.String())
	if err != nil || trimmed != "" {
		return fmt.Sprintf("=== deadcode ===\n%s\nfix: Remove unreachable functions or wire them into a reachable entrypoint/test.", trimmed)
	}
	return ""
}

func runCmd(root, label, bin string, args ...string) string {
	cmd := exec.Command(bin, args...)
	cmd.Dir = root
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return fmt.Sprintf("=== %s (%v) ===\n%s", label, err, strings.TrimSpace(out.String()))
	}
	return ""
}
