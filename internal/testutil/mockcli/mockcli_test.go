package mockcli_test

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pauldruce/agent-native-go/internal/testutil/mockcli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runCmd(t *testing.T, cmd *exec.Cmd) (stdout, stderr string, exitCode int) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		var exitErr *exec.ExitError
		require.ErrorAs(t, err, &exitErr, "expected ExitError, got %v (stderr: %s)", err, errBuf.String())
		exitCode = exitErr.ExitCode()
	}
	return outBuf.String(), errBuf.String(), exitCode
}

func TestMock_StdoutStderrExitCodeAndArgs(t *testing.T) {
	t.Setenv("MOCKCLI_TEST_ENV", "alpha=beta")
	workDir := t.TempDir()

	m := mockcli.New(t, "fakecli", func(c mockcli.Call) mockcli.Result {
		if len(c.Args) > 0 && c.Args[0] == "fail" {
			return mockcli.Result{
				Stdout:   "partial\n",
				Stderr:   "boom\n",
				ExitCode: 42,
			}
		}
		return mockcli.Result{Stdout: "ok\n"}
	})

	resolved, err := exec.LookPath("fakecli")
	require.NoError(t, err)
	assert.Equal(t, m.BinPath(), resolved)

	specialArgs := []string{"-p", "hello world", "", `a|b&c$HOME"q"` + "\nline2"}
	cmd := exec.Command("fakecli", specialArgs...)
	cmd.Dir = workDir
	cmd.Stdin = strings.NewReader("first line\nsecond line\n")

	stdout, stderr, code := runCmd(t, cmd)
	assert.Equal(t, 0, code)
	assert.Equal(t, "ok\n", stdout)
	assert.Empty(t, stderr)

	failCmd := exec.Command("fakecli", "fail")
	stdout, stderr, code = runCmd(t, failCmd)
	assert.Equal(t, 42, code)
	assert.Equal(t, "partial\n", stdout)
	assert.Equal(t, "boom\n", stderr)

	calls := m.Calls()
	require.Len(t, calls, 2)
	assert.Equal(t, specialArgs, calls[0].Args)
	assert.Equal(t, "first line\nsecond line\n", calls[0].Stdin)
	assert.Equal(t, "alpha=beta", calls[0].Env["MOCKCLI_TEST_ENV"])

	// Resolve symlinks on macOS where /var -> /private/var affects os.Getwd().
	wantDir, err := filepath.EvalSymlinks(workDir)
	require.NoError(t, err)
	gotDir, err := filepath.EvalSymlinks(calls[0].Dir)
	require.NoError(t, err)
	assert.Equal(t, wantDir, gotDir)

	assert.Equal(t, []string{"fail"}, calls[1].Args)
	assert.Empty(t, calls[1].Stdin)
}

func TestMock_CallsReturnsDefensiveCopy(t *testing.T) {
	m := mockcli.New(t, "copycli", func(mockcli.Call) mockcli.Result {
		return mockcli.Result{}
	})

	_, _, code := runCmd(t, exec.Command("copycli", "orig"))
	require.Equal(t, 0, code)

	calls := m.Calls()
	require.Len(t, calls, 1)
	calls[0].Args[0] = "mutated"
	calls[0].Env["PATH"] = "mutated"

	fresh := m.Calls()
	require.Len(t, fresh, 1)
	assert.Equal(t, []string{"orig"}, fresh[0].Args)
	assert.NotEqual(t, "mutated", fresh[0].Env["PATH"])
}

func TestMock_MultipleMocksAndEmptyEnv(t *testing.T) {
	claude := mockcli.New(t, "claude", func(mockcli.Call) mockcli.Result {
		return mockcli.Result{Stdout: "from-claude"}
	})
	gh := mockcli.New(t, "gh", func(mockcli.Call) mockcli.Result {
		return mockcli.Result{Stdout: "from-gh"}
	})

	stdout, _, code := runCmd(t, exec.Command("claude", "-p", "hi"))
	require.Equal(t, 0, code)
	assert.Equal(t, "from-claude", stdout)

	stdout, _, code = runCmd(t, exec.Command("gh", "pr", "list"))
	require.Equal(t, 0, code)
	assert.Equal(t, "from-gh", stdout)

	// Invoking BinPath directly with an empty environment still reaches the mock via sidecar.
	emptyEnvCmd := exec.Command(claude.BinPath(), "-p", "isolated")
	emptyEnvCmd.Env = []string{}
	stdout, _, code = runCmd(t, emptyEnvCmd)
	require.Equal(t, 0, code)
	assert.Equal(t, "from-claude", stdout)

	assert.Len(t, claude.Calls(), 2)
	assert.Len(t, gh.Calls(), 1)
}

