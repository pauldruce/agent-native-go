package dependencies_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pauldruce/agent-native-go/internal/dependencies"
)

func TestResolveEnvOverride(t *testing.T) {
	tempDir := t.TempDir()
	fakeBin := filepath.Join(tempDir, "fake-matlab")
	if runtime.GOOS == "windows" {
		fakeBin += ".cmd"
		require.NoError(t, os.WriteFile(fakeBin, []byte("@echo off\r\n"), 0755))
	} else {
		require.NoError(t, os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0755))
	}

	t.Setenv("MATLAB_R2099A_BIN", fakeBin)
	res := dependencies.Resolve("matlab", "R2099a")
	if !res.Found {
		t.Fatalf("expected tool to be found via env override")
	}
	if res.Source != "env" {
		t.Fatalf("expected source 'env', got: %s", res.Source)
	}
	if res.BinaryPath != fakeBin {
		t.Fatalf("expected path %s, got: %s", fakeBin, res.BinaryPath)
	}
}

func TestResolveMissingTool(t *testing.T) {
	res := dependencies.Resolve("nonexistent_tool_xyz", "v1.0")
	if res.Found {
		t.Fatalf("expected nonexistent tool not to be found")
	}
	if res.Source != "missing" {
		t.Fatalf("expected source 'missing', got: %s", res.Source)
	}
}

func TestResolveAll(t *testing.T) {
	all := dependencies.ResolveAll()
	if len(all) == 0 {
		t.Fatalf("expected ResolveAll to return catalogued tools")
	}

	foundMatlab := false
	foundClaude := false
	foundAgy := false
	for _, tool := range all {
		switch tool.ToolID {
		case "matlab":
			foundMatlab = true
		case "claude":
			foundClaude = true
		case "agy":
			foundAgy = true
		}
	}
	if !foundMatlab || !foundClaude || !foundAgy {
		t.Fatalf("expected matlab, claude, and agy in ResolveAll results")
	}
}

func TestResolveDefaultPath(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("skipping darwin default path test on non-darwin OS")
	}

	res := dependencies.Resolve("matlab", "R2025a")
	if !res.Found {
		t.Skip("MATLAB R2025a not installed in default path, skipping")
	}
	if !strings.Contains(res.BinaryPath, "MATLAB_R2025a.app") {
		t.Fatalf("unexpected binary path: %s", res.BinaryPath)
	}
	if res.Source != "default-path" {
		t.Fatalf("expected source 'default-path', got: %s", res.Source)
	}
}
