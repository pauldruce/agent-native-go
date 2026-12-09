package wire

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
	"github.com/spf13/cobra"
)

// NewCmd constructs the `ci wire` command group (`wire`, `wire check`).
func NewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "wire",
		Short: "Regenerate or verify Google Wire dependency injection code for all wireinject packages",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return RunWire(shared.FindModuleRoot())
		},
	}
	cmd.AddCommand(newCheckCmd())
	return cmd
}

func newCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Verify generated wire_gen.go files match their wire.go injectors via wire diff",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return RunWireCheck(shared.FindModuleRoot())
		},
	}
}

func wirePackageArgs(root string) ([]string, error) {
	pkgs, err := shared.DiscoverWirePackages(root)
	if err != nil {
		return nil, fmt.Errorf("failed to discover wireinject packages: %w", err)
	}
	args := make([]string, 0, len(pkgs))
	for _, p := range pkgs {
		if p == "." {
			args = append(args, ".")
		} else {
			args = append(args, "./"+p)
		}
	}
	return args, nil
}

// RunWire regenerates wire_gen.go files for all wireinject packages under root.
func RunWire(root string) error {
	pkgArgs, err := wirePackageArgs(root)
	if err != nil {
		return err
	}
	if len(pkgArgs) == 0 {
		fmt.Println("--> No wireinject packages found; skipping wire.")
		return nil
	}
	cmdArgs := append([]string{"tool", "github.com/google/wire/cmd/wire"}, pkgArgs...)
	cmd := exec.Command("go", cmdArgs...)
	cmd.Dir = root
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// RunWireCheck verifies generated wire_gen.go files match their wire.go injectors via wire diff.
func RunWireCheck(root string) error {
	pkgArgs, err := wirePackageArgs(root)
	if err != nil {
		return err
	}
	if len(pkgArgs) == 0 {
		fmt.Println("--> No wireinject packages found; wire-check passed.")
		return nil
	}
	cmdArgs := append([]string{"tool", "github.com/google/wire/cmd/wire", "diff"}, pkgArgs...)
	cmd := exec.Command("go", cmdArgs...)
	cmd.Dir = root
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(out.String())
		if msg == "" {
			return fmt.Errorf("wire diff failed: %w", err)
		}
		return fmt.Errorf("wire diff failed:\n%s", msg)
	}
	if out.Len() > 0 {
		fmt.Print(out.String())
	}
	fmt.Println("  [OK] Wire generated files are up to date.")
	return nil
}
