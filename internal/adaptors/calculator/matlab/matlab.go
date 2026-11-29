package matlab

import (
	"context"
	"fmt"
)

// Client defines the interface for interacting with an external MATLAB CLI installation.
type Client interface {
	Eval(ctx context.Context, expr string) (string, error)
}

// Engine adapts the external MATLAB client to the calculator port.
type Engine struct {
	client Client
}

// New creates a new Engine with the injected Client.
func New(client Client) *Engine {
	return &Engine{client: client}
}

// NewDefault creates an Engine without an injected client.
func NewDefault() *Engine {
	return &Engine{}
}

// Eval delegates expression execution to the external driver client.
func (e *Engine) Eval(expr string) (string, error) {
	if e.client == nil {
		return "", fmt.Errorf("matlab client not initialized")
	}
	return e.client.Eval(context.Background(), expr)
}
