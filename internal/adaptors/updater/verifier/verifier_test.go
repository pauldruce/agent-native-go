package verifier_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/adaptors/updater/verifier"
)

func TestVerifier(t *testing.T) {
	v := verifier.New()

	if err := v.VerifyVersion("1.0.0"); err != nil {
		t.Errorf("expected valid version, got error: %v", err)
	}

	if err := v.VerifyVersion("  "); err == nil {
		t.Error("expected error for empty version, got nil")
	}

	tmpDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmpDir, "version.txt"), []byte("3.1.4\n"), 0644)

	ver, err := v.ReadStagedVersion(tmpDir)
	if err != nil || ver != "3.1.4" {
		t.Errorf("ReadStagedVersion = (%q, %v); want (\"3.1.4\", nil)", ver, err)
	}

	_, err = v.ReadStagedVersion(filepath.Join(tmpDir, "nonexistent"))
	if err == nil {
		t.Error("expected error for missing version file, got nil")
	}
}
