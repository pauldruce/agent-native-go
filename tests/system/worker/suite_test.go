// +ci:depends_on github.com/pauldruce/agent-native-go/cmd/worker
// +ci:artifact dist/worker
package worker_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
)

type WorkerTestSuite struct {
	suite.Suite
	binPath string
}

func (s *WorkerTestSuite) SetupSuite() {
	s.binPath = findOrBuildWorkerBinary(s.T())
	s.Require().NotEmpty(s.binPath, "worker binary path must be resolved")
}

func (s *WorkerTestSuite) TestWorkerVersion() {
	cmd := exec.Command(s.binPath, "--version")
	out, err := cmd.CombinedOutput()
	s.Require().NoError(err, "worker --version failed: %s", string(out))

	text := strings.TrimSpace(string(out))
	s.Assert().True(strings.HasPrefix(text, "worker version"), "expected 'worker version ...', got: %s", text)
}

func (s *WorkerTestSuite) TestWorkerExecution() {
	cmd := exec.Command(s.binPath, "--task", "analytics", "--count", "5")
	out, err := cmd.CombinedOutput()
	s.Require().NoError(err, "worker execution failed: %s", string(out))

	text := strings.TrimSpace(string(out))
	s.Assert().Contains(text, "task 'analytics'", "expected output to mention task name")
	s.Assert().Contains(text, "result=10", "expected output to calculate result=10")
}

func TestWorkerSuite(t *testing.T) {
	suite.Run(t, new(WorkerTestSuite))
}

func findOrBuildWorkerBinary(t *testing.T) string {
	t.Helper()

	root := findRepoRoot(t)
	isCI := os.Getenv("CI") != "" || os.Getenv("TEAMCITY_VERSION") != "" || os.Getenv("GITHUB_ACTIONS") != ""

	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	expectedName := fmt.Sprintf("worker-%s-%s%s", runtime.GOOS, runtime.GOARCH, ext)
	distBin := filepath.Join(root, "dist", expectedName)

	if isCI {
		if _, err := os.Stat(distBin); err != nil {
			t.Fatalf("Stage 2 compiled worker binary not found at %s in CI environment: %v", distBin, err)
		}
		return distBin
	}

	needsBuild := false
	binInfo, err := os.Stat(distBin)
	if err != nil {
		needsBuild = true
	} else {
		srcNewest := newestSourceModTime(t, filepath.Join(root, "cmd", "worker"))
		if srcNewest.After(binInfo.ModTime()) {
			needsBuild = true
		}
	}

	if needsBuild {
		_ = os.MkdirAll(filepath.Join(root, "dist"), 0755)
		buildCmd := exec.Command("go", "build",
			"-ldflags", "-s -w -X 'main.Version=1.0.0-dev'",
			"-o", distBin,
			"./cmd/worker",
		)
		buildCmd.Dir = root
		buildCmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		out, buildErr := buildCmd.CombinedOutput()
		if buildErr != nil {
			t.Fatalf("JIT auto-compilation of worker failed:\n%s", string(out))
		}
	}

	return distBin
}

func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get current working directory: %v", err)
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root containing go.mod from %s", dir)
		}
		dir = parent
	}
}

func newestSourceModTime(t *testing.T, dir string) time.Time {
	t.Helper()
	var newest time.Time

	entries, err := os.ReadDir(dir)
	if err != nil {
		return newest
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		if info, err := entry.Info(); err == nil {
			if info.ModTime().After(newest) {
				newest = info.ModTime()
			}
		}
	}
	return newest
}
