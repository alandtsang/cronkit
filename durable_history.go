package cronkit

import (
	"context"

	"github.com/alandtsang/cronkit/store"
)

// ListExecutions always scopes history to this manager's namespace.
func (m *DurableManager) ListExecutions(ctx context.Context, q store.ExecutionQuery) (store.ExecutionPage, error) {
	if q.Namespace != "" && q.Namespace != m.opts.Namespace {
		return store.ExecutionPage{}, store.ErrInvalid
	}
	q.Namespace = m.opts.Namespace
	return m.opts.Store.ListExecutions(ctx, q)
}

// GetExecution retrieves an execution within this manager's namespace.
func (m *DurableManager) GetExecution(ctx context.Context, id string) (store.Execution, error) {
	return m.opts.Store.GetExecution(ctx, m.opts.Namespace, id)
}
