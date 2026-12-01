// +ci:depends_on github.com/pauldruce/agent-native-go/cmd/worker
// +ci:artifact dist/worker
package worker_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/testutil/sysbin"
	"github.com/stretchr/testify/suite"
)

type WorkerTestSuite struct {
	suite.Suite
	binPath string
}

func (s *WorkerTestSuite) SetupSuite() {
	s.binPath = sysbin.FindOrBuild(s.T(), "worker", "-ldflags", "-s -w -X 'main.Version=1.0.0-dev'")
	s.Require().NotEmpty(s.binPath, "worker binary path must be resolved")
}

func (s *WorkerTestSuite) TestWorkerVersion() {
	cmd := exec.Command(s.binPath, "--version")
	out, err := cmd.CombinedOutput()
	s.Require().NoError(err, "worker --version failed: %s", string(out))

	text := strings.TrimSpace(string(out))
	s.True(strings.HasPrefix(text, "worker version"), "expected 'worker version ...', got: %s", text)
}

func (s *WorkerTestSuite) TestWorkerExecution() {
	cmd := exec.Command(s.binPath, "--task", "analytics", "--count", "5")
	out, err := cmd.CombinedOutput()
	s.Require().NoError(err, "worker execution failed: %s", string(out))

	text := strings.TrimSpace(string(out))
	s.Contains(text, "task 'analytics'", "expected output to mention task name")
	s.Contains(text, "result=10", "expected output to calculate result=10")
}

func TestWorkerSuite(t *testing.T) {
	suite.Run(t, new(WorkerTestSuite))
}
