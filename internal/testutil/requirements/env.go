package requirements

import (
	"os"
	"testing"
)

// IsCI returns true if the current execution context is an automated continuous integration pipeline.
func IsCI() bool {
	return os.Getenv("CI") != "" ||
		os.Getenv("TEAMCITY_VERSION") != "" ||
		os.Getenv("GITHUB_ACTIONS") != "" ||
		os.Getenv("GITLAB_CI") != ""
}

// RequireCI asserts that the test is executing within a continuous integration pipeline,
// skipping execution during local developer workstation test runs.
func RequireCI(t *testing.T) {
	t.Helper()
	if !IsCI() {
		t.Skip("skipping test: execution restricted strictly to CI environments")
	}
}

// RequireLocal asserts that the test is executing in a local developer environment,
// skipping execution during CI pipelines.
func RequireLocal(t *testing.T) {
	t.Helper()
	if IsCI() {
		t.Skip("skipping test: execution restricted strictly to local developer workstations")
	}
}

// RequireEnv asserts that an environment variable is defined and non-empty.
func RequireEnv(t *testing.T, key string) string {
	t.Helper()
	val := os.Getenv(key)
	if val != "" {
		return val
	}

	if IsCI() {
		t.Fatalf("required environment variable %q is not set in CI", key)
	} else {
		t.Skipf("skipping test: required environment variable %q is not set locally", key)
	}
	return ""
}
