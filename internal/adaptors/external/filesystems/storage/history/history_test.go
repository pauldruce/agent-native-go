package history_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pauldruce/agent-native-go/internal/adaptors/external/filesystems/storage/history"
	"github.com/pauldruce/agent-native-go/internal/entities"
)

func TestMemoryStore(t *testing.T) {
	s := history.New()

	require.NoError(t, s.Save(entities.Record{Operation: "add", Result: 5}))
	require.NoError(t, s.Save(entities.Record{Operation: "mul", Result: 20}))

	recent, err := s.GetRecent(1)
	if err != nil || len(recent) != 1 {
		t.Fatalf("GetRecent(1) failed: (%v, %v)", recent, err)
	}

	if recent[0].Operation != "mul" || recent[0].Result != 20 {
		t.Errorf("unexpected record: %+v", recent[0])
	}

	all, err := s.GetRecent(10)
	require.NoError(t, err)
	require.Len(t, all, 2)

	unlimited, err := s.GetRecent(0)
	require.NoError(t, err)
	require.Len(t, unlimited, 2)
	if unlimited[0].Operation != "add" || unlimited[1].Operation != "mul" {
		t.Errorf("unexpected records from GetRecent(0): %+v", unlimited)
	}
}
