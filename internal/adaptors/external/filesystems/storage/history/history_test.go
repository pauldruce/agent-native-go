package history_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pauldruce/agent-native-go/internal/adaptors/external/filesystems/storage/history"
	"github.com/pauldruce/agent-native-go/internal/entities"
)

func TestMemoryStore(t *testing.T) {
	s := history.New()

	require.NoError(t, s.Save(entities.Record{Operation: "add", Result: 5}))
	require.NoError(t, s.Save(entities.Record{Operation: "mul", Result: 20}))

	recent, err := s.GetRecent(1)
	require.NoError(t, err)
	require.Len(t, recent, 1)
	assert.Equal(t, entities.Record{Operation: "mul", Result: 20}, recent[0])

	all, err := s.GetRecent(10)
	require.NoError(t, err)
	require.Len(t, all, 2)

	unlimited, err := s.GetRecent(0)
	require.NoError(t, err)
	require.Len(t, unlimited, 2)
	assert.Equal(t, "add", unlimited[0].Operation)
	assert.Equal(t, "mul", unlimited[1].Operation)
}
