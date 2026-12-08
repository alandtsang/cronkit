package cronkit

import (
	"context"
	"errors"
	"time"

	"github.com/alandtsang/cronkit/locker"
)

// LockConfig enables lease-based mutual exclusion. Namespace and Owner must
// identify the application and manager instance respectively.
type LockConfig struct {
	Locker    locker.Locker
	Namespace string
	Owner     string
	TTL       time.Duration
}

// NewWithLocking configures locking before the manager starts.
func NewWithLocking(store ExecutionStore, config LockConfig) (*Manager, error) {
	if config.Locker == nil || config.Namespace == "" || config.Owner == "" || config.TTL < 3*time.Millisecond {
		return nil, errors.New("cronkit: invalid lock configuration")
	}
	m := NewWithStore(store)
	m.locking = &config
	return m, nil
}

func (m *Manager) acquireLease(ctx context.Context, name string) (locker.Lease, error) {
	c := m.locking
	opctx, cancel := context.WithTimeout(ctx, c.TTL/3)
	defer cancel()
	return c.Locker.Acquire(opctx, c.Namespace+":"+name, locker.AcquireOptions{Owner: c.Owner, TTL: c.TTL})
}

// Renewal deliberately outlives handler cancellation until the handler returns.
func maintainLease(lease locker.Lease, ttl time.Duration, cancelHandler context.CancelFunc) (func(), <-chan error) {
	ctx, stop := context.WithCancel(context.Background())
	result := make(chan error, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		finished := false
		defer func() {
			if !finished {
				recover()
				cancelHandler()
				result <- locker.ErrLost
			}
		}()
		ticker := time.NewTicker(ttl / 3)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				finished = true
				result <- nil
				return
			case <-ticker.C:
				opctx, finish := context.WithTimeout(context.Background(), ttl/3)
				started := time.Now()
				err := lease.Renew(opctx, ttl)
				if err == nil && (opctx.Err() != nil || time.Since(started) >= ttl/3) {
					err = locker.ErrLost
				}
				finish()
				if err != nil {
					cancelHandler()
					finished = true
					result <- err
					return
				}
			}
		}
	}()
	return func() { stop(); <-done }, result
}

// CancelExecution requests cooperative cancellation of an active execution.
func (m *Manager) CancelExecution(id uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cancel, ok := m.cancels[id]
	if !ok {
		if m.cancelRetryLocked(id, "cancelled before retry") {
			return nil
		}
		for i, p := range m.queue {
			if p.execution.ID == id {
				m.removePendingLocked(i)
				m.finishPendingLocked(p, "cancelled", "cancelled before execution")
				return nil
			}
		}
		return ErrNotFound
	}
	cancel()
	return nil
}
