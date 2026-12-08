package cronkit

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestManualLifecycle(t *testing.T) {
	m := New()
	defer m.Shutdown(context.Background())
	started := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	if err := m.Register(JobDefinition{Name: "sync", Schedule: "0 0 1 1 *", Enabled: true, Handler: func(ctx context.Context) error { close(started); <-release; return nil }}); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	id, err := m.Trigger("sync")
	if err != nil || id == 0 {
		t.Fatalf("trigger: %d %v", id, err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("handler not started")
	}
	if _, err = m.Trigger("sync"); !errors.Is(err, ErrBusy) {
		t.Fatalf("expected busy: %v", err)
	}
	if err = m.Pause("sync"); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Trigger("sync"); !errors.Is(err, ErrPaused) {
		t.Fatalf("expected paused: %v", err)
	}
	info, err := m.GetJob("sync")
	if err != nil || info.Enabled {
		t.Fatalf("info: %+v %v", info, err)
	}
	if err = m.UpdateSchedule("sync", "*/5 * * * *", "UTC", info.Version); err != nil {
		t.Fatal(err)
	}
	if err = m.UpdateSchedule("sync", "* * * * *", "UTC", info.Version); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict: %v", err)
	}
	if err = m.Resume("sync"); err != nil {
		t.Fatal(err)
	}
}

func TestPanicHistory(t *testing.T) {
	m := New()
	if err := m.Register(JobDefinition{Name: "panic", Schedule: "0 0 1 1 *", Enabled: true, Handler: func(context.Context) error { panic("boom") }}); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Trigger("panic"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := m.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	h := m.ListExecutions()
	if len(h) != 1 || h[0].Status != "failed" || h[0].Error != "boom" {
		t.Fatalf("history: %+v", h)
	}
}

func TestNilPanicHistory(t *testing.T) {
	m := New()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	defer m.Shutdown(ctx)
	if err := m.Register(JobDefinition{Name: "nil-panic", Schedule: "0 0 1 1 *", Enabled: true, Handler: func(context.Context) error { panic(nil) }}); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Trigger("nil-panic"); err != nil {
		t.Fatal(err)
	}
	if err := m.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	h := m.ListExecutions()
	if len(h) != 1 || h[0].Status != "failed" || h[0].Error == "" {
		t.Fatalf("history: %+v", h)
	}
}
