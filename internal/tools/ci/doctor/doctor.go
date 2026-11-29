package doctor

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"github.com/pauldruce/agent-native-go/internal/dependencies"
)

// NewCmd constructs the doctor command for diagnosing external toolchain availability.
func NewCmd() *cobra.Command {
	var strict bool

	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Inspect and diagnose external toolchain dependencies (MATLAB, Claude, etc.)",
		Long: `Audits the host environment for external toolchains and CLI dependencies
registered in the dependency catalog.

Checks environment variable overrides, PATH, and platform default installation
locations without invoking heavy GUI or long-running processes.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return RunDiagnostics(cmd.OutOrStdout(), strict)
		},
	}

	cmd.Flags().BoolVar(&strict, "strict", false, "Fail with an error code if any catalog dependency is missing")
	return cmd
}

// RunDiagnostics evaluates all catalogued dependencies and renders a human-readable diagnostic report.
func RunDiagnostics(w io.Writer, strict bool) error {
	resolved := dependencies.ResolveAll()

	fmt.Fprintln(w, "External Toolchain Diagnostic Report:")
	fmt.Fprintln(w, strings.Repeat("-", 70))

	foundCount := 0
	missingCount := 0

	for _, tool := range resolved {
		if tool.Found {
			foundCount++
			fmt.Fprintf(w, "  ✓  %-8s %-9s -> %s (%s)\n", tool.ToolID, fmt.Sprintf("(%s)", tool.Version), tool.BinaryPath, tool.Source)
		} else {
			missingCount++
			fmt.Fprintf(w, "  ✗  %-8s %-9s -> NOT FOUND\n", tool.ToolID, fmt.Sprintf("(%s)", tool.Version))
			if len(tool.CheckedPaths) > 0 {
				fmt.Fprintln(w, "       Checked:")
				for _, p := range tool.CheckedPaths {
					fmt.Fprintf(w, "         - %s\n", p)
				}
			}
			envVar := fmt.Sprintf("%s_%s_BIN", strings.ToUpper(tool.ToolID), strings.ToUpper(tool.Version))
			fmt.Fprintf(w, "       Resolution: set %s=/path/to/bin or place versioned binary on PATH\n", envVar)
		}
	}

	fmt.Fprintln(w, strings.Repeat("-", 70))
	fmt.Fprintf(w, "Status: %d available, %d missing\n", foundCount, missingCount)

	if strict && missingCount > 0 {
		return fmt.Errorf("%d external dependencies are missing", missingCount)
	}

	return nil
}
