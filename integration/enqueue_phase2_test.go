package integration

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

func TestEnqueueManualConcurrent(t *testing.T) {
	db, s := database(t)
	db.SetMaxOpenConns(20)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	ids := make(chan string, 100)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		tr := store.Trigger{ID: unique(t), Job: j.Key, Type: store.Manual, DedupKey: "m:shared", ConfigVersion: j.Version}
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := s.Enqueue(ctx, tr)
			if err != nil {
				t.Error(err)
				return
			}
			ids <- got.ID
		}()
	}
	wg.Wait()
	close(ids)
	var winner string
	for id := range ids {
		if winner != "" && winner != id {
			t.Fatal("different winners")
		}
		winner = id
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_triggers WHERE namespace=?", j.Key.Namespace).Scan(&n); err != nil || n != 1 || winner == "" {
		t.Fatal(n, winner, err)
	}
}

func TestEnqueueUniqueConstraints(t *testing.T) {
	db, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	k := createJob(t, ctx, s, unique(t))
	other := j
	other.Key.Name = "other"
	other, err := s.CreateJob(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	a := store.Trigger{ID: unique(t), Job: j.Key, Type: store.Manual, DedupKey: "m:a", ConfigVersion: j.Version}
	b := a
	b.ID, b.DedupKey = unique(t), "m:b"
	for _, tr := range []store.Trigger{a, b} {
		if _, err := s.Enqueue(ctx, tr); err != nil {
			t.Fatal(err)
		}
	}
	for _, job := range []store.JobConfig{k, other} {
		tr := a
		tr.Job, tr.ConfigVersion, tr.DedupKey = job.Key, job.Version, "m:collision"
		if _, err := s.Enqueue(ctx, tr); !errors.Is(err, store.ErrConflict) {
			t.Fatal("global primary collision", err)
		}
	}
	// Both unique constraints refer to different existing rows. Existing
	// dedup takes precedence over the caller's ID, as in the baseline.
	replay := b
	replay.ID = a.ID
	if got, err := s.Enqueue(ctx, replay); err != nil || got.ID != b.ID {
		t.Fatal(got, err)
	}
	replay.TargetInstance = "different"
	if _, err := s.Enqueue(ctx, replay); !errors.Is(err, store.ErrConflict) {
		t.Fatal(err)
	}
	for _, tr := range []store.Trigger{a, b} {
		got, err := s.GetTrigger(ctx, j.Key.Namespace, tr.ID)
		if err != nil || got.DedupKey != tr.DedupKey || got.Job != tr.Job || got.TargetInstance != "" || got.State != store.Pending {
			t.Fatal(got, err)
		}
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_triggers WHERE namespace IN (?,?)", j.Key.Namespace, k.Key.Namespace).Scan(&n); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}

func TestEnqueueConfigRace(t *testing.T) {
	for _, pause := range []bool{false, true} {
		db, s := database(t)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		j := createJob(t, ctx, s, unique(t))
		start := make(chan struct{})
		done := make(chan error, 1)
		go func() {
			<-start
			next := j
			next.Enabled = !pause
			next.Schedule = "*/2 * * * *"
			_, err := s.UpdateJob(ctx, next, j.Version)
			done <- err
		}()
		close(start)
		var wg sync.WaitGroup
		for i := 0; i < 40; i++ {
			tr := store.Trigger{ID: unique(t), Job: j.Key, Type: store.Manual, DedupKey: "m:" + unique(t), ConfigVersion: j.Version}
			wg.Add(1)
			go func() {
				defer wg.Done()
				got, err := s.Enqueue(ctx, tr)
				if err == nil {
					if got.ConfigVersion != j.Version {
						t.Error("wrong admitted version", got)
					}
					return
				}
				if (pause && !errors.Is(err, store.ErrJobDisabled)) || (!pause && !errors.Is(err, store.ErrStaleConfig)) {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		tr := store.Trigger{ID: unique(t), Job: j.Key, Type: store.Manual, DedupKey: "m:after", ConfigVersion: j.Version}
		_, err := s.Enqueue(ctx, tr)
		if (pause && !errors.Is(err, store.ErrJobDisabled)) || (!pause && !errors.Is(err, store.ErrStaleConfig)) {
			t.Fatal("post-update admission", err)
		}
		if !pause {
			tr.ConfigVersion++
			if _, err := s.Enqueue(ctx, tr); err != nil {
				t.Fatal(err)
			}
		}
	}
}
