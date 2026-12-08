package cronkit

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound   = errors.New("cronkit: job not found")
	ErrDuplicate  = errors.New("cronkit: duplicate job")
	ErrPaused     = errors.New("cronkit: job paused")
	ErrNotRunning = errors.New("cronkit: manager not running")
	ErrConflict   = errors.New("cronkit: config version conflict")
	ErrBusy       = errors.New("cronkit: execution capacity exhausted")
	ErrClosed     = errors.New("cronkit: manager closed")
)

type ConcurrencyPolicy string

const (
	Forbid ConcurrencyPolicy = ""
	Allow  ConcurrencyPolicy = "allow"
	Queue  ConcurrencyPolicy = "queue"
)

type JobHandler func(context.Context) error

type JobDefinition struct {
	Name        string
	Schedule    string
	Timezone    string
	Enabled     bool
	Timeout     time.Duration
	Handler     JobHandler
	Retry       RetryPolicy
	Concurrency ConcurrencyPolicy
}

type JobInfo struct {
	Name        string
	Schedule    string
	Timezone    string
	Enabled     bool
	Version     uint64
	Next        time.Time
	Concurrency ConcurrencyPolicy
}

type Execution struct {
	ID          uint64
	TriggerID   uint64
	Attempt     int
	AvailableAt time.Time
	JobName     string
	TriggerType string
	Status      string
	QueuedAt    time.Time
	StartedAt   time.Time
	FinishedAt  time.Time
	Error       string
}
