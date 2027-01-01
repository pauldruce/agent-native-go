package filesystem_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pauldruce/agent-native-go/internal/adaptors/updater/filesystem"
)

func TestOSFileSystem_StageAndReplace(t *testing.T) {
	tmpDir := t.TempDir()
	staging := filepath.Join(tmpDir, "staging")
	target := filepath.Join(tmpDir, "target")

	fs := filesystem.New()
	require.NoError(t, fs.StageVersion(staging, "2.0.0"))

	verBytes, err := os.ReadFile(filepath.Join(staging, "version.txt"))
	require.NoError(t, err)
	assert.Equal(t, "2.0.0", string(verBytes))

	require.NoError(t, fs.Replace(staging, target))

	targetBytes, err := os.ReadFile(filepath.Join(target, "version.txt"))
	require.NoError(t, err)
	assert.Equal(t, "2.0.0", string(targetBytes))
}

func TestOSFileSystem_ReplaceExistingAndRollback(t *testing.T) {
	tmpDir := t.TempDir()
	staging := filepath.Join(tmpDir, "staging")
	target := filepath.Join(tmpDir, "target")
	fs := filesystem.New()

	require.NoError(t, os.MkdirAll(target, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(target, "version.txt"), []byte("1.0.0"), 0644))
	require.NoError(t, fs.StageVersion(staging, "2.0.0"))

	require.NoError(t, fs.Replace(staging, target))
	got, err := os.ReadFile(filepath.Join(target, "version.txt"))
	require.NoError(t, err)
	assert.Equal(t, "2.0.0", string(got))

	_, err = os.Stat(target + ".bak")
	require.ErrorIs(t, err, os.ErrNotExist)

	missingStaging := filepath.Join(tmpDir, "does-not-exist")
	require.Error(t, fs.Replace(missingStaging, target))

	gotAfterRollback, err := os.ReadFile(filepath.Join(target, "version.txt"))
	require.NoError(t, err)
	assert.Equal(t, "2.0.0", string(gotAfterRollback))

	_, err = os.Stat(target + ".bak")
	require.ErrorIs(t, err, os.ErrNotExist)
}
