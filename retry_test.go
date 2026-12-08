package cronkit

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestRetryHistory(t *testing.T) {
	m := New()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	defer m.Shutdown(ctx)
	var calls int32
	err := m.Register(JobDefinition{Name: "retry", Schedule: "0 0 1 1 *", Enabled: true, Retry: RetryPolicy{MaxAttempts: 3, InitialBackoff: time.Millisecond}, Handler: func(context.Context) error {
		if atomic.AddInt32(&calls, 1) < 3 {
			return errors.New("temporary")
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	id, err := m.Trigger("retry")
	if err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		h := m.ListExecutions()
		if len(h) == 3 && h[2].Status == "success" {
			for i, e := range h {
				if e.TriggerID != id || e.Attempt != i+1 {
					t.Fatalf("history: %+v", h)
				}
			}
			return
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatalf("history: %+v", h)
		}
	}
}

func TestRetryCancel(t *testing.T) {
	m := New()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	defer m.Shutdown(ctx)
	if err := m.Register(JobDefinition{Name: "retry", Schedule: "0 0 1 1 *", Enabled: true, Retry: RetryPolicy{MaxAttempts: 2, InitialBackoff: time.Hour}, Handler: func(context.Context) error { return errors.New("temporary") }}); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Trigger("retry"); err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		for _, e := range m.ListExecutions() {
			if e.Attempt == 2 && e.Status == "pending" {
				if err := m.CancelExecution(e.ID); err != nil {
					t.Fatal(err)
				}
				for _, v := range m.ListExecutions() {
					if v.ID == e.ID && v.Status == "cancelled" {
						return
					}
				}
				t.Fatal("missing cancellation")
			}
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestBackoff(t *testing.T) {
	p := RetryPolicy{InitialBackoff: time.Second, MaxBackoff: 3 * time.Second, Exponential: true}
	for i, want := range []time.Duration{time.Second, 2 * time.Second, 3 * time.Second, 3 * time.Second} {
		if got := p.delay(i + 1); got != want {
			t.Fatalf("attempt %d: %v", i+1, got)
		}
	}
}