func TestMock_SequentialStatefulHandler(t *testing.T) {
	var attempt atomic.Int64
	m := mockcli.New(t, "seqcli", func(mockcli.Call) mockcli.Result {
		switch attempt.Add(1) {
		case 1:
			return mockcli.Result{Stderr: "retry\n", ExitCode: 1}
		case 2:
			return mockcli.Result{Stdout: "ready\n"}
		default:
			return mockcli.Result{Stderr: "unexpected call\n", ExitCode: 99}
		}
	})

	_, stderr, code := runCmd(t, exec.Command("seqcli", "step"))
	assert.Equal(t, 1, code)
	assert.Equal(t, "retry\n", stderr)

	stdout, stderr, code := runCmd(t, exec.Command("seqcli", "step"))
	assert.Equal(t, 0, code)
	assert.Equal(t, "ready\n", stdout)
	assert.Empty(t, stderr)

	_, stderr, code = runCmd(t, exec.Command("seqcli", "step"))
	assert.Equal(t, 99, code)
	assert.Equal(t, "unexpected call\n", stderr)

	assert.Len(t, m.Calls(), 3)
}

func TestMock_ConcurrentInvocations(t *testing.T) {
	const workers = 4
	release := make(chan struct{})
	var count atomic.Int64

	m := mockcli.New(t, "parcli", func(c mockcli.Call) mockcli.Result {
		if count.Add(1) == workers {
			close(release)
		}
		select {
		case <-release:
			return mockcli.Result{Stdout: strings.Join(c.Args, ",")}
		case <-time.After(10 * time.Second):
			return mockcli.Result{Stderr: "timed out waiting for concurrent workers", ExitCode: 1}
		}
	})

	var wg sync.WaitGroup
	results := make([]string, workers)
	errs := make([]error, workers)
	for i := range workers {
		wg.Go(func() {
			arg := fmt.Sprintf("worker-%d", i)
			out, err := exec.Command(m.BinPath(), arg).Output()
			results[i] = string(out)
			errs[i] = err
		})
	}
	wg.Wait()

	for i := range workers {
		require.NoError(t, errs[i])
		assert.Equal(t, fmt.Sprintf("worker-%d", i), results[i])
	}
	assert.Len(t, m.Calls(), workers)
}

func TestMock_ShimFailsLoudlyOnServerAndSidecarErrors(t *testing.T) {
	base := mockcli.New(t, "errcli", func(mockcli.Call) mockcli.Result {
		return mockcli.Result{}
	})
	shimBytes, err := os.ReadFile(base.BinPath())
	require.NoError(t, err)

	binName := "errcli"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}

	t.Run("MissingSidecar", func(t *testing.T) {
		binPath := filepath.Join(t.TempDir(), binName)
		require.NoError(t, os.WriteFile(binPath, shimBytes, 0o755))

		_, stderr, code := runCmd(t, exec.Command(binPath))
		assert.NotEqual(t, 0, code)
		assert.Contains(t, stderr, "read mockcli endpoint sidecar")
	})

	t.Run("EmptySidecar", func(t *testing.T) {
		binPath := filepath.Join(t.TempDir(), binName)
		require.NoError(t, os.WriteFile(binPath, shimBytes, 0o755))
		require.NoError(t, os.WriteFile(binPath+".mockcli", []byte("  \n"), 0o600))

		_, stderr, code := runCmd(t, exec.Command(binPath))
		assert.NotEqual(t, 0, code)
		assert.Contains(t, stderr, "empty mockcli endpoint URL")
	})

	t.Run("ServerErrorStatus", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "handler exploded", http.StatusInternalServerError)
		}))
		t.Cleanup(srv.Close)

		binPath := filepath.Join(t.TempDir(), binName)
		require.NoError(t, os.WriteFile(binPath, shimBytes, 0o755))
		require.NoError(t, os.WriteFile(binPath+".mockcli", []byte(srv.URL), 0o600))

		_, stderr, code := runCmd(t, exec.Command(binPath))
		assert.NotEqual(t, 0, code)
		assert.Contains(t, stderr, "500 Internal Server Error")
		assert.Contains(t, stderr, "handler exploded")
	})

	t.Run("WindowsExeSuffixNotDuplicated", func(t *testing.T) {
		if runtime.GOOS != "windows" {
			t.Skip("windows-specific .exe suffix behavior")
		}
		exeMock := mockcli.New(t, "wincli.exe", func(mockcli.Call) mockcli.Result {
			return mockcli.Result{Stdout: "ok"}
		})
		assert.Equal(t, "wincli.exe", filepath.Base(exeMock.BinPath()))
	})
}
