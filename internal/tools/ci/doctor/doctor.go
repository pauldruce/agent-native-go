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

	var writeErr error
	writeln := func(args ...any) {
		if writeErr != nil {
			return
		}
		_, writeErr = fmt.Fprintln(w, args...)
	}
	writef := func(format string, args ...any) {
		if writeErr != nil {
			return
		}
		_, writeErr = fmt.Fprintf(w, format, args...)
	}

	writeln("External Toolchain Diagnostic Report:")
	writeln(strings.Repeat("-", 70))

	foundCount := 0
	missingCount := 0

	for _, tool := range resolved {
		if tool.Found {
			foundCount++
			writef("  ✓  %-8s %-9s -> %s (%s)\n", tool.ToolID, fmt.Sprintf("(%s)", tool.Version), tool.BinaryPath, tool.Source)
		} else {
			missingCount++
			writef("  ✗  %-8s %-9s -> NOT FOUND\n", tool.ToolID, fmt.Sprintf("(%s)", tool.Version))
			if len(tool.CheckedPaths) > 0 {
				writeln("       Checked:")
				for _, p := range tool.CheckedPaths {
					writef("         - %s\n", p)
				}
			}
			envVar := fmt.Sprintf("%s_%s_BIN", strings.ToUpper(tool.ToolID), strings.ToUpper(tool.Version))
			writef("       Resolution: set %s=/path/to/bin or place versioned binary on PATH\n", envVar)
		}
	}

	writeln(strings.Repeat("-", 70))
	writef("Status: %d available, %d missing\n", foundCount, missingCount)

	if writeErr != nil {
		return fmt.Errorf("write diagnostics: %w", writeErr)
	}
	if strict && missingCount > 0 {
		return fmt.Errorf("%d external dependencies are missing", missingCount)
	}

	return nil
}
