// Package observe provides bounded, best-effort operation telemetry.
package observe

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/alandtsang/cronkit/store"
)

type Result string

const OK Result = "ok"

type Event struct {
	Operation string
	Duration  time.Duration
	Result    Result
}

// Sink owns a bounded channel. Slow consumers drop events rather than
// blocking transactions, workers or lease renewals.
type Sink struct {
	dropped atomic.Uint64
	events  chan Event
}

func New(capacity int) *Sink {
	if capacity < 1 || capacity > 65536 {
		panic("cronkit/observe: capacity outside 1..65536")
	}
	return &Sink{events: make(chan Event, capacity)}
}

func (s *Sink) Events() <-chan Event { return s.events }
func (s *Sink) Dropped() uint64      { return s.dropped.Load() }

func (s *Sink) Record(operation string, start time.Time, result Result) {
	if s == nil {
		return
	}
	select {
	case s.events <- Event{Operation: operation, Duration: time.Since(start), Result: result}:
	default:
		s.dropped.Add(1)
	}
}

func Classify(err error) Result {
	switch {
	case err == nil:
		return OK
	case errors.Is(err, store.ErrNoWork):
		return "no_work"
	case errors.Is(err, store.ErrClaimLost):
		return "claim_lost"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, store.ErrConflict):
		return "conflict"
	case errors.Is(err, store.ErrInvalid):
		return "invalid"
	default:
		return "error"
	}
}
