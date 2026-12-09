package postbuild_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/postbuild"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSelectSystemTestPackagesFromAffected(t *testing.T) {
	root := shared.FindModuleRoot()

	t.Run("EmptyAffectedSkipsStage3", func(t *testing.T) {
		selected, err := postbuild.SelectSystemTestPackagesFromAffected(root, nil, false)
		require.NoError(t, err)
		assert.Empty(t, selected, "clean or non-system affected runs should skip post-build tests")
	})

	t.Run("WorkerOnlySelectsWorkerSuiteOnly", func(t *testing.T) {
		selected, err := postbuild.SelectSystemTestPackagesFromAffected(root, []string{
			"github.com/pauldruce/agent-native-go/cmd/worker",
			"github.com/pauldruce/agent-native-go/tests/system/worker",
		}, false)
		require.NoError(t, err)
		assert.Equal(t, []string{"github.com/pauldruce/agent-native-go/tests/system/worker"}, selected)
	})

	t.Run("FullRunSelectsAllSystemSuites", func(t *testing.T) {
		selected, err := postbuild.SelectSystemTestPackagesFromAffected(root, nil, true)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{
			"github.com/pauldruce/agent-native-go/tests/system/app",
			"github.com/pauldruce/agent-native-go/tests/system/worker",
		}, selected)
	})

	t.Run("LayoutAgnosticArtifactDirectiveSuiteSelected", func(t *testing.T) {
		tmp := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/mod\n\ngo 1.26.0\n"), 0644))
		e2eDir := filepath.Join(tmp, "e2e")
		require.NoError(t, os.MkdirAll(e2eDir, 0755))
		require.NoError(t, os.WriteFile(filepath.Join(e2eDir, "cli_test.go"), []byte("// +ci:depends_on example.com/mod/cmd/cli\n// +ci:artifact dist/cli\npackage e2e_test\nimport \"testing\"\nfunc TestCLI(t *testing.T) {}\n"), 0644))

		selected, err := postbuild.SelectSystemTestPackagesFromAffected(tmp, []string{"example.com/mod/e2e"}, false)
		require.NoError(t, err)
		assert.Equal(t, []string{"example.com/mod/e2e"}, selected)
	})
}
