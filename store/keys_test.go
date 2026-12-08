package store

import (
	"testing"
	"time"
)

func TestScheduledDedupKey(t *testing.T) {
	job := JobKey{Namespace: "ns", Name: "job"}
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	a, err := ScheduledDedupKey(job, at)
	if err != nil {
		t.Fatal(err)
	}
	b, err := ScheduledDedupKey(job, at.In(time.FixedZone("east", 8*3600)))
	if err != nil || a != b {
		t.Fatalf("same instant: %q %q %v", a, b, err)
	}
	c, _ := ScheduledDedupKey(job, at.Add(time.Second))
	d, _ := ScheduledDedupKey(JobKey{Namespace: "other", Name: "job"}, at)
	if a == c || a == d {
		t.Fatal("distinct requests collided")
	}
	if _, err := ScheduledDedupKey(job, at.Add(time.Nanosecond)); err != ErrInvalid {
		t.Fatalf("precision: %v", err)
	}
	if _, err := ScheduledDedupKey(JobKey{}, at); err != ErrInvalid {
		t.Fatalf("invalid job: %v", err)
	}
	if _, err := ScheduledDedupKey(job, time.Time{}); err != ErrInvalid {
		t.Fatalf("invalid time: %v", err)
	}
}

func TestManualDedupKey(t *testing.T) {
	a, err := ManualDedupKey(JobKey{Namespace: "a:b", Name: "c"}, "d")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := ManualDedupKey(JobKey{Namespace: "a", Name: "b:c"}, "d")
	c, _ := ManualDedupKey(JobKey{Namespace: "a:b", Name: "c"}, "e")
	if a == b || a == c {
		t.Fatal("distinct requests collided")
	}
	if _, err := ManualDedupKey(JobKey{Namespace: "a", Name: "b"}, ""); err != ErrInvalid {
		t.Fatalf("empty request: %v", err)
	}
}
