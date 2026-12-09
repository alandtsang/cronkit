// Package management provides namespace-scoped HTTP management for CronKit.
package management

import (
	"context"
	"errors"

	"github.com/alandtsang/cronkit"
	"github.com/alandtsang/cronkit/store"
)

// Backend must return jobs only from its configured namespace.
type Backend interface {
	ListJobs(context.Context) ([]store.JobConfig, error)
	GetJob(context.Context, string) (store.JobConfig, error)
}

// HistoryBackend and InstanceBackend are optional read capabilities.
type HistoryBackend interface {
	ListExecutions(context.Context, store.ExecutionQuery) (store.ExecutionPage, error)
	GetExecution(context.Context, string) (store.Execution, error)
}

type InstanceBackend interface {
	ListInstances(context.Context) ([]cronkit.InstanceInfo, error)
}

var _ HistoryBackend = (*cronkit.DurableManager)(nil)
var _ InstanceBackend = (*cronkit.DurableManager)(nil)

// DurableBackend adapts a durable manager without exposing its store.
func DurableBackend(m *cronkit.DurableManager) (Backend, error) {
	if m == nil {
		return nil, errors.New("management: nil durable manager")
	}
	return m, nil
}

var _ Backend = (*cronkit.DurableManager)(nil)
