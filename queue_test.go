package cronkit

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestQueueCapacityAndCancel(t *testing.T) {
	m, err := NewWithOptions(Options{MaxWorkers: 1, MaxQueueSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	release := make(chan struct{})
	defer m.Shutdown(ctx)
	defer close(release)
	if err = m.Register(JobDefinition{Name: "queue", Schedule: "0 0 1 1 *", Enabled: true, Concurrency: Queue, Handler: func(ctx context.Context) error {
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}}); err != nil {
		t.Fatal(err)
	}
	if err = m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Trigger("queue"); err != nil {
		t.Fatal(err)
	}
	id, err := m.Trigger("queue")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = m.Trigger("queue"); !errors.Is(err, ErrBusy) {
		t.Fatalf("expected busy: %v", err)
	}
	if err = m.CancelExecution(id); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range m.ListExecutions() {
		if e.ID == id && e.Status == "cancelled" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing cancelled execution")
	}
}

func TestQueueDispatch(t *testing.T) {
	m := New()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	defer m.Shutdown(ctx)
	started := make(chan struct{}, 2)
	release := make(chan struct{}, 2)
	if err := m.Register(JobDefinition{Name: "queue", Schedule: "0 0 1 1 *", Enabled: true, Concurrency: Queue, Handler: func(ctx context.Context) error {
		started <- struct{}{}
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}}); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := m.Trigger("queue"); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		release <- struct{}{}
	}
	if err := m.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	for _, e := range m.ListExecutions() {
		if e.Status != "success" {
			t.Fatalf("execution: %+v", e)
		}
	}
}

func TestAllowOverlap(t *testing.T) {
	m := New()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	defer m.Shutdown(ctx)
	started := make(chan struct{}, 2)
	if err := m.Register(JobDefinition{Name: "allow", Schedule: "0 0 1 1 *", Enabled: true, Concurrency: Allow, Handler: func(ctx context.Context) error {
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}}); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		id, err := m.Trigger("allow")
		if err != nil {
			t.Fatal(err)
		}
		defer m.CancelExecution(id)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
