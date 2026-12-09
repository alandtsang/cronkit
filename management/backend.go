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

// DurableBackend adapts a durable manager without exposing its store.
func DurableBackend(m *cronkit.DurableManager) (Backend, error) {
	if m == nil {
		return nil, errors.New("management: nil durable manager")
	}
	return m, nil
}

var _ Backend = (*cronkit.DurableManager)(nil)
