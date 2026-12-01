package vibe

import (
	"context"
	"fmt"
)

// AgyClient defines the contract expected from the external Agy CLI driver.
type AgyClient interface {
	Prompt(ctx context.Context, prompt string) (string, error)
}

type AgyEngine struct {
	client AgyClient
}

func NewAgy(client AgyClient) *AgyEngine {
	return &AgyEngine{client: client}
}

func (e *AgyEngine) Calculate(prompt string) (string, error) {
	if e.client == nil {
		return "", fmt.Errorf("agy client not initialized")
	}
	return e.client.Prompt(context.Background(), formatCalcPrompt(prompt))
}
