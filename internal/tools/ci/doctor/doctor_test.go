package doctor_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/doctor"
)

func TestRunDiagnostics(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, doctor.RunDiagnostics(&buf, false))

	out := buf.String()
	assert.Contains(t, out, "External Toolchain Diagnostic Report:")
	assert.Contains(t, out, "Status:")
}

func TestDoctorCommandExecution(t *testing.T) {
	cmd := doctor.NewCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{})

	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), "Diagnostic Report")
}
