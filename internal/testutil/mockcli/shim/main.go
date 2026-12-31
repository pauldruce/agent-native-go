package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

type callPayload struct {
	Args  []string          `json:"args"`
	Stdin string            `json:"stdin"`
	Env   map[string]string `json:"env,omitempty"`
	Dir   string            `json:"dir,omitempty"`
}

type resultPayload struct {
	Stdout   string `json:"stdout,omitempty"`
	Stderr   string `json:"stderr,omitempty"`
	ExitCode int    `json:"exit_code,omitempty"`
}

func main() {
	code, err := run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "mockcli shim: %v\n", err)
		os.Exit(1)
	}
	os.Exit(code)
}

func run() (int, error) {
	exePath, err := os.Executable()
	if err != nil {
		return 1, fmt.Errorf("resolve executable path: %w", err)
	}
	urlBytes, err := os.ReadFile(exePath + ".mockcli")
	if err != nil {
		return 1, fmt.Errorf("read mockcli endpoint sidecar: %w", err)
	}
	serverURL := strings.TrimSpace(string(urlBytes))
	if serverURL == "" {
		return 1, fmt.Errorf("empty mockcli endpoint URL in %s.mockcli", exePath)
	}

	stdinBytes, err := io.ReadAll(os.Stdin)
	if err != nil {
		return 1, fmt.Errorf("read stdin: %w", err)
	}
	dir, err := os.Getwd()
	if err != nil {
		return 1, fmt.Errorf("get working directory: %w", err)
	}
	args := os.Args[1:]
	if args == nil {
		args = []string{}
	}
	env := make(map[string]string)
	for _, entry := range os.Environ() {
		if k, v, ok := strings.Cut(entry, "="); ok {
			env[k] = v
		}
	}

	body, err := json.Marshal(callPayload{
		Args:  args,
		Stdin: string(stdinBytes),
		Env:   env,
		Dir:   dir,
	})
	if err != nil {
		return 1, fmt.Errorf("marshal call payload: %w", err)
	}

	resp, err := http.Post(serverURL, "application/json", bytes.NewReader(body))
	if err != nil {
		return 1, fmt.Errorf("invoke mockcli server: %w", err)
	}
	respBody, readErr := io.ReadAll(resp.Body)
	closeErr := resp.Body.Close()
	if readErr != nil {
		return 1, fmt.Errorf("read mockcli response: %w", readErr)
	}
	if closeErr != nil {
		return 1, fmt.Errorf("close mockcli response: %w", closeErr)
	}
	if resp.StatusCode != http.StatusOK {
		return 1, fmt.Errorf("mockcli server returned %s: %s", resp.Status, strings.TrimSpace(string(respBody)))
	}

	var res resultPayload
	if err := json.Unmarshal(respBody, &res); err != nil {
		return 1, fmt.Errorf("decode mockcli response: %w", err)
	}
	if res.Stdout != "" {
		if _, err := io.WriteString(os.Stdout, res.Stdout); err != nil {
			return 1, fmt.Errorf("write stdout: %w", err)
		}
	}
	if res.Stderr != "" {
		if _, err := io.WriteString(os.Stderr, res.Stderr); err != nil {
			return 1, fmt.Errorf("write stderr: %w", err)
		}
	}
	return res.ExitCode, nil
}
