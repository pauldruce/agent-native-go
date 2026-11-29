package checkapi_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/checkapi"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/exp/apidiff"
)

func TestAPIDiffDetection(t *testing.T) {
	t.Run("Identical APIs return no changes", func(t *testing.T) {
		fset := token.NewFileSet()
		src1 := `package sdk
// Version 1 comment
func DoWork(val int) error { return nil }
type Client struct { Timeout int }
`
		src2 := `package sdk
// Version 2 modified comment - should be completely ignored
func DoWork(val int) error { 
    // internal implementation change
    return nil 
}
type Client struct { Timeout int }
`
		f1, err := parser.ParseFile(fset, "sdk.go", src1, 0)
		if err != nil {
			t.Fatal(err)
		}
		f2, err := parser.ParseFile(fset, "sdk.go", src2, 0)
		if err != nil {
			t.Fatal(err)
		}

		conf := types.Config{}
		p1, err := conf.Check("sdk", fset, []*ast.File{f1}, nil)
		if err != nil {
			t.Fatal(err)
		}
		p2, err := conf.Check("sdk", fset, []*ast.File{f2}, nil)
		if err != nil {
			t.Fatal(err)
		}

		report := apidiff.Changes(p1, p2)
		if len(report.Changes) != 0 {
			t.Fatalf("expected 0 API changes for comment/internal tweak, got %d changes", len(report.Changes))
		}
	})

	t.Run("Compatible additive change detected", func(t *testing.T) {
		fset := token.NewFileSet()
		src1 := `package sdk
func Compute(x int) int { return x }
`
		src2 := `package sdk
func Compute(x int) int { return x }
func NewHelper() string { return "ok" }
`
		f1, _ := parser.ParseFile(fset, "sdk.go", src1, 0)
		f2, _ := parser.ParseFile(fset, "sdk.go", src2, 0)

		conf := types.Config{}
		p1, _ := conf.Check("sdk", fset, []*ast.File{f1}, nil)
		p2, _ := conf.Check("sdk", fset, []*ast.File{f2}, nil)

		report := apidiff.Changes(p1, p2)
		if len(report.Changes) != 1 {
			t.Fatalf("expected 1 change, got %d", len(report.Changes))
		}
		if !report.Changes[0].Compatible {
			t.Fatalf("expected change to be compatible, got incompatible: %s", report.Changes[0].Message)
		}
	})

	t.Run("Incompatible breaking change detected", func(t *testing.T) {
		fset := token.NewFileSet()
		src1 := `package sdk
func Connect(host string) error { return nil }
`
		src2 := `package sdk
func Connect(host string, port int) error { return nil }
`
		f1, _ := parser.ParseFile(fset, "sdk.go", src1, 0)
		f2, _ := parser.ParseFile(fset, "sdk.go", src2, 0)

		conf := types.Config{}
		p1, _ := conf.Check("sdk", fset, []*ast.File{f1}, nil)
		p2, _ := conf.Check("sdk", fset, []*ast.File{f2}, nil)

		report := apidiff.Changes(p1, p2)
		if len(report.Changes) == 0 {
			t.Fatal("expected breaking change to be detected, got 0 changes")
		}
		if report.Changes[0].Compatible {
			t.Fatalf("expected incompatible change, got compatible: %s", report.Changes[0].Message)
		}
	})
}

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
