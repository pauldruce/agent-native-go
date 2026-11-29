package precommit_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/precommit"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupPrecommitFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, relDir := range []string{"cmd/app", "internal/entities"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, filepath.FromSlash(relDir)), 0755))
	}
	return root
}

func TestAnalyzeStaged(t *testing.T) {
	t.Run("IrrelevantFilesOnly", func(t *testing.T) {
		root := setupPrecommitFixture(t)
		plan := precommit.AnalyzeStaged(root, []string{"notes.txt", "images/logo.png"}, []string{"notes.txt"}, []string{"cmd/app"})

		assert.False(t, plan.HasRelevant)
		assert.Empty(t, plan.PartiallyStaged)
		assert.Empty(t, plan.LintTargets)
		assert.False(t, plan.NeedWireCheck)
	})

	t.Run("PartialStagingDetected", func(t *testing.T) {
		root := setupPrecommitFixture(t)
		plan := precommit.AnalyzeStaged(
			root,
			[]string{"AGENTS.md", "notes.txt"},
			[]string{"AGENTS.md", "other.txt"},
			[]string{"cmd/app"},
		)

		assert.True(t, plan.HasRelevant)
		assert.Equal(t, []string{"AGENTS.md"}, plan.PartiallyStaged)
		assert.Empty(t, plan.LintTargets)
		assert.False(t, plan.NeedWireCheck)
	})

	t.Run("GolangciConfigTriggersFullLint", func(t *testing.T) {
		root := setupPrecommitFixture(t)
		plan := precommit.AnalyzeStaged(
			root,
			[]string{"internal/entities/bad.go", ".golangci.yml"},
			nil,
			[]string{"cmd/app"},
		)

		assert.True(t, plan.HasRelevant)
		assert.Equal(t, []string{"./..."}, plan.LintTargets)
		assert.False(t, plan.NeedWireCheck)
	})

	t.Run("StagedGoFilesDeduplicateAndDetectWireAndRoot", func(t *testing.T) {
		root := setupPrecommitFixture(t)
		plan := precommit.AnalyzeStaged(
			root,
			[]string{
				"main.go",
				"cmd/app/extra_dep.go",
				"cmd/app/wire.go",
				"internal/entities/e.go",
			},
			nil,
			[]string{"cmd/app"},
		)

		assert.True(t, plan.HasRelevant)
		assert.Equal(t, []string{".", "./cmd/app", "./internal/entities"}, plan.LintTargets)
		assert.True(t, plan.NeedWireCheck)
	})

	t.Run("DeletedDirectorySkippedFromLintTargets", func(t *testing.T) {
		root := setupPrecommitFixture(t)
		plan := precommit.AnalyzeStaged(
			root,
			[]string{"internal/deletedpkg/old.go"},
			nil,
			[]string{"cmd/app"},
		)

		assert.True(t, plan.HasRelevant)
		assert.Empty(t, plan.LintTargets)
		assert.False(t, plan.NeedWireCheck)
	})
}
