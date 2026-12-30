package mockcli

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
)

//go:embed shim/main.go
var shimSource []byte

var (
	compileShimOnce sync.Once
	shimBytes       []byte
	compileShimErr  error
	defaultGoBin    = func() string {
		if p, err := exec.LookPath("go"); err == nil {
			return p
		}
		return "go"
	}()
)

func compiledShimBytes() ([]byte, error) {
	compileShimOnce.Do(func() {
		shimBytes, compileShimErr = buildShimBytes()
	})
	return shimBytes, compileShimErr
}

func buildShimBytes() (data []byte, err error) {
	buildDir, err := os.MkdirTemp("", "mockcli-shim-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir for shim build: %w", err)
	}
	defer func() {
		if rmErr := os.RemoveAll(buildDir); rmErr != nil && err == nil {
			err = fmt.Errorf("remove temp dir for shim build: %w", rmErr)
		}
	}()

	if err := os.WriteFile(filepath.Join(buildDir, "go.mod"), []byte("module mockcli-shim\n\ngo 1.26.0\n"), 0o600); err != nil {
		return nil, fmt.Errorf("write shim go.mod: %w", err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "main.go"), shimSource, 0o600); err != nil {
		return nil, fmt.Errorf("write shim main.go: %w", err)
	}

	exeExt := ""
	if runtime.GOOS == "windows" {
		exeExt = ".exe"
	}
	outPath := filepath.Join(buildDir, "shim"+exeExt)

	cmd := exec.Command(defaultGoBin, "build", "-trimpath", "-ldflags=-s -w", "-o", outPath, ".")
	cmd.Dir = buildDir
	cmd.Env = append(
		os.Environ(),
		"CGO_ENABLED=0",
		"GOOS="+runtime.GOOS,
		"GOARCH="+runtime.GOARCH,
		"GOWORK=off",
	)
	if out, buildErr := cmd.CombinedOutput(); buildErr != nil {
		return nil, fmt.Errorf("build mockcli shim: %w\n%s", buildErr, string(out))
	}

	data, err = os.ReadFile(outPath)
	if err != nil {
		return nil, fmt.Errorf("read compiled mockcli shim: %w", err)
	}
	return data, nil
}
