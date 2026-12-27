package dependencies_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pauldruce/agent-native-go/internal/dependencies"
)

func writeFakeBinary(t *testing.T, dir, name string) string {
	t.Helper()
	fakeBin := filepath.Join(dir, name)
	script := "#!/bin/sh\n"
	if runtime.GOOS == "windows" {
		fakeBin += ".cmd"
		script = "@echo off\r\n"
	}
	require.NoError(t, os.WriteFile(fakeBin, []byte(script), 0755))
	return fakeBin
}

func TestResolveEnvOverride(t *testing.T) {
	fakeBin := writeFakeBinary(t, t.TempDir(), "fake-matlab")

	t.Setenv("MATLAB_R2099A_BIN", fakeBin)
	res := dependencies.Resolve("matlab", "R2099a")
	require.True(t, res.Found, "expected tool to be found via env override")
	assert.Equal(t, "env", res.Source)
	assert.Equal(t, fakeBin, res.BinaryPath)
}

func TestResolveMissingTool(t *testing.T) {
	res := dependencies.Resolve("nonexistent_tool_xyz", "v1.0")
	assert.False(t, res.Found, "expected nonexistent tool not to be found")
	assert.Equal(t, "missing", res.Source)
}

func TestResolveAll(t *testing.T) {
	all := dependencies.ResolveAll()
	require.NotEmpty(t, all, "expected ResolveAll to return catalogued tools")

	ids := make([]string, 0, len(all))
	for _, tool := range all {
		ids = append(ids, tool.ToolID)
	}
	assert.Contains(t, ids, "matlab")
	assert.Contains(t, ids, "claude")
	assert.Contains(t, ids, "agy")
}

func TestResolveDefaultPath(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("skipping darwin default path test on non-darwin OS")
	}

	res := dependencies.Resolve("matlab", "R2025a")
	if !res.Found {
		t.Skip("MATLAB R2025a not installed in default path, skipping")
	}
	assert.Contains(t, res.BinaryPath, "MATLAB_R2025a.app")
	assert.Equal(t, "default-path", res.Source)
}
