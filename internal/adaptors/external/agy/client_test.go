package agy_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/adaptors/external/agy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClient_ResolveBinary_EnvOverride(t *testing.T) {
	dir := t.TempDir()
	fakeBin := filepath.Join(dir, "agy")
	if runtime.GOOS == "windows" {
		fakeBin += ".exe"
	}
	require.NoError(t, os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0755))

	t.Setenv("AGY_LATEST_BIN", fakeBin)
	resolved, err := agy.NewClient().ResolveBinary()
	require.NoError(t, err)
	assert.Equal(t, fakeBin, resolved)
}

func TestClient_Prompt_SuccessAndError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script test only runs on POSIX")
	}

	dir := t.TempDir()
	fakeBin := filepath.Join(dir, "agy")
	script := "#!/bin/sh\nif [ \"$2\" = \"fail\" ]; then\n  echo \"boom\"\n  exit 1\nfi\necho \"42\"\n"
	require.NoError(t, os.WriteFile(fakeBin, []byte(script), 0755))

	t.Setenv("AGY_LATEST_BIN", fakeBin)
	client := agy.NewClient()

	out, err := client.Prompt(context.Background(), "21+21")
	require.NoError(t, err)
	assert.Equal(t, "42", out)

	_, err = client.Prompt(context.Background(), "fail")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "agy execution error")
}

func TestClient_Prompt_MissingExecutable(t *testing.T) {
	t.Setenv("AGY_LATEST_BIN", filepath.Join(t.TempDir(), "missing-agy"))
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())

	_, err := agy.NewClient().Prompt(context.Background(), "1+1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}
