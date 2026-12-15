package mysql

import (
	"context"
	"database/sql"
	"testing"

	"github.com/alandtsang/cronkit/store"
)

func BenchmarkDisabledStore(b *testing.B) {
	s := &Store{}
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := s.GetJob(ctx, store.JobKey{}); err != store.ErrInvalid {
			b.Fatal(err)
		}
	}
}

func BenchmarkDisabledTransaction(b *testing.B) {
	db := sql.OpenDB(&telemetryDriver{})
	defer db.Close()
	s, err := New(db)
	if err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	fn := func(*sql.Tx) error { return nil }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := s.transaction(ctx, fn); err != nil {
			b.Fatal(err)
		}
	}
}
