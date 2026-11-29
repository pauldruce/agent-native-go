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
