package checkapi_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/checkapi"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckAPICompatibility_GitRepoDetachedHeadAndDeletions(t *testing.T) {
	setupRepo := func(t *testing.T) string {
		t.Helper()
		runGit := func(dir string, args ...string) {
			cmd := exec.Command("git", args...)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, "git %v failed: %s", args, string(out))
		}

		tmp := t.TempDir()
		runGit(tmp, "init", "-b", "main")
		runGit(tmp, "config", "user.name", "Test")
		runGit(tmp, "config", "user.email", "test@example.com")

		require.NoError(t, os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/pubapi\n\ngo 1.26.0\n"), 0644))
		sdkDir := filepath.Join(tmp, "pkg", "sdk")
		require.NoError(t, os.MkdirAll(sdkDir, 0755))
		require.NoError(t, os.WriteFile(filepath.Join(sdkDir, "sdk.go"), []byte("package sdk\nfunc Connect(host string) error { return nil }\n"), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(sdkDir, "extra.go"), []byte("package sdk\nfunc Extra() int { return 1 }\n"), 0644))
		runGit(tmp, "add", ".")
		runGit(tmp, "commit", "-m", "initial")

		out, err := exec.Command("git", "-C", tmp, "rev-parse", "HEAD").Output()
		require.NoError(t, err)
		runGit(tmp, "update-ref", "refs/remotes/origin/main", string(out[:len(out)-1]))
		runGit(tmp, "checkout", "--detach", "HEAD")
		runGit(tmp, "branch", "-D", "main")
		return tmp
	}

	t.Run("DetachedHeadOriginMainCatchesBreakingChange", func(t *testing.T) {
		tmp := setupRepo(t)
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "pkg/sdk/sdk.go"), []byte("package sdk\nfunc Connect(host string, port int) error { return nil }\n"), 0644))
		t.Chdir(tmp)

		err := checkapi.CheckAPICompatibility("main")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "breaking API changes")
	})

	t.Run("DeletedExportedFileDetectedAsBreaking", func(t *testing.T) {
		tmp := setupRepo(t)
		require.NoError(t, os.Remove(filepath.Join(tmp, "pkg/sdk/extra.go")))
		t.Chdir(tmp)

		err := checkapi.CheckAPICompatibility("main")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "breaking API changes")
	})

	t.Run("DeletedEntirePackageDetectedAsBreaking", func(t *testing.T) {
		tmp := setupRepo(t)
		require.NoError(t, os.RemoveAll(filepath.Join(tmp, "pkg/sdk")))
		t.Chdir(tmp)

		err := checkapi.CheckAPICompatibility("main")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "removed")
	})
}
