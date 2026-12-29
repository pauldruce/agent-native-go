// Convention: each cohesive CI domain command group lives in its own `internal/tools/ci/<pkg>`
// package exporting `NewCmd() *cobra.Command` (with nested verb subcommands, no hollow wrapper
// packages) and at least one co-located `*_test.go`. Enforced by `conventions_test.go`.
package main

import (
	"github.com/pauldruce/agent-native-go/internal/tools/ci/affected"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/arch"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/build"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/checkapi"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/codegen"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/doctor"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/housekeeping"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/plan"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/postbuild"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/precommit"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/specs"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/stophook"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/wire"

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
		affected.NewCmd(),
		arch.NewCmd(),
		build.NewCmd(),
		checkapi.NewCmd(),
		codegen.NewCmd(),
		doctor.NewCmd(),
		housekeeping.NewCmd(),
		plan.NewCmd(),
		postbuild.NewCmd(),
		precommit.NewCmd(),
		specs.NewCmd(),
		stophook.NewCmd(),
		wire.NewCmd(),
	)

	return cmd
}
