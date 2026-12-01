package arch_test

import (
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/arch"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildMap_DerivedPackageCounts(t *testing.T) {
	tmp := writeValidTempRepo(t)
	report, err := arch.BuildMap(tmp, defaultManifestPath)
	require.NoError(t, err)

	assert.Equal(t, "example.com/demo", report.Module)
	require.Len(t, report.Containers, 3)

	byID := make(map[string]arch.ContainerSummary)
	for _, c := range report.Containers {
		byID[c.ID] = c
	}
	// cmd/api reaches cmd/api + internal/entities + internal/adaptors/ext (3), NOT internal/adaptors/unused
	assert.Equal(t, 3, byID["api"].PackageCount)
	// cmd/worker reaches cmd/worker + internal/entities (2)
	assert.Equal(t, 2, byID["worker"].PackageCount)
	// internal/tools/helper reaches itself (1)
	assert.Equal(t, 1, byID["helper"].PackageCount)
}

func TestInspect_ContainerSystemAndPackage(t *testing.T) {
	tmp := writeValidTempRepo(t)

	t.Run("Container", func(t *testing.T) {
		rep, err := arch.Inspect(tmp, defaultManifestPath, "api", 50)
		require.NoError(t, err)
		assert.Equal(t, "container", rep.Kind)
		assert.Contains(t, rep.DocExcerpt, "C4 Level 2: Containers")
		assert.Equal(t, []string{"tests/system"}, rep.SystemTests)
		assert.Equal(t, 3, rep.TotalPackages)
		assert.False(t, rep.Truncated)
	})

	t.Run("ContainerLimitTruncation", func(t *testing.T) {
		rep, err := arch.Inspect(tmp, defaultManifestPath, "api", 1)
		require.NoError(t, err)
		assert.Len(t, rep.Packages, 1)
		assert.Equal(t, 3, rep.TotalPackages)
		assert.True(t, rep.Truncated)
	})

	t.Run("ExternalSystem", func(t *testing.T) {
		rep, err := arch.Inspect(tmp, defaultManifestPath, "ext-cli", 50)
		require.NoError(t, err)
		assert.Equal(t, "system", rep.Kind)
		require.Len(t, rep.Packages, 1)
		assert.Equal(t, "internal/adaptors/ext", rep.Packages[0].RelPath)
	})

	t.Run("SharedPackageListsAllOwningContainers", func(t *testing.T) {
		rep, err := arch.Inspect(tmp, defaultManifestPath, "internal/entities", 50)
		require.NoError(t, err)
		assert.Equal(t, "package", rep.Kind)
		assert.Equal(t, []string{"api", "worker"}, rep.Containers)
		require.Len(t, rep.Packages, 1)
		assert.ElementsMatch(t, []string{"cmd/api", "cmd/worker"}, rep.Packages[0].ImportedBy)
	})

	t.Run("InspectIncludesProductionGoFiles", func(t *testing.T) {
		rep, err := arch.Inspect(tmp, defaultManifestPath, "api", 50)
		require.NoError(t, err)
		var apiSnap *arch.PackageSnapshot
		for i := range rep.Packages {
			if rep.Packages[i].RelPath == "cmd/api" {
				apiSnap = &rep.Packages[i]
				break
			}
		}
		require.NotNil(t, apiSnap)
		assert.Equal(t, []string{"main.go"}, apiSnap.GoFiles)
	})

	t.Run("InspectDocSectionIgnoresFencedHeadingsAndPropagatesErrors", func(t *testing.T) {
		rep, err := arch.Inspect(tmp, defaultManifestPath, "api", 50)
		require.NoError(t, err)
		assert.Contains(t, rep.DocExcerpt, "# Fake Fenced Heading")
		assert.Contains(t, rep.DocExcerpt, "## Tilde Fenced Heading")

		mutateManifest(t, tmp, func(s string) string {
			return strings.Replace(s, "doc: docs/architecture.md#c4-level-2-containers", "doc: docs/architecture.md#fake-fenced-heading", 1)
		})

		_, err = arch.Inspect(tmp, defaultManifestPath, "api", 50)
		require.Error(t, err)
	})
}
