package stophook_test

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/stophook"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlanChecks(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		p := stophook.PlanChecks(nil)
		assert.False(t, p.NeedsArch)
		assert.False(t, p.NeedsGoChecks)
		assert.Empty(t, p.ChangedPkgs)
	})

	t.Run("docs only", func(t *testing.T) {
		p := stophook.PlanChecks([]string{"docs/architecture.md", "README.md"})
		assert.True(t, p.NeedsArch)
		assert.False(t, p.NeedsGoChecks)
		assert.Empty(t, p.ChangedPkgs)
	})

	t.Run("go files with exclusions", func(t *testing.T) {
		p := stophook.PlanChecks([]string{
			"internal/adaptors/calculator/basic/basic.go",
			"internal/adaptors/external/matlab/client.go",
			"internal/tools/ci/root.go",
		})
		assert.True(t, p.NeedsArch)
		assert.True(t, p.NeedsGoChecks)
		assert.Equal(t, []string{"./internal/adaptors/calculator/basic"}, p.ChangedPkgs)
	})
}

func TestRun_FastExits(t *testing.T) {
	assert.Empty(t, stophook.Run(stophook.Input{TerminationReason: "MAX_INVOCATIONS"}).Decision)
	assert.Empty(t, stophook.Run(stophook.Input{TerminationReason: "NO_TOOL_CALL", ExecutionNum: 3}).Decision)

	tmp := t.TempDir()
	require.NoError(t, exec.Command("git", "-C", tmp, "init", "-q").Run())
	out := stophook.Run(stophook.Input{TerminationReason: "NO_TOOL_CALL", CWD: tmp})
	assert.Empty(t, out.Decision)
}

func TestNewCmd_JSONContract(t *testing.T) {
	tmp := t.TempDir()
	require.NoError(t, exec.Command("git", "-C", tmp, "init", "-q").Run())

	cmd := stophook.NewCmd()
	cmd.SetIn(strings.NewReader(`{"terminationReason":"NO_TOOL_CALL","executionNum":0,"cwd":"` + tmp + `"}`))
	var outBuf bytes.Buffer
	cmd.SetOut(&outBuf)

	require.NoError(t, cmd.Execute())

	var out stophook.Output
	require.NoError(t, json.Unmarshal(outBuf.Bytes(), &out))
	assert.Empty(t, out.Decision)
}
