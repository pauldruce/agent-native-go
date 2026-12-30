// Package mockcli provides a cross-platform fake CLI executable backed by an
// in-process loopback httptest.Server so tests can inject pure-Go behavior
// without shell scripts, jq, or platform-specific shims.
package mockcli

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Call captures a single invocation of a mocked external CLI binary.
type Call struct {
	Args  []string          `json:"args"`
	Stdin string            `json:"stdin"`
	Env   map[string]string `json:"env,omitempty"`
	Dir   string            `json:"dir,omitempty"`
}

// Result defines the stdout, stderr, and exit code returned by a mocked CLI.
type Result struct {
	Stdout   string `json:"stdout,omitempty"`
	Stderr   string `json:"stderr,omitempty"`
	ExitCode int    `json:"exit_code,omitempty"`
}

// Handler handles a single mocked CLI invocation.
// It may be called concurrently when the mocked binary is executed in parallel.
type Handler func(Call) Result

// Mock represents a temporary fake CLI executable registered on PATH for the
// duration of a test.
type Mock struct {
	binPath string
	server  *httptest.Server

	mu    sync.Mutex
	calls []Call
}

// New installs a fake executable named name into a fresh t.TempDir(), prepends
// that directory to PATH via t.Setenv, and dispatches every invocation to handler.
// On Windows, ".exe" is appended automatically when not already present.
func New(t *testing.T, name string, handler Handler) *Mock {
	t.Helper()

	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		t.Fatalf("mockcli: invalid command name %q", name)
	}
	if handler == nil {
		t.Fatalf("mockcli: handler for %q must not be nil", name)
	}

	binData, err := compiledShimBytes()
	if err != nil {
		t.Fatalf("mockcli: %v", err)
	}

	m := &Mock{}
	m.server = httptest.NewServer(m.httpHandler(t, name, handler))
	t.Cleanup(m.server.Close)

	binDir := t.TempDir()
	binName := name
	if runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(name), ".exe") {
		binName = name + ".exe"
	}
	binPath := filepath.Join(binDir, binName)
	if err := os.WriteFile(binPath, binData, 0o755); err != nil {
		t.Fatalf("mockcli: write fake binary %s: %v", binPath, err)
	}
	// Store the server URL next to the executable so multiple mocks in the same
	// test never collide and stripped cmd.Env invocations still reach this mock.
	if err := os.WriteFile(binPath+".mockcli", []byte(m.server.URL), 0o600); err != nil {
		t.Fatalf("mockcli: write endpoint sidecar for %s: %v", binPath, err)
	}
	m.binPath = binPath

	origPath := os.Getenv("PATH")
	newPath := binDir
	if origPath != "" {
		newPath = fmt.Sprintf("%s%c%s", binDir, os.PathListSeparator, origPath)
	}
	t.Setenv("PATH", newPath)

	return m
}

// BinPath returns the absolute path to the generated fake CLI executable.
func (m *Mock) BinPath() string {
	return m.binPath
}

// Calls returns a deep copy of all recorded CLI invocations in arrival order.
func (m *Mock) Calls() []Call {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]Call, len(m.calls))
	for i, c := range m.calls {
		out[i] = cloneCall(c)
	}
	return out
}

func (m *Mock) httpHandler(t *testing.T, name string, handler Handler) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			msg := fmt.Sprintf("mockcli %q: unexpected HTTP method %s", name, r.Method)
			t.Errorf("%s", msg)
			http.Error(w, msg, http.StatusMethodNotAllowed)
			return
		}

		var call Call
		if err := json.NewDecoder(r.Body).Decode(&call); err != nil {
			msg := fmt.Sprintf("mockcli %q: decode call payload: %v", name, err)
			t.Errorf("%s", msg)
			http.Error(w, msg, http.StatusBadRequest)
			return
		}
		if call.Args == nil {
			call.Args = []string{}
		}

		m.mu.Lock()
		m.calls = append(m.calls, cloneCall(call))
		m.mu.Unlock()

		res, ok := invokeHandler(t, w, name, handler, call)
		if !ok {
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(res); err != nil {
			t.Errorf("mockcli %q: encode response: %v", name, err)
		}
	})
}

func invokeHandler(t *testing.T, w http.ResponseWriter, name string, handler Handler, call Call) (res Result, ok bool) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			msg := fmt.Sprintf("mockcli %q handler panicked on args %v: %v", name, call.Args, r)
			t.Errorf("%s", msg)
			http.Error(w, msg, http.StatusInternalServerError)
			ok = false
			return
		}
		if !ok {
			http.Error(w, fmt.Sprintf("mockcli %q handler aborted on args %v", name, call.Args), http.StatusInternalServerError)
		}
	}()
	return handler(call), true
}

func cloneCall(c Call) Call {
	args := slices.Clone(c.Args)
	if args == nil {
		args = []string{}
	}
	return Call{
		Args:  args,
		Stdin: c.Stdin,
		Env:   maps.Clone(c.Env),
		Dir:   c.Dir,
	}
}
