// +ci:requires claude
package claudecode_test

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/adaptors/external/claudecode"
	"github.com/pauldruce/agent-native-go/internal/testutil/requirements"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestClaudeClientIntegration verifies Claude Code CLI client execution and version fidelity.
func TestClaudeClientIntegration(t *testing.T) {
	binPath := requirements.RequireTool(t, "claude", "latest")
	if binPath == "" {
		t.SkipNow()
	}

	client := claudecode.NewClient()
	ver, err := client.Version(context.Background())
	require.NoError(t, err)
	assert.NotEmpty(t, strings.TrimSpace(ver))

	// Verify client respects PATH shimming
	requirements.WithToolVersion(t, "claude", "claude", "latest")
	shimmedPath, err := exec.LookPath("claude")
	require.NoError(t, err)

	shimmedClient := claudecode.NewClientWithPath(shimmedPath)
	shimmedVer, err := shimmedClient.Version(context.Background())
	require.NoError(t, err)
	assert.Equal(t, ver, shimmedVer)
}

func TestClaudeClient_MissingExecutable(t *testing.T) {
	client := claudecode.NewClientWithPath("/nonexistent/bin/path/claude_xyz_99")
	_, err := client.Version(context.Background())
	require.Error(t, err)
}
