package requirements

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// RequireGoVersion asserts that the active Go runtime satisfies a minimum version requirement.
// Version formats accepted include "1.24", "go1.24", "1.24.1".
func RequireGoVersion(t *testing.T, minVersion string) {
	t.Helper()

	currentVer := runtime.Version()
	if !isGoVersionSufficient(currentVer, minVersion) {
		msg := fmt.Sprintf("requires Go >= %s (current: %s)", minVersion, currentVer)
		if IsCI() {
			t.Fatalf("unsupported runtime: %s", msg)
		} else {
			t.Skipf("skipping test: %s", msg)
		}
	}
}

// RequireOS provides runtime OS gating for conditional sub-tests.
// Primary platform exclusions should rely on native Go build tags (e.g. //go:build darwin).
func RequireOS(t *testing.T, allowedOS ...string) {
	t.Helper()

	for _, osName := range allowedOS {
		if strings.EqualFold(runtime.GOOS, osName) {
			return
		}
	}

	t.Skipf("skipping test: OS %q is not in allowed list [%s]", runtime.GOOS, strings.Join(allowedOS, ", "))
}

// RequireArch provides runtime architecture gating for conditional sub-tests.
func RequireArch(t *testing.T, allowedArch ...string) {
	t.Helper()

	for _, arch := range allowedArch {
		if strings.EqualFold(runtime.GOARCH, arch) {
			return
		}
	}

	t.Skipf("skipping test: architecture %q is not in allowed list [%s]", runtime.GOARCH, strings.Join(allowedArch, ", "))
}

// RequireCompatible evaluates a custom compatibility probe function.
func RequireCompatible(t *testing.T, name string, check func() (bool, string)) {
	t.Helper()

	compatible, reason := check()
	if !compatible {
		if IsCI() {
			t.Fatalf("compatibility requirement %q failed: %s", name, reason)
		} else {
			t.Skipf("skipping test: compatibility requirement %q not met: %s", name, reason)
		}
	}
}

// Require enforces a generalized boolean condition across CI and local environments.
func Require(t *testing.T, condition bool, format string, args ...any) {
	t.Helper()

	if !condition {
		msg := fmt.Sprintf(format, args...)
		if IsCI() {
			t.Fatalf("failed test requirement: %s", msg)
		} else {
			t.Skipf("skipping test: requirement not satisfied: %s", msg)
		}
	}
}

func isGoVersionSufficient(current, minimum string) bool {
	cleanCur := strings.TrimPrefix(current, "go")
	cleanMin := strings.TrimPrefix(minimum, "go")

	if strings.HasPrefix(cleanCur, "devel") {
		return true
	}

	curParts := parseVersionComponents(cleanCur)
	minParts := parseVersionComponents(cleanMin)

	for i := 0; i < len(minParts) && i < len(curParts); i++ {
		if curParts[i] > minParts[i] {
			return true
		}
		if curParts[i] < minParts[i] {
			return false
		}
	}
	return len(curParts) >= len(minParts)
}

func parseVersionComponents(v string) []int {
	parts := strings.Split(v, ".")
	var nums []int
	for _, p := range parts {
		clean := strings.FieldsFunc(p, func(r rune) bool {
			return r < '0' || r > '9'
		})
		if len(clean) > 0 {
			if n, err := strconv.Atoi(clean[0]); err == nil {
				nums = append(nums, n)
			}
		}
	}
	return nums
}
