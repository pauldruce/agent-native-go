package matlab

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/pauldruce/agent-native-go/internal/dependencies"
)

// Client provides an external driver client to interact with local MATLAB CLI installations.
type Client struct {
	version string
	binPath string
}

// NewClient creates a new MATLAB client targeting the latest resolved version.
func NewClient() *Client {
	return NewClientWithVersion("latest")
}

// NewClientWithVersion creates a MATLAB client targeting a specific release (e.g. R2025b).
func NewClientWithVersion(version string) *Client {
	return &Client{version: version}
}

// NewClientWithPath creates a MATLAB client pointing directly to an executable path.
func NewClientWithPath(binPath string) *Client {
	return &Client{binPath: binPath}
}

// Version returns the target version configured for this client.
func (c *Client) Version() string {
	return c.version
}

// ResolveBinary locates the MATLAB binary via dependencies catalog or PATH.
func (c *Client) ResolveBinary() (string, error) {
	if c.binPath != "" {
		return c.binPath, nil
	}

	res := dependencies.Resolve("matlab", c.version)
	if res.Found {
		c.binPath = res.BinaryPath
		return c.binPath, nil
	}

	if path, err := exec.LookPath("matlab"); err == nil {
		c.binPath = path
		return c.binPath, nil
	}

	return "", fmt.Errorf("matlab executable not found for version %s", c.version)
}

// Eval executes an expression non-interactively using -batch mode and returns clean output.
func (c *Client) Eval(ctx context.Context, expr string) (string, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		out, err := c.evalOnce(ctx, expr)
		if err == nil {
			return out, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return "", err
		}
		time.Sleep(300 * time.Millisecond)
	}
	return "", lastErr
}

func (c *Client) evalOnce(ctx context.Context, expr string) (string, error) {
	bin, err := c.ResolveBinary()
	if err != nil {
		return "", err
	}

	timeout := 60 * time.Second
	if envT := os.Getenv("MATLAB_TIMEOUT_SECONDS"); envT != "" {
		if d, err := strconv.Atoi(envT); err == nil && d > 0 {
			timeout = time.Duration(d) * time.Second
		}
	}

	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(execCtx, bin, "-nosplash", "-nodesktop", "-batch", expr)
	cmd.Env = append(os.Environ(), "MW_DISABLE_DDUX=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		if execCtx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("matlab execution timed out after %v", timeout)
		}
		return "", fmt.Errorf("matlab execution error: %w (output: %s)", err, strings.TrimSpace(string(out)))
	}

	var filtered []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, "Warning:") {
			filtered = append(filtered, trimmed)
		}
	}
	return strings.Join(filtered, "\n"), nil
}

