package requirements_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"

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
		if requirements.IsCI() {
			t.Fatalf("expected IsCI() to be false when all CI variables are cleared")
		}
	})

	for _, key := range []string{"CI", "TEAMCITY_VERSION", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Run("Set_"+key, func(t *testing.T) {
			clearCIEnv(t)
			t.Setenv(key, "true")
			if !requirements.IsCI() {
				t.Fatalf("expected IsCI() to be true when %s is set", key)
			}
		})
	}
}

func TestRequireTool_Found(t *testing.T) {
	goPath, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("expected 'go' on PATH: %v", err)
	}
	t.Setenv("MYTOOL_1_0_BIN", goPath)

	got := requirements.RequireTool(t, "mytool", "1.0")
	if got != goPath {
		t.Fatalf("expected %q, got %q", goPath, got)
	}
}

func TestRequireTool_SkipLocally(t *testing.T) {
	clearCIEnv(t)
	requirements.RequireTool(t, "nonexistent-tool-xyz", "9.9.9")
	t.Fatal("expected RequireTool to skip when tool is missing locally")
}

func TestRequireTool_FailInCI(t *testing.T) {
	if os.Getenv("GO_WANT_REQUIRE_TOOL_CI_FAIL") == "1" {
		requirements.RequireTool(t, "nonexistent-tool-xyz", "9.9.9")
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestRequireTool_FailInCI$")
	cmd.Env = append(os.Environ(), "GO_WANT_REQUIRE_TOOL_CI_FAIL=1", "CI=true")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected RequireTool to fail in CI when tool is missing; output:\n%s", string(out))
	}
	if !strings.Contains(string(out), "required tool nonexistent-tool-xyz (9.9.9) not found in CI environment") {
		t.Fatalf("unexpected failure output:\n%s", string(out))
	}
}

func TestWithToolVersion(t *testing.T) {
	goPath, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("expected 'go' on PATH: %v", err)
	}
	t.Setenv("SHIMTOOL_2_0_BIN", goPath)

	requirements.WithToolVersion(t, "custom-go-alias", "shimtool", "2.0")

	shimmedPath, err := exec.LookPath("custom-go-alias")
	if err != nil {
		t.Fatalf("failed to discover custom-go-alias on shimmed PATH: %v", err)
	}

	out, err := exec.Command(shimmedPath, "version").CombinedOutput()
	if err != nil {
		t.Fatalf("failed to execute shimmed binary: %v\nOutput: %s", err, string(out))
	}
	if !strings.Contains(string(out), "go version") {
		t.Fatalf("unexpected version output from shim: %s", string(out))
	}
}
