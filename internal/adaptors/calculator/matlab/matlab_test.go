package matlab_test

import (
	"errors"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/matlab"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// +ci:spec CALC-003
func TestEngine_Eval_WithMockClient(t *testing.T) {
	client := NewMockClient(t)
	client.EXPECT().Eval(mock.Anything, "1+1").Return("2", nil).Once()

	eng := matlab.New(client)
	res, err := eng.Eval("1+1")
	require.NoError(t, err)
	assert.Equal(t, "2", res)
}

func TestEngine_Eval_ErrorFromMock(t *testing.T) {
	client := NewMockClient(t)
	client.EXPECT().Eval(mock.Anything, "1+1").Return("", errors.New("timeout")).Once()

	eng := matlab.New(client)
	_, err := eng.Eval("1+1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "timeout")
}

func TestEngine_Eval_NilClient(t *testing.T) {
	eng := matlab.New(nil)
	_, err := eng.Eval("1+1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not initialized")
}
