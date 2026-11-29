package shared_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveBaseRef_IgnoresAllZeroBeforeSHA(t *testing.T) {
	t.Setenv("CI_BASE_REF", "0000000000000000000000000000000000000000")
	assert.Equal(t, "main", shared.ResolveBaseRef(""))

	t.Setenv("CI_BASE_REF", "release/v2")
	assert.Equal(t, "release/v2", shared.ResolveBaseRef(""))
	assert.Equal(t, "custom-flag", shared.ResolveBaseRef("custom-flag"))
}

func TestResolveGitRef_DetachedHeadOriginFallback(t *testing.T) {
	tmp := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = tmp
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "git %v failed: %s", args, string(out))
	}

	runGit("init", "-b", "main")
	runGit("config", "user.name", "Test")
	runGit("config", "user.email", "test@example.com")
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "README.md"), []byte("hi\n"), 0644))
	runGit("add", "README.md")
	runGit("commit", "-m", "init")

	shaOut, err := exec.Command("git", "-C", tmp, "rev-parse", "HEAD").Output()
	require.NoError(t, err)
	runGit("update-ref", "refs/remotes/origin/main", string(shaOut[:len(shaOut)-1]))
	runGit("checkout", "--detach", "HEAD")
	runGit("branch", "-D", "main")

	resolved, ok := shared.ResolveGitRef(tmp, "main")
	assert.True(t, ok)
	assert.Equal(t, "origin/main", resolved)
	assert.NotEmpty(t, shared.GitCommitSHA(tmp, "HEAD"))
}

func TestResolveJUnitReportPath_EnvOverridesDefault(t *testing.T) {
	t.Setenv("TEST_JUNIT_FILE", "")
	assert.Equal(t, "report.xml", shared.ResolveJUnitReportPath("report.xml"))

	t.Setenv("TEST_JUNIT_FILE", "custom-junit.xml")
	assert.Equal(t, "custom-junit.xml", shared.ResolveJUnitReportPath("report.xml"))
	assert.Equal(t, "custom-junit.xml", shared.ResolveJUnitReportPath(""))
}
