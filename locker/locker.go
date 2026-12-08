// Package locker defines a lease contract for future distributed providers.
package locker

import (
	"context"
	"errors"
	"time"
)

var (
	ErrHeld    = errors.New("cronkit: lock held")
	ErrLost    = errors.New("cronkit: lease lost")
	ErrInvalid = errors.New("cronkit: invalid lease request")
)

type AcquireOptions struct {
	Owner string
	TTL   time.Duration
}

type Locker interface {
	Acquire(context.Context, string, AcquireOptions) (Lease, error)
}

type Lease interface {
	Key() string
	Token() string
	Renew(context.Context, time.Duration) error
	Release(context.Context) error
}
