package vibe_test

import (
	"errors"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/vibe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestRouterEngine_DefaultBackend(t *testing.T) {
	claudeMock := NewMockBackend(t)
	agyMock := NewMockBackend(t)

	agyMock.EXPECT().Calculate("what is 2 + 2?").Return("agy-answer", nil).Once()

	router := vibe.NewRouter(map[string]vibe.Backend{
		"claude": claudeMock,
		"agy":    agyMock,
	}, "agy")

	result, err := router.Calculate("what is 2 + 2?")
	require.NoError(t, err)
	assert.Equal(t, "agy-answer", result)
}

func TestRouterEngine_ExplicitPrefixRouting(t *testing.T) {
	claudeMock := NewMockBackend(t)
	agyMock := NewMockBackend(t)

	claudeMock.EXPECT().Calculate("what is 5 * 5?").Return("claude-answer", nil).Once()

	router := vibe.NewRouter(map[string]vibe.Backend{
		"claude": claudeMock,
		"agy":    agyMock,
	}, "agy")

	result, err := router.Calculate("claude: what is 5 * 5?")
	require.NoError(t, err)
	assert.Equal(t, "claude-answer", result)
}

func TestRouterEngine_NoFallbackOnError(t *testing.T) {
	claudeMock := NewMockBackend(t)
	agyMock := NewMockBackend(t)

	claudeMock.EXPECT().Calculate("what is 3 * 3?").Return("", errors.New("claude auth token expired")).Once()

	router := vibe.NewRouter(map[string]vibe.Backend{
		"claude": claudeMock,
		"agy":    agyMock,
	}, "claude")

	result, err := router.Calculate("what is 3 * 3?")
	require.Error(t, err)
	assert.Empty(t, result)
	assert.Contains(t, err.Error(), "claude auth token expired")
}

func TestRouterEngine_UnknownBackend(t *testing.T) {
	router := vibe.NewRouter(map[string]vibe.Backend{}, "nonexistent")
	_, err := router.Calculate("calculate 10 / 2")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown vibe backend")
}

func TestClaudeEngine_WithMockClient(t *testing.T) {
	mockClient := NewMockClaudeClient(t)
	mockClient.EXPECT().Prompt(mock.Anything, "what is 2 + 2?").Return("4", nil).Once()

	engine := vibe.NewClaude(mockClient)
	result, err := engine.Calculate("what is 2 + 2?")
	require.NoError(t, err)
	assert.Equal(t, "4", result)
}

func TestClaudeEngine_NilClientError(t *testing.T) {
	engine := vibe.NewClaude(nil)
	_, err := engine.Calculate("1 + 1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "claude client not initialized")
}

func TestAgyEngine_ExplicitMissingBinary(t *testing.T) {
	engine := vibe.NewAgyWithPath("/nonexistent/bin/agy")
	_, err := engine.Calculate("1 + 1")
	require.Error(t, err)
}
