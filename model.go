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

type JobHandler func(context.Context) error

type JobDefinition struct {
	Name     string
	Schedule string
	Timezone string
	Enabled  bool
	Timeout  time.Duration
	Handler  JobHandler
}

type JobInfo struct {
	Name     string
	Schedule string
	Timezone string
	Enabled  bool
	Version  uint64
	Next     time.Time
}

type Execution struct {
	ID          uint64
	JobName     string
	TriggerType string
	Status      string
	StartedAt   time.Time
	FinishedAt  time.Time
	Error       string
}

