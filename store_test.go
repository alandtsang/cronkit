package cronkit

import "testing"

func TestMemoryStoreSnapshot(t *testing.T) {
	s := NewMemoryStore(2)
	for i := uint64(1); i <= 3; i++ {
		s.Record(Execution{ID: i})
	}
	h := s.List()
	if len(h) != 2 || h[0].ID != 2 || h[1].ID != 3 {
		t.Fatalf("history: %+v", h)
	}
	h[0].ID = 99
	if s.List()[0].ID != 2 {
		t.Fatal("snapshot aliases store")
	}
}
