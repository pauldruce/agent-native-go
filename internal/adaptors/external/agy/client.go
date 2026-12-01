package agy

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/pauldruce/agent-native-go/internal/dependencies"
)

// Client provides an external driver client to interact with the Agy CLI.
type Client struct {
	binPath string
}

// NewClient creates a new Agy CLI client.
func NewClient() *Client {
	return &Client{}
}

// ResolveBinary locates the agy binary via dependencies catalog or PATH.
func (c *Client) ResolveBinary() (string, error) {
	if c.binPath != "" {
		return c.binPath, nil
	}

	res := dependencies.Resolve("agy", "latest")
	if res.Found {
		c.binPath = res.BinaryPath
		return c.binPath, nil
	}

	if path, err := exec.LookPath("agy"); err == nil {
		c.binPath = path
		return c.binPath, nil
	}

	return "", fmt.Errorf("agy executable not found on PATH or default install paths")
}

// Prompt runs a single prompt non-interactively using print mode (-p).
func (c *Client) Prompt(ctx context.Context, prompt string) (string, error) {
	bin, err := c.ResolveBinary()
	if err != nil {
		return "", err
	}

	execCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(execCtx, bin, "-p", prompt)
	out, err := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(out))

	if err != nil {
		return "", fmt.Errorf("agy execution error: %w (output: %s)", err, trimmed)
	}

	if len(trimmed) == 0 {
		return "", fmt.Errorf("agy returned empty response")
	}

	return trimmed, nil
}
