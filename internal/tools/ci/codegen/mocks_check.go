package codegen

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"

	"github.com/spf13/cobra"
)

// NewMocksCheckCmd constructs the `ci mocks-check` subcommand.
func NewMocksCheckCmd() *cobra.Command {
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

// CheckMocks regenerates mocks into a temporary directory and verifies the workspace matches byte-for-byte.
func CheckMocks(root string) error {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve root %s: %w", root, err)
	}
	cfgBytes, err := os.ReadFile(filepath.Join(absRoot, ".mockery.yml"))
	if err != nil {
		return fmt.Errorf("read .mockery.yml: %w", err)
	}

	tmpDir, err := os.MkdirTemp(absRoot, ".mocks-check-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }() //nolint:errcheck // best-effort temp cleanup

	targetDir := filepath.ToSlash(tmpDir) + "/{{.InterfaceDirRelative}}"
	rewritten := strings.ReplaceAll(string(cfgBytes), "{{.InterfaceDir}}", targetDir)
	if rewritten == string(cfgBytes) {
		return fmt.Errorf(".mockery.yml does not contain {{.InterfaceDir}}; refusing to run mockery against live workspace")
	}
	tmpCfg := filepath.Join(tmpDir, ".mockery.yml")
	if err := os.WriteFile(tmpCfg, []byte(rewritten), 0644); err != nil {
		return fmt.Errorf("write temp mockery config: %w", err)
	}

	cmd := exec.Command("go", "tool", "github.com/vektra/mockery/v3", "--config", tmpCfg, "--log-level", "error")
	cmd.Dir = absRoot
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("mockery failed (%w): %s", err, strings.TrimSpace(out.String()))
	}

	existing, err := CleanGenerated(absRoot, CleanOptions{Mocks: true, DryRun: true})
	if err != nil {
		return err
	}
	seen := make(map[string]bool, len(existing))
	var drifts []string
	err = filepath.WalkDir(tmpDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || d.Name() != "mockery_mocks_test.go" {
			return walkErr
		}
		rel, relErr := filepath.Rel(tmpDir, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		seen[rel] = true

		expected, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		actual, actualErr := os.ReadFile(filepath.Join(absRoot, filepath.FromSlash(rel)))
		if actualErr != nil {
			drifts = append(drifts, fmt.Sprintf("%s (missing)", rel))
		} else if !bytes.Equal(bytes.ReplaceAll(actual, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(expected, []byte("\r\n"), []byte("\n"))) {
			drifts = append(drifts, fmt.Sprintf("%s (stale or hand-edited)", rel))
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, rel := range existing {
		if !seen[rel] {
			drifts = append(drifts, fmt.Sprintf("%s (orphaned)", rel))
		}
	}
	sort.Strings(drifts)
	if len(drifts) > 0 {
		return fmt.Errorf("generated mocks are out of date or hand-edited:\n  - %s\nfix: Run 'mise run mocks:generate' — never hand-edit mockery_mocks_test.go", strings.Join(drifts, "\n  - "))
	}
	return nil
}
