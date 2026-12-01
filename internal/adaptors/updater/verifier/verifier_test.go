package verifier_test

import (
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
}
