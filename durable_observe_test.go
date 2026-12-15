package cronkit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/observe"
)

func TestHandlerTelemetry(t *testing.T) {
	failure := errors.New("handler failed")
	for _, tc := range []struct {
		name          string
		handler       JobHandler
		want          observe.Result
		panicExpected bool
	}{
		{"success", func(context.Context) error { return nil }, "ok", false},
		{"error", func(context.Context) error { return failure }, "error", false},
		{"panic", func(context.Context) error { panic("test") }, "abnormal_exit", true},
		{"timeout", func(ctx context.Context) error { <-ctx.Done(); return nil }, "timeout", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sink := observe.New(1)
			m := &DurableManager{observer: sink}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if tc.name == "timeout" {
				var stop context.CancelFunc
				ctx, stop = context.WithDeadline(ctx, time.Now().Add(-time.Second))
				defer stop()
			}
			func() {
				defer func() {
					if (recover() != nil) != tc.panicExpected {
						t.Error("unexpected panic behavior")
					}
				}()
				err := m.observeHandler(ctx, tc.handler)
				if tc.name == "error" && !errors.Is(err, failure) {
					t.Error(err)
				}
			}()
			select {
			case e := <-sink.Events():
				if e.Operation != "handler" || e.Result != tc.want || e.Duration < 0 {
					t.Fatal(e)
				}
			default:
				t.Fatal("missing handler event")
			}
		})
	}
}
