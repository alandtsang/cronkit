package main

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/alandtsang/cronkit"
	"github.com/alandtsang/cronkit/locker/memory"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	finished := make(chan struct{}, 1)
	m, err := cronkit.NewWithOptions(cronkit.Options{
		MaxWorkers: 2,
		Locking:    &cronkit.LockConfig{Locker: memory.New(), Namespace: "example", Owner: "local", TTL: time.Second},
		Observers: []cronkit.Observer{cronkit.ObserverFunc(func(e cronkit.Event) {
			if e.Type == cronkit.EventExecutionFinished {
				log.Printf("attempt=%d status=%s", e.Execution.Attempt, e.Execution.Status)
				if e.Execution.Status == "success" {
					select {
					case finished <- struct{}{}:
					default:
					}
				}
			}
		})},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer m.Shutdown(ctx)
	err = m.Register(cronkit.JobDefinition{Name: "sync", Schedule: "0 0 1 1 *", Enabled: true, Concurrency: cronkit.Queue,
		Retry: cronkit.RetryPolicy{MaxAttempts: 2, InitialBackoff: 100 * time.Millisecond},
		Handler: func(ctx context.Context) error {
			e, _ := cronkit.ExecutionFromContext(ctx)
			if e.Attempt == 1 {
				return errors.New("temporary failure")
			}
			return nil
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	if err = m.Start(ctx); err != nil {
		log.Fatal(err)
	}
	if _, err = m.Trigger("sync"); err != nil {
		log.Fatal(err)
	}
	select {
	case <-finished:
	case <-ctx.Done():
		log.Fatal(ctx.Err())
	}
	if err = m.Shutdown(ctx); err != nil {
		log.Fatal(err)
	}
}
