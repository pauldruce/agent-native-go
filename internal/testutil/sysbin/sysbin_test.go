package sysbin_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pauldruce/agent-native-go/internal/testutil/sysbin"
)

func TestRepoRoot(t *testing.T) {
	root := sysbin.RepoRoot(t)
	_, err := os.Stat(filepath.Join(root, "go.mod"))
	require.NoError(t, err, "expected go.mod at repo root %q", root)
}

func TestIsStale(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "app")
	srcDirA := filepath.Join(tmp, "cmd")
	srcDirB := filepath.Join(tmp, "internal")
	require.NoError(t, os.MkdirAll(srcDirA, 0755))
	require.NoError(t, os.MkdirAll(srcDirB, 0755))

	assert.True(t, sysbin.IsStale(bin, srcDirA, srcDirB), "expected missing binary to be reported stale")

	require.NoError(t, os.WriteFile(bin, []byte("bin"), 0644))
	srcA := filepath.Join(srcDirA, "main.go")
	srcB := filepath.Join(srcDirB, "lib.go")
	require.NoError(t, os.WriteFile(srcA, []byte("package main"), 0644))
	require.NoError(t, os.WriteFile(srcB, []byte("package internal"), 0644))

	now := time.Now()
	older := now.Add(-10 * time.Second)
	newer := now.Add(10 * time.Second)
	require.NoError(t, os.Chtimes(srcA, older, older))
	require.NoError(t, os.Chtimes(srcB, older, older))
	require.NoError(t, os.Chtimes(bin, now, now))

	assert.False(t, sysbin.IsStale(bin, srcDirA, srcDirB), "expected binary newer than all sources to not be stale")

	require.NoError(t, os.Chtimes(srcB, newer, newer))
	assert.True(t, sysbin.IsStale(bin, srcDirA, srcDirB), "expected binary older than second source dir to be reported stale")
}
