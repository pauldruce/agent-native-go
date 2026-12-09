package wire_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/wire"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupWireFixture(t *testing.T) string {
	t.Helper()
	repoRoot := shared.FindModuleRoot()
	tmp := t.TempDir()

	// Reuse root go.mod/go.sum so `go tool github.com/google/wire/cmd/wire` runs offline from cache.
	for _, f := range []string{"go.mod", "go.sum"} {
		data, err := os.ReadFile(filepath.Join(repoRoot, f))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(tmp, f), data, 0644))
	}

	appDir := filepath.Join(tmp, "cmd", "demo")
	require.NoError(t, os.MkdirAll(appDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(appDir, "main.go"), []byte("package main\nfunc main() {}\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(appDir, "wire.go"), []byte(`//go:build wireinject

package main

import "github.com/google/wire"

type Greeting string

func provideGreeting() Greeting { return "hello" }

func InitGreeting() Greeting {
	wire.Build(provideGreeting)
	return ""
}
`), 0644))

	return tmp
}

func TestRunWireAndWireCheck_MW15(t *testing.T) {
	cmd := wire.NewCmd()
	assert.Equal(t, "wire", cmd.Use)
	checkCmd, _, err := cmd.Find([]string{"check"})
	require.NoError(t, err)
	assert.Equal(t, "check", checkCmd.Use)

	t.Run("NoWirePackagesExitsZero", func(t *testing.T) {
		tmp := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/nowire\n\ngo 1.26.0\n"), 0644))
		require.NoError(t, wire.RunWire(tmp))
		require.NoError(t, wire.RunWireCheck(tmp))
	})

	t.Run("SyncedAndStaleWireGen", func(t *testing.T) {
		tmp := setupWireFixture(t)

		// Generate wire_gen.go cleanly.
		require.NoError(t, wire.RunWire(tmp))
		require.NoError(t, wire.RunWireCheck(tmp))

		// Mutate wire.go without regenerating wire_gen.go -> non-zero error with diff.
		wirePath := filepath.Join(tmp, "cmd", "demo", "wire.go")
		mutated := `//go:build wireinject

package main

import "github.com/google/wire"

type Greeting string

func provideNewGreeting() Greeting { return "hi-there" }

func InitGreeting() Greeting {
	wire.Build(provideNewGreeting)
	return ""
}
`
		require.NoError(t, os.WriteFile(wirePath, []byte(mutated), 0644))

		err := wire.RunWireCheck(tmp)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "diff")
	})
}
