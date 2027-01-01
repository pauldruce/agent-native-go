// +ci:requires matlab
package matlab_test

import (
	"context"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/adaptors/external/matlab"
	"github.com/pauldruce/agent-native-go/internal/dependencies"
	"github.com/pauldruce/agent-native-go/internal/testutil/requirements"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

// MATLABClientTestSuite verifies external MATLAB CLI client operations across catalog releases.
type MATLABClientTestSuite struct {
	suite.Suite
	version string
	client  *matlab.Client
}

func (s *MATLABClientTestSuite) SetupSuite() {
	binPath := requirements.RequireTool(s.T(), "matlab", s.version)
	if binPath == "" {
		s.T().SkipNow()
	}

	s.client = matlab.NewClientWithVersion(s.version)
}

// TestOnePlusOne verifies arithmetic calculation via client Eval.
func (s *MATLABClientTestSuite) TestOnePlusOne() {
	result, err := s.client.Eval(context.Background(), "disp(1+1)")
	s.Require().NoError(err)
	s.Equal("2", result)
}

// TestRandomRange verifies that generated uniform random numbers fall within [0, 1].
func (s *MATLABClientTestSuite) TestRandomRange() {
	result, err := s.client.Eval(context.Background(), "r = rand(1, 100); disp(all(r >= 0 & r <= 1))")
	s.Require().NoError(err)
	s.Equal("1", result, "expected all rand() outputs to fall within [0, 1]")
}

// TestRandomDimensions verifies rand generates matrices with expected dimensions.
func (s *MATLABClientTestSuite) TestRandomDimensions() {
	result, err := s.client.Eval(context.Background(), "disp(size(rand(3, 4)))")
	s.Require().NoError(err)
	fields := strings.Fields(result)
	s.Require().Len(fields, 2, "expected 2 dimension numbers: %s", result)
	s.Equal("3", fields[0])
	s.Equal("4", fields[1])
}

// TestMatrixMultiplication verifies matrix linear algebra calculations.
func (s *MATLABClientTestSuite) TestMatrixMultiplication() {
	result, err := s.client.Eval(context.Background(), "disp(mtimes([1 2; 3 4], [1; 0]))")
	s.Require().NoError(err)
	fields := strings.Fields(result)
	s.Require().Len(fields, 2, "expected 2 matrix elements in output: %s", result)
	s.Equal("1", fields[0])
	s.Equal("3", fields[1])
}

// TestMATLABClientIntegration runs the external MATLAB client integration suite across all versions.
func TestMATLABClientIntegration(t *testing.T) {
	spec, ok := dependencies.Catalog["matlab"]
	require.True(t, ok, "matlab not found in dependency catalog")

	for _, ver := range spec.Versions {
		t.Run(ver, func(t *testing.T) {
			suite.Run(t, &MATLABClientTestSuite{
				version: ver,
			})
		})
	}
}
