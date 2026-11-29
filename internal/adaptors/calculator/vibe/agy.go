package vibe

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type AgyEngine struct {
	binPath string
}

func NewAgy() *AgyEngine {
	return &AgyEngine{}
}

func NewAgyWithPath(binPath string) *AgyEngine {
	return &AgyEngine{binPath: binPath}
}

func (e *AgyEngine) Calculate(prompt string) (string, error) {
	bin := e.binPath
	if bin == "" {
		if path, err := exec.LookPath("agy"); err == nil {
			bin = path
		} else {
			return "", fmt.Errorf("agy executable not found on PATH")
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	systemPrompt := fmt.Sprintf("Perform this calculation and return ONLY the final answer, without explanation: %s", prompt)
	cmd := exec.CommandContext(ctx, bin, "-p", systemPrompt)
	out, err := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(out))

	if err != nil {
		return "", fmt.Errorf("agy vibe execution error: %w (output: %s)", err, trimmed)
	}

	if len(trimmed) == 0 {
		return "", fmt.Errorf("agy returned empty response")
	}

	return trimmed, nil
}
