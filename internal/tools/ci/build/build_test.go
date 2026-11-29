package build_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/build"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCrossCompileInDir_ZeroBinarySkipsCleanly(t *testing.T) {
	tmp := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/libonly\n\ngo 1.26.0\n"), 0644))
	libDir := filepath.Join(tmp, "pkg", "math")
	require.NoError(t, os.MkdirAll(libDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(libDir, "add.go"), []byte("package math\nfunc Add(a, b int) int { return a + b }\n"), 0644))

	err := build.CrossCompileInDir(tmp, "1.0.0", "dist")
	require.NoError(t, err)
	_, statErr := os.Stat(filepath.Join(tmp, "dist", "checksums.sha256"))
	assert.Error(t, statErr, "zero-binary modules should skip checksums and artifacts")
}

func TestCrossCompileInDir_DuplicateBasenameErrors(t *testing.T) {
	tmp := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/dup\n\ngo 1.26.0\n"), 0644))
	for _, rel := range []string{"cmd/app", "apps/app"} {
		d := filepath.Join(tmp, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(d, 0755))
		require.NoError(t, os.WriteFile(filepath.Join(d, "main.go"), []byte("package main\nfunc main() {}\n"), 0644))
	}

	err := build.CrossCompileInDir(tmp, "1.0.0", "dist")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate")
}

func TestCrossCompileInDir_DiscoversAndBuildsRootBinary(t *testing.T) {
	tmp := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/singletool\n\ngo 1.26.0\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "main.go"), []byte("package main\nvar Version = \"dev\"\nfunc main() {}\n"), 0644))

	err := build.CrossCompileInDir(tmp, "1.2.3", "dist")
	require.NoError(t, err)

	checksums, err := os.ReadFile(filepath.Join(tmp, "dist", "checksums.sha256"))
	require.NoError(t, err)
	assert.Contains(t, string(checksums), "singletool-linux-amd64")
	assert.Contains(t, string(checksums), "singletool-darwin-arm64")
	assert.Contains(t, string(checksums), "singletool-darwin-amd64")
	assert.Contains(t, string(checksums), "singletool-windows-amd64.exe")
}
