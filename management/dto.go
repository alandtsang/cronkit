package management

import (
	"strconv"
	"time"

	"github.com/alandtsang/cronkit/store"
)

type retryDTO struct {
	MaxAttempts      int     `json:"max_attempts"`
	InitialBackoffNS string  `json:"initial_backoff_ns"`
	MaxBackoffNS     string  `json:"max_backoff_ns"`
	Exponential      bool    `json:"exponential"`
	Jitter           float64 `json:"jitter"`
}

type jobDTO struct {
	Name        string                  `json:"name"`
	Schedule    string                  `json:"schedule"`
	Timezone    string                  `json:"timezone"`
	Enabled     bool                    `json:"enabled"`
	Version     string                  `json:"version"`
	TimeoutNS   string                  `json:"timeout_ns"`
	Concurrency store.ConcurrencyPolicy `json:"concurrency"`
	Retry       retryDTO                `json:"retry"`
	CreatedAt   time.Time               `json:"created_at"`
	UpdatedAt   time.Time               `json:"updated_at"`
}

func toJob(j store.JobConfig) jobDTO {
	return jobDTO{
		Name: j.Key.Name, Schedule: j.Schedule, Timezone: j.Timezone,
		Enabled: j.Enabled, Version: strconv.FormatUint(j.Version, 10),
		TimeoutNS: strconv.FormatInt(int64(j.Timeout), 10), Concurrency: j.Concurrency,
		Retry:     retryDTO{MaxAttempts: j.Retry.MaxAttempts, InitialBackoffNS: strconv.FormatInt(int64(j.Retry.InitialBackoff), 10), MaxBackoffNS: strconv.FormatInt(int64(j.Retry.MaxBackoff), 10), Exponential: j.Retry.Exponential, Jitter: j.Retry.Jitter},
		CreatedAt: j.CreatedAt.UTC(), UpdatedAt: j.UpdatedAt.UTC(),
	}
}
