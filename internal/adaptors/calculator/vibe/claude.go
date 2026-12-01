package vibe

import (
	"context"
	"fmt"
)

// ClaudeClient defines the contract expected from the external Claude Code driver.
type ClaudeClient interface {
	Prompt(ctx context.Context, prompt string) (string, error)
}

type ClaudeEngine struct {
	client ClaudeClient
}

func NewClaude(client ClaudeClient) *ClaudeEngine {
	return &ClaudeEngine{client: client}
}

func (e *ClaudeEngine) Calculate(prompt string) (string, error) {
	if e.client == nil {
		return "", fmt.Errorf("claude client not initialized")
	}
	return e.client.Prompt(context.Background(), formatCalcPrompt(prompt))
}
