package claudecode

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/pauldruce/agent-native-go/internal/dependencies"
)

// Client provides an external driver client to interact with the Claude Code CLI.
type Client struct {
	binPath string
}

// NewClient creates a new Claude Code CLI client.
func NewClient() *Client {
	return &Client{}
}

// NewClientWithPath creates a Claude Code client pointing to an explicit binary path.
func NewClientWithPath(binPath string) *Client {
	return &Client{binPath: binPath}
}

// ResolveBinary locates the claude binary via dependencies catalog or PATH.
func (c *Client) ResolveBinary() (string, error) {
	if c.binPath != "" {
		return c.binPath, nil
	}

	res := dependencies.Resolve("claude", "latest")
	if res.Found {
		c.binPath = res.BinaryPath
		return c.binPath, nil
	}

	if path, err := exec.LookPath("claude"); err == nil {
		c.binPath = path
		return c.binPath, nil
	}

	return "", fmt.Errorf("claude executable not found on PATH or default install paths")
}

// Version queries the Claude Code CLI version string.
func (c *Client) Version(ctx context.Context) (string, error) {
	bin, err := c.ResolveBinary()
	if err != nil {
		return "", err
	}

	execCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(execCtx, bin, "--version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("claude version failed: %w (output: %s)", err, string(out))
	}

	trimmed := strings.TrimSpace(string(out))
	if len(trimmed) == 0 {
		return "", fmt.Errorf("expected non-empty version output from claude, got empty")
	}
	return trimmed, nil
}

// Prompt runs a single prompt non-interactively using print mode (-p).
func (c *Client) Prompt(ctx context.Context, prompt string) (string, error) {
	bin, err := c.ResolveBinary()
	if err != nil {
		return "", err
	}

	execCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	systemPrompt := fmt.Sprintf("Perform this calculation and return ONLY the final answer, without explanation: %s", prompt)
	cmd := exec.CommandContext(execCtx, bin, "-p", systemPrompt)
	out, err := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(out))

	if err != nil {
		return "", fmt.Errorf("claude execution error: %w (output: %s)", err, trimmed)
	}

	if strings.Contains(trimmed, "Failed to authenticate") {
		return "", fmt.Errorf("claude authentication error: %s", trimmed)
	}

	if len(trimmed) == 0 {
		return "", fmt.Errorf("claude returned empty response")
	}

	return trimmed, nil
}
