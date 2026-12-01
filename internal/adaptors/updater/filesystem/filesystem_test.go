package filesystem_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/adaptors/updater/filesystem"
)

func TestOSFileSystem_StageAndReplace(t *testing.T) {
	tmpDir := t.TempDir()
	staging := filepath.Join(tmpDir, "staging")
	target := filepath.Join(tmpDir, "target")

	fs := filesystem.New()
	if err := fs.StageVersion(staging, "2.0.0"); err != nil {
		t.Fatalf("StageVersion failed: %v", err)
	}

	verBytes, err := os.ReadFile(filepath.Join(staging, "version.txt"))
	if err != nil || string(verBytes) != "2.0.0" {
		t.Fatalf("unexpected staged version: %s (err: %v)", string(verBytes), err)
	}

	if err := fs.Replace(staging, target); err != nil {
		t.Fatalf("Replace failed: %v", err)
	}

	targetBytes, err := os.ReadFile(filepath.Join(target, "version.txt"))
	if err != nil || string(targetBytes) != "2.0.0" {
		t.Fatalf("unexpected target version after replace: %s (err: %v)", string(targetBytes), err)
	}
}

func TestOSFileSystem_ReplaceExistingAndRollback(t *testing.T) {
	tmpDir := t.TempDir()
	staging := filepath.Join(tmpDir, "staging")
	target := filepath.Join(tmpDir, "target")
	fs := filesystem.New()

	if err := os.MkdirAll(target, 0755); err != nil {
		t.Fatalf("MkdirAll target failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(target, "version.txt"), []byte("1.0.0"), 0644); err != nil {
		t.Fatalf("WriteFile target failed: %v", err)
	}
	if err := fs.StageVersion(staging, "2.0.0"); err != nil {
		t.Fatalf("StageVersion failed: %v", err)
	}

	if err := fs.Replace(staging, target); err != nil {
		t.Fatalf("Replace existing failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(target, "version.txt"))
	if err != nil || string(got) != "2.0.0" {
		t.Fatalf("expected target 2.0.0, got %q (err: %v)", string(got), err)
	}
	if _, err := os.Stat(target + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("expected backup dir to be removed, stat err: %v", err)
	}

	missingStaging := filepath.Join(tmpDir, "does-not-exist")
	if err := fs.Replace(missingStaging, target); err == nil {
		t.Fatal("expected error when staging directory does not exist")
	}
	gotAfterRollback, err := os.ReadFile(filepath.Join(target, "version.txt"))
	if err != nil || string(gotAfterRollback) != "2.0.0" {
		t.Fatalf("expected target 2.0.0 after rollback, got %q (err: %v)", string(gotAfterRollback), err)
	}
	if _, err := os.Stat(target + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("expected no leftover backup dir after rollback, stat err: %v", err)
	}
}
