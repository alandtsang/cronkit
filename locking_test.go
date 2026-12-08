package cronkit

import (
	"context"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/locker/memory"
)

func TestLockedExecutionCancellation(t *testing.T) {
	l := memory.New()
	m, err := NewWithLocking(nil, LockConfig{Locker: l, Namespace: "test", Owner: "one", TTL: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	defer m.Shutdown(ctx)
	started := make(chan struct{})
	err = m.Register(JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Handler: func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	id, err := m.Trigger("job")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err = m.CancelExecution(id); err != nil {
		t.Fatal(err)
	}
	if err = m.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	h := m.ListExecutions()
	if len(h) != 1 || h[0].Status != "cancelled" {
		t.Fatalf("history: %+v", h)
	}
}
