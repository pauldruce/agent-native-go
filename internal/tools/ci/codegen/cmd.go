package codegen

import (
	"fmt"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
	"github.com/spf13/cobra"
)

// NewCmd constructs the `ci codegen` command group (`clean`, `mocks-check`).
func NewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "codegen",
		Short: "Clean and verify generated Go code (mocks and Wire)",
	}
	cmd.AddCommand(newCleanCmd(), newMocksCheckCmd())
	return cmd
}

func newCleanCmd() *cobra.Command {
	var opts CleanOptions
	cmd := &cobra.Command{
		Use:   "clean",
		Short: "Safely remove header-verified generated Go files (mocks, wire)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			paths, err := CleanGenerated(shared.FindModuleRoot(), opts)
			if err != nil {
				return err
			}
			verb := "Removed"
			if opts.DryRun {
				verb = "Would remove"
			}
			for _, p := range paths {
				fmt.Printf("%s: %s\n", verb, p)
			}
			fmt.Printf("--> %s %d generated file(s).\n", verb, len(paths))
			return nil
		},
	}
	cmd.Flags().BoolVar(&opts.Mocks, "mocks", false, "Clean mockery-generated Go files")
	cmd.Flags().BoolVar(&opts.Wire, "wire", false, "Clean Wire-generated Go files")
	cmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, "Report matching generated files without deleting them")
	return cmd
}

func newMocksCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "mocks-check",
		Short: "Verify co-located mockery_mocks_test.go files match .mockery.yml without hand edits",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := CheckMocks(shared.FindModuleRoot()); err != nil {
				return err
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "  [OK] Generated mocks are up to date.")
			return nil
		},
	}
}
