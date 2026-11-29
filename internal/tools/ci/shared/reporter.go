package shared

import (
	"os"
	"os/exec"
	"strings"
)

// ResolveJUnitReportPath returns TEST_JUNIT_FILE if set, otherwise defaultReport.
func ResolveJUnitReportPath(defaultReport string) string {
	if envJunit := strings.TrimSpace(os.Getenv("TEST_JUNIT_FILE")); envJunit != "" {
		return envJunit
	}
	return defaultReport
}

// RunTestsWithReporting executes tests using gotestsum if available, falling back to go test.
func RunTestsWithReporting(testArgs []string, junitReport string) error {
	if _, err := exec.LookPath("gotestsum"); err == nil {
		var gtsArgs []string
		format := os.Getenv("TEST_FORMAT")
		if format == "" {
			format = "testname"
		}
		gtsArgs = append(gtsArgs, "--format", format)
		if resolvedReport := ResolveJUnitReportPath(junitReport); resolvedReport != "" {
			gtsArgs = append(gtsArgs, "--junitfile", resolvedReport)
		}
		gtsArgs = append(gtsArgs, "--")
		gtsArgs = append(gtsArgs, testArgs[1:]...)
		cmd := exec.Command("gotestsum", gtsArgs...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}

	cmd := exec.Command("go", testArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
