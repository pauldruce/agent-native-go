package sysbin

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/testutil/requirements"
)

// RepoRoot walks up from the current working directory until it finds go.mod.
func RepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working directory: %v", err)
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

// FindOrBuild locates a pre-built binary in dist/ (required in CI) or builds it
// JIT in local dev when missing or older than cmd/<binName> or internal/.
func FindOrBuild(t *testing.T, binName string, buildArgs ...string) string {
	t.Helper()

	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}

	root := RepoRoot(t)
	distDir := filepath.Join(root, "dist")
	expectedName := fmt.Sprintf("%s-%s-%s%s", binName, runtime.GOOS, runtime.GOARCH, ext)
	targetPath := filepath.Join(distDir, expectedName)

	candidates := []string{
		targetPath,
		filepath.Join(distDir, binName+ext),
	}

	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			if !requirements.IsCI() && IsStale(c, filepath.Join(root, "cmd", binName), filepath.Join(root, "internal")) {
				t.Logf("Binary %s is older than cmd/%s or internal/ sources; rebuilding JIT...", c, binName)
				break
			}
			abs, err := filepath.Abs(c)
			if err != nil {
				t.Fatalf("failed to resolve absolute path for %s: %v", c, err)
			}
			return abs
		}
	}

	if requirements.IsCI() {
		t.Fatalf("compiled binary not found for %s (%s/%s); expected %s in %s", binName, runtime.GOOS, runtime.GOARCH, expectedName, distDir)
		return ""
	}

	t.Logf("Compiling %s JIT for system testing...", targetPath)
	if err := os.MkdirAll(distDir, 0755); err != nil {
		t.Fatalf("failed to create dist dir: %v", err)
	}

	args := append([]string{"build"}, buildArgs...)
	args = append(args, "-o", targetPath, "./cmd/"+binName)
	buildCmd := exec.Command("go", args...)
	buildCmd.Dir = root
	buildCmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to compile %s binary for system testing: %v\nOutput: %s", binName, err, string(out))
	}

	abs, err := filepath.Abs(targetPath)
	if err != nil {
		t.Fatalf("failed to resolve absolute path for %s: %v", targetPath, err)
	}
	return abs
}

// IsStale reports whether binPath is missing or older than any file in srcDirs.
func IsStale(binPath string, srcDirs ...string) bool {
	binInfo, err := os.Stat(binPath)
	if err != nil {
		return true
	}
	binModTime := binInfo.ModTime()

	for _, srcDir := range srcDirs {
		stale := false
		err := filepath.WalkDir(srcDir, func(_ string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if info.ModTime().After(binModTime) {
				stale = true
				return filepath.SkipAll
			}
			return nil
		})
		if stale || err != nil {
			return true
		}
	}
	return false
}
