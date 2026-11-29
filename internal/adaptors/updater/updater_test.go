package updater_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/adaptors/updater"
)

func TestApplyUpdate(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "updater-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	staging := filepath.Join(tempDir, "staging")
	target := filepath.Join(tempDir, "app-installed")

	if err := os.MkdirAll(staging, 0755); err != nil {
		t.Fatalf("failed to create staging dir: %v", err)
	}

	if err := os.MkdirAll(target, 0755); err != nil {
		t.Fatalf("failed to create target dir: %v", err)
	}
	_ = os.WriteFile(filepath.Join(target, "version.txt"), []byte("v1.0.0"), 0644)

	targetVersion := "v2.0.0"
	if err := updater.ApplyUpdate(staging, target, targetVersion); err != nil {
		t.Fatalf("ApplyUpdate failed: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(target, "version.txt"))
	if err != nil {
		t.Fatalf("failed to read updated version: %v", err)
	}
	if string(data) != targetVersion {
		t.Fatalf("expected %s, got %s", targetVersion, string(data))
	}
}
