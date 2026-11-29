package doctor_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/doctor"
)

func TestRunDiagnostics(t *testing.T) {
	var buf bytes.Buffer
	err := doctor.RunDiagnostics(&buf, false)
	if err != nil {
		t.Fatalf("RunDiagnostics(strict=false) failed unexpectedly: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "External Toolchain Diagnostic Report:") {
		t.Fatalf("expected header in output, got: %s", out)
	}
	if !strings.Contains(out, "Status:") {
		t.Fatalf("expected status summary line, got: %s", out)
	}
}

func TestDoctorCommandExecution(t *testing.T) {
	cmd := doctor.NewCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("doctor command execution failed: %v", err)
	}

	if !strings.Contains(buf.String(), "Diagnostic Report") {
		t.Fatalf("expected diagnostic report in command output, got: %s", buf.String())
	}
}
