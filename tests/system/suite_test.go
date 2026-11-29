// +ci:depends_on github.com/pauldruce/agent-native-go/cmd/app
// +ci:artifact dist/app

package system_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"
)

type SystemTestSuite struct {
	suite.Suite
	binPath string
}

func (s *SystemTestSuite) SetupSuite() {
	s.binPath = findOrBuildBinary(s.T())
}

func TestSystemSuite(t *testing.T) {
	suite.Run(t, new(SystemTestSuite))
}

func findGitRoot() string {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err == nil {
		return strings.TrimSpace(string(out))
	}
	dir, _ := os.Getwd()
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "."
}

func isCI() bool {
	return os.Getenv("CI") != "" || os.Getenv("TEAMCITY_VERSION") != "" || os.Getenv("GITHUB_ACTIONS") != ""
}

func findOrBuildBinary(t *testing.T) string {
	t.Helper()
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}

	root := findGitRoot()
	distDir := filepath.Join(root, "dist")
	expectedName := fmt.Sprintf("app-%s-%s%s", runtime.GOOS, runtime.GOARCH, ext)
	targetPath := filepath.Join(distDir, expectedName)

	candidates := []string{
		targetPath,
		filepath.Join(distDir, "app"+ext),
	}

	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			if !isCI() {
				// In local dev, verify binary is not older than cmd/app sources
				if isStale(c, filepath.Join(root, "cmd", "app")) {
					t.Logf("Binary %s is older than cmd/app sources; rebuilding JIT...", c)
					break
				}
			}
			abs, _ := filepath.Abs(c)
			return abs
		}
	}

	if isCI() {
		t.Fatalf("Compiled binary not found for %s/%s. Expected: %s in dist/", runtime.GOOS, runtime.GOARCH, expectedName)
		return ""
	}

	// In local dev mode, automatically compile binary on demand into dist/
	t.Logf("Compiling %s JIT for system fidelity testing...", targetPath)
	if err := os.MkdirAll(distDir, 0755); err != nil {
		t.Fatalf("failed to create dist dir: %v", err)
	}

	buildCmd := exec.Command("go", "build", "-o", targetPath, "./cmd/app")
	buildCmd.Dir = root
	buildCmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to compile application binary for system testing: %v\nOutput: %s", err, string(out))
	}

	abs, _ := filepath.Abs(targetPath)
	return abs
}

func isStale(binPath, srcDir string) bool {
	binInfo, err := os.Stat(binPath)
	if err != nil {
		return true
	}
	binModTime := binInfo.ModTime()

	stale := false
	_ = filepath.Walk(srcDir, func(path string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if fi.IsDir() {
			return nil
		}
		if fi.ModTime().After(binModTime) {
			stale = true
			return filepath.SkipAll
		}
		return nil
	})
	return stale
}
