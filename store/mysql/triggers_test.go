package mysql

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

func TestTriggerValidation(t *testing.T) {
	job := store.JobKey{Namespace: "ns", Name: "job"}
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	key, _ := store.ScheduledDedupKey(job, at)
	a := store.Trigger{ID: "id", Job: job, Type: store.Scheduled, DedupKey: key, ConfigVersion: 1, ScheduledAt: at}
	if err := validateTrigger(a); err != nil {
		t.Fatal(err)
	}
	b := a
	b.ConfigVersion++
	b.ID = "other"
	if !sameRequest(a, b) {
		t.Fatal("logical identity changed")
	}
	b.TargetInstance = "other"
	if sameRequest(a, b) {
		t.Fatal("target mismatch")
	}
	b = a
	b.ScheduledAt = at.Add(time.Second)
	if !errors.Is(validateTrigger(b), store.ErrInvalid) {
		t.Fatal("accepted mismatched scheduled key")
	}
}

func TestClaimValidation(t *testing.T) {
	s := &Store{}
	_, err := s.Claim(context.Background(), store.ClaimRequest{Namespace: "ns", InstanceID: "id", TTL: time.Second})
	if !errors.Is(err, store.ErrNoWork) {
		t.Fatal(err)
	}
	if validTTL(time.Nanosecond) || validTTL(0) || !validTTL(time.Second) {
		t.Fatal("invalid TTL validation")
	}
	a, err := randomID()
	if err != nil {
		t.Fatal(err)
	}
	b, err := randomID()
	if err != nil || a == b || len(a) != 32 {
		t.Fatal("invalid random ID")
	}
}

func TestCompletionValidation(t *testing.T) {
	delay := time.Second
	c := store.Completion{Namespace: "ns", TriggerID: "id", ClaimToken: "token", State: store.Failed, RetryAfter: &delay}
	if err := validateCompletion(c); err != nil {
		t.Fatal(err)
	}
	c.State = store.Succeeded
	if !errors.Is(validateCompletion(c), store.ErrInvalid) {
		t.Fatal("accepted successful retry")
	}
	c.RetryAfter = nil
	c.State = store.ExecutionLost
	if !errors.Is(validateCompletion(c), store.ErrInvalid) {
		t.Fatal("accepted explicit lost completion")
	}
}
