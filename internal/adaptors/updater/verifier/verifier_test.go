package verifier_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pauldruce/agent-native-go/internal/adaptors/updater/verifier"
)

func TestVerifier(t *testing.T) {
	v := verifier.New()

	t.Run("valid version", func(t *testing.T) {
		require.NoError(t, v.VerifyVersion("1.0.0"))
	})

	t.Run("blank version", func(t *testing.T) {
		require.Error(t, v.VerifyVersion("  "))
	})
}
