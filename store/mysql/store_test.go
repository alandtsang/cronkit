package mysql

import (
	"database/sql"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

func TestNew(t *testing.T) {
	if _, err := New(nil); !errors.Is(err, store.ErrInvalid) {
		t.Fatal(err)
	}
}

func TestValidateJob(t *testing.T) {
	base := store.JobConfig{Key: store.JobKey{Namespace: "ns", Name: "job"}, Schedule: "@every 1s", Concurrency: store.Forbid}
	if err := validateJob(base); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*store.JobConfig){
		func(j *store.JobConfig) { j.Key.Name = "" },
		func(j *store.JobConfig) { j.Key.Namespace = strings.Repeat("x", 129) },
		func(j *store.JobConfig) { j.Schedule = "invalid" },
		func(j *store.JobConfig) { j.Timezone = "Invalid/Zone" },
		func(j *store.JobConfig) { j.Timeout = -time.Second },
		func(j *store.JobConfig) { j.Concurrency = "invalid" },
		func(j *store.JobConfig) { j.Retry.Jitter = math.NaN() },
		func(j *store.JobConfig) { j.Retry.MaxAttempts = 2 },
	} {
		j := base
		change(&j)
		if err := validateJob(j); !errors.Is(err, store.ErrInvalid) {
			t.Fatalf("accepted invalid job: %+v", j)
		}
	}
}

func TestValidateInstance(t *testing.T) {
	i := store.Instance{Namespace: "ns", ID: "one", State: store.Online}
	if err := validateInstance(i); err != nil {
		t.Fatal(err)
	}
	data, err := instanceJobs(i)
	if err != nil || string(data) != "[]" {
		t.Fatalf("jobs: %s %v", data, err)
	}
	i.Jobs = []string{"a", "a"}
	if err := validateInstance(i); !errors.Is(err, store.ErrInvalid) {
		t.Fatal(err)
	}
}

func TestDBError(t *testing.T) {
	if !errors.Is(dbError(sql.ErrNoRows), store.ErrNotFound) {
		t.Fatal("missing not-found mapping")
	}
	cause := errors.New("driver error")
	if !errors.Is(dbError(cause), cause) || dbError(nil) != nil {
		t.Fatal("driver error not preserved")
	}
}
