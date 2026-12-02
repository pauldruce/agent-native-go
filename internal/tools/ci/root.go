package main

import (
	"github.com/pauldruce/agent-native-go/internal/tools/ci/affected"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/arch"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/build"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/checkapi"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/codegen"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/depsinject"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/doctor"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/plan"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/postbuild"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/precommit"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/stophook"

	"github.com/spf13/cobra"
)

// NewRootCmd constructs the primary root CLI command and registers all subcommands.
func NewRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ci",
		Short: "CI/CD orchestration toolchain for testing, linting, and building",
		Long: `CI/CD orchestration toolchain for TeamCity, GitHub Actions, GitLab CI,
and local developer workflows.

Standard toolchain commands (golangci-lint, go test) are orchestrated via mise.
Custom logic requiring AST analysis or CI coordination is handled here.`,
		SilenceUsage: true,
	}

	cmd.PersistentFlags().String("base-ref", "", "Target git base ref (defaults to CI environment variable or 'main')")

	cmd.AddCommand(
		arch.NewCmd(),
		plan.NewCmd(),
		checkapi.NewCmd(),
		affected.NewCmd(),
		affected.NewTestCmd(),
		build.NewCmd(),
		postbuild.NewCmd(),
		doctor.NewCmd(),
		depsinject.NewWireCmd(),
		depsinject.NewWireCheckCmd(),
		codegen.NewCleanCmd(),
		codegen.NewMocksCheckCmd(),
		precommit.NewCmd(),
		stophook.NewCmd(),
	)

	return cmd
}
