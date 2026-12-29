package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestPRHousekeepingWorkflowYAMLAndSecurityContracts(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(shared.FindModuleRoot(), ".github/workflows/pr-housekeeping.yml"))
	require.NoError(t, err)
	doc := string(raw)

	var parsed map[string]any
	require.NoError(t, yaml.Unmarshal(raw, &parsed))

	assert.NotContains(t, doc, "pull_request_target")
	assert.Contains(t, doc, "persist-credentials: false")
	assert.Contains(t, doc, "ref: main")

	perms, ok := parsed["permissions"].(map[string]any)
	require.True(t, ok, "top-level permissions: {} must be explicitly empty")
	assert.Empty(t, perms)

	jobs := parsed["jobs"].(map[string]any)
	assert.Equal(t, map[string]any{"contents": "read", "pull-requests": "read"}, jobs["update-open-prs"].(map[string]any)["permissions"])
	assert.Equal(t, map[string]any{"contents": "read", "pull-requests": "write"}, jobs["cleanup-stale-drafts"].(map[string]any)["permissions"])

	assert.Regexp(t, `uses:\s+actions/create-github-app-token@[0-9a-f]{40}\b`, doc)
	assert.Contains(t, doc, "permission-contents: write")
	assert.Contains(t, doc, "permission-pull-requests: write")

	for line := range strings.SplitSeq(doc, "\n") {
		if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "if:") {
			assert.NotContains(t, trimmed, "secrets.", "if: expressions cannot reference secrets directly")
		}
	}
}
