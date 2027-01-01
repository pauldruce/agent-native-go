package scientific_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/scientific"
)

// +ci:spec CALC-002
func TestScientificCalculator(t *testing.T) {
	eng := scientific.New()

	got, err := eng.Power(2, 4)
	require.NoError(t, err)
	assert.Equal(t, 16, got)

	got, err = eng.Power(2, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, got)

	_, err = eng.Power(2, -1)
	require.Error(t, err)
}
