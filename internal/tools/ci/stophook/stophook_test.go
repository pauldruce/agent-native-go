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
		assert.False(t, p.NeedsMocksCheck)
		assert.Empty(t, p.ChangedPkgs)
	})

	t.Run("docs only", func(t *testing.T) {
		p := stophook.PlanChecks([]string{"docs/architecture.md", "README.md"})
		assert.True(t, p.NeedsArch)
		assert.False(t, p.NeedsGoChecks)
		assert.False(t, p.NeedsMocksCheck)
		assert.Empty(t, p.ChangedPkgs)
	})

	t.Run("cmd go file skips mocks check", func(t *testing.T) {
		p := stophook.PlanChecks([]string{"cmd/worker/main.go"})
		assert.True(t, p.NeedsArch)
		assert.True(t, p.NeedsGoChecks)
		assert.False(t, p.NeedsMocksCheck)
	})

	t.Run("go files with exclusions", func(t *testing.T) {
		p := stophook.PlanChecks([]string{
			"internal/adaptors/calculator/basic/basic.go",
			"internal/adaptors/external/matlab/client.go",
			"internal/tools/ci/root.go",
		})
		assert.True(t, p.NeedsArch)
		assert.True(t, p.NeedsGoChecks)
		assert.True(t, p.NeedsMocksCheck)
		assert.Equal(t, []string{"./internal/adaptors/calculator/basic"}, p.ChangedPkgs)
	})
}

func TestReviewTriggers(t *testing.T) {
	assert.Empty(t, stophook.ReviewTriggers([]string{"cmd/worker/main.go"}, "+++ b/cmd/worker/main.go\n+var x = 1\n"))
	assert.Contains(t, stophook.ReviewTriggers([]string{"cmd/worker/main.go"}, "+++ b/cmd/worker/main.go\n+_ = f() //nolint:errcheck // ok\n"), "new override directive")
	assert.Contains(t, stophook.ReviewTriggers([]string{"internal/entities/big.go"}, "+++ b/internal/entities/big.go\n+// +ci:ignore FILE_SIZE // table\n"), "new override directive")
	assert.Contains(t, stophook.ReviewTriggers([]string{"internal/tools/ci/arch/check.go"}, ""), "harness/policy files changed")
	assert.Contains(t, stophook.ReviewTriggers([]string{"internal/usecases/app/app_test.go"}, "+++ b/internal/usecases/app/app_test.go\n+// +ci:spec CALC-001\n"), "spec-linked test changed without updating docs/specs/")
	assert.Empty(t, stophook.ReviewTriggers([]string{"internal/usecases/app/app_test.go", "docs/specs/calculator.md"}, "+++ b/internal/usecases/app/app_test.go\n+// +ci:spec CALC-001\n"))

	var bigGen strings.Builder
	bigGen.WriteString("+++ b/internal/usecases/app/mockery_mocks_test.go\n")
	for range 120 {
		bigGen.WriteString("+func mockLine() {}\n")
	}
	assert.Empty(t, stophook.ReviewTriggers([]string{"internal/usecases/app/mockery_mocks_test.go"}, bigGen.String()))

	var bigReal strings.Builder
	bigReal.WriteString("+++ b/internal/usecases/app/new.go\n")
	for range 105 {
		bigReal.WriteString("+var _ = 1\n")
	}
	assert.Contains(t, stophook.ReviewTriggers([]string{"internal/usecases/app/new.go"}, bigReal.String()), "large diff (105 non-generated added lines)")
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
