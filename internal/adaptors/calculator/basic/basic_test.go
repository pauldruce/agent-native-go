package basic_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/basic"
)

// +ci:spec CALC-001
func TestBasicCalculator(t *testing.T) {
	eng := basic.New()

	assert.Equal(t, 5, eng.Add(2, 3))
	assert.Equal(t, 12, eng.Multiply(4, 3))

	div, err := eng.Divide(10, 2)
	require.NoError(t, err)
	assert.Equal(t, 5, div)

	_, err = eng.Divide(10, 0)
	require.Error(t, err)
}
