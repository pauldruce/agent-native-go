package requirements

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// RequireOnPath asserts that an executable exists on the system PATH.
// In CI pipelines, a missing executable triggers an immediate test failure (t.Fatalf).
// In local development environments, missing executables gracefully skip the test (t.Skipf).
func RequireOnPath(t *testing.T, executable string) string {
	t.Helper()

	binPath, err := exec.LookPath(executable)
	if err == nil {
		return binPath
	}

	if IsCI() {
		t.Fatalf("required executable %q not found on PATH: %v", executable, err)
	} else {
		t.Skipf("skipping test: required executable %q not found on PATH", executable)
	}
	return ""
}

// RequireAllOnPath asserts that every specified executable exists on PATH.
// If any are missing, all absent executables are reported together.
func RequireAllOnPath(t *testing.T, executables ...string) []string {
	t.Helper()

	var resolved []string
	var missing []string

	for _, exe := range executables {
		binPath, err := exec.LookPath(exe)
		if err != nil {
			missing = append(missing, exe)
		} else {
			resolved = append(resolved, binPath)
		}
	}

	if len(missing) > 0 {
		msg := fmt.Sprintf("required executables not found on PATH: [%s]", strings.Join(missing, ", "))
		if IsCI() {
			t.Fatalf("%s", msg)
		} else {
			t.Skipf("skipping test: %s", msg)
		}
	}

	return resolved
}

// HasOnPath reports whether an executable is discoverable on PATH without asserting test state.
func HasOnPath(executable string) bool {
	_, err := exec.LookPath(executable)
	return err == nil
}
