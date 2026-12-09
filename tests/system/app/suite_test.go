// +ci:depends_on github.com/pauldruce/agent-native-go/cmd/app
// +ci:artifact dist/app

package system_test

import (
	"testing"

	"github.com/pauldruce/agent-native-go/internal/testutil/sysbin"
	"github.com/stretchr/testify/suite"
)

type SystemTestSuite struct {
	suite.Suite
	binPath string
}

func (s *SystemTestSuite) SetupSuite() {
	s.binPath = sysbin.FindOrBuild(s.T(), "app")
}

func TestSystemSuite(t *testing.T) {
	suite.Run(t, new(SystemTestSuite))
}
