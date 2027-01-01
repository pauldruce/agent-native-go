package requirements_test

import (
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pauldruce/agent-native-go/internal/testutil/requirements"
)

func clearCIEnv(t *testing.T) {
	t.Helper()
	t.Setenv("CI", "")
	t.Setenv("TEAMCITY_VERSION", "")
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("GITLAB_CI", "")
}

func TestIsCI(t *testing.T) {
	t.Run("UnsetLocally", func(t *testing.T) {
		clearCIEnv(t)
		assert.False(t, requirements.IsCI(), "expected IsCI() to be false when all CI variables are cleared")
	})

	for _, key := range []string{"CI", "TEAMCITY_VERSION", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Run("Set_"+key, func(t *testing.T) {
			clearCIEnv(t)
			t.Setenv(key, "true")
			assert.True(t, requirements.IsCI(), "expected IsCI() to be true when %s is set", key)
		})
	}
}

func TestRequireTool_Found(t *testing.T) {
	goPath, err := exec.LookPath("go")
	require.NoError(t, err, "expected 'go' on PATH")
	t.Setenv("MYTOOL_1_0_BIN", goPath)

	got := requirements.RequireTool(t, "mytool", "1.0")
	assert.Equal(t, goPath, got)
}

func TestRequireTool_SkipLocally(t *testing.T) {
	clearCIEnv(t)
	requirements.RequireTool(t, "nonexistent-tool-xyz", "9.9.9")
	require.Fail(t, "expected RequireTool to skip when tool is missing locally")
}

func TestRequireTool_FailInCI(t *testing.T) {
	if os.Getenv("GO_WANT_REQUIRE_TOOL_CI_FAIL") == "1" {
		requirements.RequireTool(t, "nonexistent-tool-xyz", "9.9.9")
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestRequireTool_FailInCI$")
	cmd.Env = append(os.Environ(), "GO_WANT_REQUIRE_TOOL_CI_FAIL=1", "CI=true")
	out, err := cmd.CombinedOutput()
	require.Error(t, err, "expected RequireTool to fail in CI when tool is missing; output:\n%s", string(out))
	assert.Contains(t, string(out), "required tool nonexistent-tool-xyz (9.9.9) not found in CI environment")
}

func TestWithToolVersion(t *testing.T) {
	goPath, err := exec.LookPath("go")
	require.NoError(t, err, "expected 'go' on PATH")
	t.Setenv("SHIMTOOL_2_0_BIN", goPath)

	requirements.WithToolVersion(t, "custom-go-alias", "shimtool", "2.0")

	shimmedPath, err := exec.LookPath("custom-go-alias")
	require.NoError(t, err, "failed to discover custom-go-alias on shimmed PATH")

	out, err := exec.Command(shimmedPath, "version").CombinedOutput()
	require.NoError(t, err, "failed to execute shimmed binary\nOutput: %s", string(out))
	assert.Contains(t, string(out), "go version")
}
