package cronkit

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPendingInvalidation(t *testing.T) {
	for _, action := range []string{"pause", "update", "shutdown"} {
		t.Run(action, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			m := New()
			defer m.Shutdown(ctx)
			release := make(chan struct{})
			defer close(release)
			if err := m.Register(JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Concurrency: Queue, Handler: func(ctx context.Context) error {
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
			first, err := m.Trigger("job")
			if err != nil {
				t.Fatal(err)
			}
			second, err := m.Trigger("job")
			if err != nil {
				t.Fatal(err)
			}
			switch action {
			case "pause":
				err = m.Pause("job")
			case "update":
				err = m.UpdateSchedule("job", "0 0 2 1 *", "", 1)
			case "shutdown":
				// Cancel the active handler only after shutdown has closed admission.
				done := make(chan error, 1)
				go func() { done <- m.Shutdown(ctx) }()
				ticker := time.NewTicker(time.Millisecond)
				defer ticker.Stop()
				for {
					m.mu.Lock()
					closed := m.closed
					m.mu.Unlock()
					if closed {
						break
					}
					select {
					case <-ticker.C:
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					}
				}
				if err = m.CancelExecution(first); err != nil {
					t.Fatal(err)
				}
				err = <-done
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range m.ListExecutions() {
				if e.ID == second && e.Status == "cancelled" {
					return
				}
			}
			t.Fatal("pending execution was not cancelled")
		})
	}
}

func TestRetryInvalidatedByPause(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	m := New()
	defer m.Shutdown(ctx)
	if err := m.Register(JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Retry: RetryPolicy{MaxAttempts: 2, InitialBackoff: time.Hour}, Handler: func(context.Context) error { return errors.New("temporary") }}); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Trigger("job"); err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for m.Stats().DelayedRetries != 1 {
		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if err := m.Pause("job"); err != nil {
		t.Fatal(err)
	}
	if m.Stats().DelayedRetries != 0 {
		t.Fatal("retry remains pending")
	}
	for _, e := range m.ListExecutions() {
		if e.Attempt == 2 && e.Status == "cancelled" {
			return
		}
	}
	t.Fatal("missing cancelled retry")
}

func TestObserverOverflow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	entered := make(chan struct{})
	release := make(chan struct{})
	m, err := NewWithOptions(Options{EventBuffer: 1, Observers: []Observer{ObserverFunc(func(e Event) {
		if e.JobName == "first" {
			close(entered)
			<-release
		}
	})}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(ctx)
	defer close(release)
	for _, name := range []string{"first", "second", "third"} {
		if err = m.Register(JobDefinition{Name: name, Schedule: "0 0 1 1 *", Handler: func(context.Context) error { return nil }}); err != nil {
			t.Fatal(err)
		}
		if name == "first" {
			select {
			case <-entered:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
	}
	if s := m.Stats(); s.DroppedEvents != 1 || s.Jobs != 3 {
		t.Fatalf("stats: %+v", s)
	}
}
