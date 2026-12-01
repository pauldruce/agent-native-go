package vibe

import (
	"fmt"
	"os"
	"strings"
)

type Backend interface {
	Calculate(prompt string) (string, error)
}

type RouterEngine struct {
	backends       map[string]Backend
	defaultBackend string
}

func New(claudeClient ClaudeClient, agyClient AgyClient) *RouterEngine {
	defaultBackend := "agy"
	if env := os.Getenv("VIBE_BACKEND"); env != "" {
		defaultBackend = strings.ToLower(strings.TrimSpace(env))
	}

	return NewRouter(map[string]Backend{
		"claude": NewClaude(claudeClient),
		"agy":    NewAgy(agyClient),
	}, defaultBackend)
}

func NewRouter(backends map[string]Backend, defaultBackend string) *RouterEngine {
	return &RouterEngine{
		backends:       backends,
		defaultBackend: strings.ToLower(defaultBackend),
	}
}

func (r *RouterEngine) Calculate(prompt string) (string, error) {
	target := r.defaultBackend
	cleanPrompt := prompt

	for name := range r.backends {
		prefix := name + ":"
		if strings.HasPrefix(strings.ToLower(prompt), prefix) {
			target = name
			cleanPrompt = strings.TrimSpace(prompt[len(prefix):])
			break
		}
	}

	engine, ok := r.backends[target]
	if !ok {
		return "", fmt.Errorf("unknown vibe backend %q (available: claude, agy)", target)
	}

	return engine.Calculate(cleanPrompt)
}

func formatCalcPrompt(prompt string) string {
	return fmt.Sprintf("Perform this calculation and return ONLY the final answer, without explanation: %s", prompt)
}
