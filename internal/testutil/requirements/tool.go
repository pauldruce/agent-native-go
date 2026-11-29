package requirements

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/dependencies"
)

// RequireTool resolves an external toolchain dependency from the central catalog.
// In CI environments, missing dependencies fail immediately (t.Fatalf).
// In local environments, missing dependencies skip the test (t.Skipf).
func RequireTool(t *testing.T, toolID, version string) string {
	t.Helper()

	res := dependencies.Resolve(toolID, version)
	if res.Found {
		return res.BinaryPath
	}

	if IsCI() {
		t.Fatalf("required tool %s (%s) not found in CI environment (checked paths: %v)", toolID, version, res.CheckedPaths)
	} else {
		t.Skipf("skipping test: required tool %s (%s) not found locally", toolID, version)
	}
	return ""
}

// WithTool prepends an ephemeral test directory containing an alias shim for canonicalName
// pointing to targetBinaryPath onto PATH via t.Setenv. On Windows, a batch script (.cmd) is
// created; on Unix systems, a symlink is generated.
func WithTool(t *testing.T, canonicalName, targetBinaryPath string) string {
	t.Helper()

	tempDir := t.TempDir()

	if runtime.GOOS == "windows" {
		base := strings.TrimSuffix(canonicalName, filepath.Ext(canonicalName))
		cmdPath := filepath.Join(tempDir, base+".cmd")
		script := fmt.Sprintf("@echo off\r\n\"%s\" %%*\r\n", targetBinaryPath)
		if err := os.WriteFile(cmdPath, []byte(script), 0755); err != nil {
			t.Fatalf("failed to create alias script for %s: %v", canonicalName, err)
		}
	} else {
		aliasPath := filepath.Join(tempDir, canonicalName)
		if err := os.Symlink(targetBinaryPath, aliasPath); err != nil {
			t.Fatalf("failed to create symlink alias for %s -> %s: %v", canonicalName, targetBinaryPath, err)
		}
	}

	origPath := os.Getenv("PATH")
	var newPath string
	if origPath == "" {
		newPath = tempDir
	} else {
		newPath = fmt.Sprintf("%s%c%s", tempDir, os.PathListSeparator, origPath)
	}

	t.Setenv("PATH", newPath)
	return newPath
}

// WithToolVersion resolves a catalogued tool version and establishes an ephemeral PATH shim
// under canonicalName for the duration of the test.
func WithToolVersion(t *testing.T, canonicalName, toolID, version string) string {
	t.Helper()

	binPath := RequireTool(t, toolID, version)
	return WithTool(t, canonicalName, binPath)
}
