package cronkit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/locker"
	"github.com/alandtsang/cronkit/locker/memory"
)

func TestScheduledExecution(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	m := New()
	defer m.Shutdown(ctx)
	ran := make(chan Execution, 1)
	err := m.Register(JobDefinition{
		Name: "scheduled", Schedule: "@every 1s", Enabled: true,
		Handler: func(ctx context.Context) error {
			e, _ := ExecutionFromContext(ctx)
			select {
			case ran <- e:
			default:
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-ran:
		if e.TriggerType != "scheduled" {
			t.Fatalf("execution: %+v", e)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := m.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	for _, e := range m.ListExecutions() {
		if e.TriggerType == "scheduled" && e.Status == "success" {
			return
		}
	}
	t.Fatal("missing successful scheduled execution")
}

func TestListJobsAndStaleCallback(t *testing.T) {
	ctx := context.Background()
	m := New()
	defer m.Shutdown(ctx)
	if len(m.ListJobs()) != 0 {
		t.Fatal("expected empty registry")
	}
	for _, name := range []string{"a", "b"} {
		if err := m.Register(JobDefinition{Name: name, Schedule: "0 0 1 1 *", Enabled: name == "a", Handler: func(context.Context) error { return nil }}); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	old := m.cron.Entry(m.jobs["a"].entry).Job
	if err := m.Pause("a"); err != nil {
		t.Fatal(err)
	}
	old.Run()
	if err := m.Resume("a"); err != nil {
		t.Fatal(err)
	}
	old.Run()
	if err := m.UpdateSchedule("a", "0 0 2 1 *", "UTC", 3); err != nil {
		t.Fatal(err)
	}
	old.Run()
	jobs := m.ListJobs()
	if len(jobs) != 2 {
		t.Fatalf("jobs: %+v", jobs)
	}
	for _, j := range jobs {
		switch j.Name {
		case "a":
			if !j.Enabled || j.Version != 4 || j.Schedule != "0 0 2 1 *" {
				t.Fatalf("job: %+v", j)
			}
		case "b":
			if j.Enabled || !j.Next.IsZero() {
				t.Fatalf("job: %+v", j)
			}
		default:
			t.Fatalf("unexpected job: %+v", j)
		}
	}
	if len(m.ListExecutions()) != 0 {
		t.Fatal("stale callback admitted execution")
	}
}

type panicReleaseLease struct {
	locker.Lease
}

func (panicReleaseLease) Release(context.Context) error {
	panic(nil)
}

func TestReleaseLeasePanic(t *testing.T) {
	if err := releaseLease(context.Background(), panicReleaseLease{}); !errors.Is(err, locker.ErrLost) {
		t.Fatalf("release error: %v", err)
	}
}

func TestInvalidOptions(t *testing.T) {
	for _, o := range []Options{
		{MaxWorkers: -1},
		{MaxQueueSize: -1},
		{EventBuffer: -1},
		{Locking: &LockConfig{}},
		{Middleware: []Middleware{nil}},
		{Observers: []Observer{nil}},
	} {
		if m, err := NewWithOptions(o); err == nil {
			m.Shutdown(context.Background())
			t.Fatalf("accepted invalid options: %+v", o)
		}
	}
	m, err := NewWithOptions(Options{Locking: &LockConfig{Locker: memory.New(), Namespace: "test", Owner: "one", TTL: time.Second}})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestRetryPredicatePanic(t *testing.T) {
	p := RetryPolicy{Retryable: func(error) bool { panic("predicate") }}
	if canRetry(p, errors.New("failure")) {
		t.Fatal("panicking predicate allowed retry")
	}
}
