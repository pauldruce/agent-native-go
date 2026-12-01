package sysbin_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pauldruce/agent-native-go/internal/testutil/sysbin"
)

func TestRepoRoot(t *testing.T) {
	root := sysbin.RepoRoot(t)
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("expected go.mod at repo root %q: %v", root, err)
	}
}

func TestIsStale(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "app")
	srcDirA := filepath.Join(tmp, "cmd")
	srcDirB := filepath.Join(tmp, "internal")
	if err := os.MkdirAll(srcDirA, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(srcDirB, 0755); err != nil {
		t.Fatal(err)
	}

	if !sysbin.IsStale(bin, srcDirA, srcDirB) {
		t.Fatal("expected missing binary to be reported stale")
	}

	if err := os.WriteFile(bin, []byte("bin"), 0644); err != nil {
		t.Fatal(err)
	}
	srcA := filepath.Join(srcDirA, "main.go")
	srcB := filepath.Join(srcDirB, "lib.go")
	if err := os.WriteFile(srcA, []byte("package main"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcB, []byte("package internal"), 0644); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	older := now.Add(-10 * time.Second)
	newer := now.Add(10 * time.Second)
	if err := os.Chtimes(srcA, older, older); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(srcB, older, older); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(bin, now, now); err != nil {
		t.Fatal(err)
	}

	if sysbin.IsStale(bin, srcDirA, srcDirB) {
		t.Fatal("expected binary newer than all sources to not be stale")
	}

	if err := os.Chtimes(srcB, newer, newer); err != nil {
		t.Fatal(err)
	}
	if !sysbin.IsStale(bin, srcDirA, srcDirB) {
		t.Fatal("expected binary older than second source dir to be reported stale")
	}
}
