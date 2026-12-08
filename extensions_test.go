package cronkit

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func TestMiddlewareOrderAndMetadata(t *testing.T) {
	var order []string
	wrap := func(name string) Middleware {
		return func(next JobHandler) JobHandler {
			return func(ctx context.Context) error {
				order = append(order, name+":before")
				err := next(ctx)
				order = append(order, name+":after")
				return err
			}
		}
	}
	m, err := NewWithOptions(Options{Middleware: []Middleware{wrap("a"), wrap("b")}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	defer m.Shutdown(ctx)
	if err = m.Register(JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Handler: func(ctx context.Context) error {
		e, ok := ExecutionFromContext(ctx)
		if !ok || e.JobName != "job" || e.ID == 0 {
			t.Error("missing execution metadata")
		}
		order = append(order, "handler")
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	if err = m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Trigger("job"); err != nil {
		t.Fatal(err)
	}
	if err = m.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(order, []string{"a:before", "b:before", "handler", "b:after", "a:after"}) {
		t.Fatalf("order: %v", order)
	}
}

func TestObserverIsolation(t *testing.T) {
	var events []Event
	m, err := NewWithOptions(Options{Observers: []Observer{
		ObserverFunc(func(Event) { panic("observer") }),
		ObserverFunc(func(e Event) { events = append(events, e) }),
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	defer m.Shutdown(ctx)
	if err = m.Register(JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Handler: func(context.Context) error { return nil }}); err != nil {
		t.Fatal(err)
	}
	if err = m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Trigger("job"); err != nil {
		t.Fatal(err)
	}
	if err = m.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[2].Type != EventExecutionFinished || events[2].Execution.Status != "success" {
		t.Fatalf("events: %+v", events)
	}
	if s := m.Stats(); s.Running != 0 || s.Jobs != 1 || s.DroppedEvents != 0 {
		t.Fatalf("stats: %+v", s)
	}
}
