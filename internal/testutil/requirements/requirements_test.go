package requirements_test

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/testutil/requirements"
)

func TestRequireOnPath(t *testing.T) {
	t.Run("FoundExecutable", func(t *testing.T) {
		path := requirements.RequireOnPath(t, "go")
		if path == "" {
			t.Fatalf("expected resolved path for 'go'")
		}
	})

	t.Run("HasOnPathPredicate", func(t *testing.T) {
		if !requirements.HasOnPath("go") {
			t.Fatalf("expected HasOnPath('go') to be true")
		}
		if requirements.HasOnPath("nonexistent_binary_xyz_123") {
			t.Fatalf("expected HasOnPath to be false for nonexistent binary")
		}
	})

	t.Run("RequireAllOnPath", func(t *testing.T) {
		paths := requirements.RequireAllOnPath(t, "go")
		if len(paths) != 1 {
			t.Fatalf("expected 1 path, got %d", len(paths))
		}
	})
}

func TestRuntimeCompatibility(t *testing.T) {
	t.Run("CurrentOSPasses", func(t *testing.T) {
		requirements.RequireOS(t, runtime.GOOS)
	})

	t.Run("CurrentArchPasses", func(t *testing.T) {
		requirements.RequireArch(t, runtime.GOARCH)
	})

	t.Run("ValidGoVersionPasses", func(t *testing.T) {
		requirements.RequireGoVersion(t, "1.20")
	})

	t.Run("CompatiblePredicate", func(t *testing.T) {
		requirements.RequireCompatible(t, "always-true", func() (bool, string) {
			return true, ""
		})
	})

	t.Run("RequireCondition", func(t *testing.T) {
		requirements.Require(t, true, "should succeed")
	})
}

func TestEnvironmentHelpers(t *testing.T) {
	t.Run("IsCIUnsetLocally", func(t *testing.T) {
		t.Setenv("CI", "")
		t.Setenv("TEAMCITY_VERSION", "")
		t.Setenv("GITHUB_ACTIONS", "")
		t.Setenv("GITLAB_CI", "")

		if requirements.IsCI() {
			t.Fatalf("expected IsCI() to be false when all CI variables are cleared")
		}
		requirements.RequireLocal(t)
	})

	t.Run("RequireEnvDefined", func(t *testing.T) {
		t.Setenv("TEST_REQ_ENV_VAR", "hello-world")
		val := requirements.RequireEnv(t, "TEST_REQ_ENV_VAR")
		if val != "hello-world" {
			t.Fatalf("expected 'hello-world', got: %s", val)
		}
	})
}

func TestToolShimming(t *testing.T) {
	goPath := requirements.RequireOnPath(t, "go")

	requirements.WithTool(t, "custom-go-alias", goPath)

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
