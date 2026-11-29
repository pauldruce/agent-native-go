package history

import "github.com/pauldruce/agent-native-go/internal/entities"

type MemoryStore struct {
	records []entities.Record
}

func New() *MemoryStore {
	return &MemoryStore{records: make([]entities.Record, 0)}
}

func (m *MemoryStore) Save(record entities.Record) error {
	m.records = append(m.records, record)
	return nil
}

func (m *MemoryStore) GetRecent(limit int) ([]entities.Record, error) {
	if limit <= 0 || limit > len(m.records) {
		limit = len(m.records)
	}
	start := len(m.records) - limit
	return m.records[start:], nil
}
