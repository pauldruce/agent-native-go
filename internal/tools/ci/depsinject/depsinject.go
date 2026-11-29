package depsinject

import (
	"bytes"
	"fmt"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
)

func NewWireCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "wire",
		Short: "Regenerate Google Wire dependency injection code for all wireinject packages",
		RunE: func(cmd *cobra.Command, args []string) error {
			return RunWire(shared.FindModuleRoot())
		},
	}
}

func NewWireCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "wire-check",
		Short: "Verify generated wire_gen.go files match their wire.go injectors via wire diff",
		RunE: func(cmd *cobra.Command, args []string) error {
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
