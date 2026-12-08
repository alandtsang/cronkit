package cronkit

import (
	"context"
	"time"
)

func (m *DurableManager) recordHeartbeat(at time.Time) {
	m.heartbeatMu.Lock()
	defer m.heartbeatMu.Unlock()
	m.lastHeartbeat = at
}

func (m *DurableManager) heartbeatFresh(now time.Time) bool {
	m.heartbeatMu.Lock()
	defer m.heartbeatMu.Unlock()
	return !m.lastHeartbeat.IsZero() && now.Sub(m.lastHeartbeat) < m.opts.OfflineAfter
}

// RecoverExpired performs one bounded recovery batch in this namespace.
// The provider atomically marks expired claims and executions lost.
func (m *DurableManager) RecoverExpired(ctx context.Context) (int, error) {
	return m.opts.Store.RecoverExpired(ctx, m.opts.Namespace, m.opts.RecoveryBatch)
}

func (m *DurableManager) recoveryLoop(ctx context.Context) {
	defer m.wg.Done()
	ticker := time.NewTicker(m.opts.RecoveryInterval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		op, cancel := context.WithTimeout(ctx, m.opts.LeaseTTL/3)
		err := safeDurableCall(func() error {
			_, err := m.RecoverExpired(op)
			return err
		})
		cancel()
		if ctx.Err() == nil {
			m.report(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
