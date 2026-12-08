package cronkit

import "sync"

// ExecutionStore is a synchronous local history sink. Implementations must
// be concurrency safe, return snapshots, and must not call back into Manager.
// Durable, fallible storage will use a separate transactional contract.
type ExecutionStore interface {
	Record(Execution)
	List() []Execution
}

type MemoryStore struct {
	mu      sync.Mutex
	limit   int
	history []Execution
}

func NewMemoryStore(limit int) *MemoryStore {
	if limit <= 0 {
		limit = 1000
	}
	return &MemoryStore{limit: limit}
}

func (s *MemoryStore) Record(e Execution) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = append(s.history, e)
	if len(s.history) > s.limit {
		copy(s.history, s.history[len(s.history)-s.limit:])
		s.history = s.history[:s.limit]
	}
}

func (s *MemoryStore) List() []Execution {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Execution(nil), s.history...)
}
