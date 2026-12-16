package integration

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

func TestClockExpiredClaimRace(t *testing.T) {
	db, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	i := store.Instance{Namespace: j.Key.Namespace, ID: unique(t), State: store.Online, Jobs: []string{j.Key.Name}}
	if err := s.RegisterInstance(ctx, i); err != nil {
		t.Fatal(err)
	}
	for k := 0; k < 10; k++ {
		id := unique(t)
		if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version}); err != nil {
			t.Fatal(err)
		}
		c, err := s.Claim(ctx, store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, "UPDATE cron_triggers SET lease_until=UTC_TIMESTAMP(6)-INTERVAL 1 SECOND WHERE id=?", id); err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(3)
		go func() {
			defer wg.Done()
			<-start
			if _, err := s.RenewClaim(ctx, i.Namespace, id, c.Token, time.Minute); !errors.Is(err, store.ErrClaimLost) {
				t.Error("renew", err)
			}
		}()
		go func() {
			defer wg.Done()
			<-start
			if err := s.Complete(ctx, store.Completion{Namespace: i.Namespace, TriggerID: id, ClaimToken: c.Token, State: store.Succeeded}); !errors.Is(err, store.ErrClaimLost) {
				t.Error("complete", err)
			}
		}()
		go func() {
			defer wg.Done()
			<-start
			if _, err := s.RecoverExpired(ctx, i.Namespace, 10); err != nil {
				t.Error("recover", err)
			}
		}()
		close(start)
		wg.Wait()
		// SKIP LOCKED may defer recovery until the competing transaction exits.
		if _, err := s.RecoverExpired(ctx, i.Namespace, 10); err != nil {
			t.Fatal(err)
		}
		tr, err := s.GetTrigger(ctx, i.Namespace, id)
		if err != nil || tr.State != store.Lost {
			t.Fatal(tr, err)
		}
		e, err := s.GetExecution(ctx, i.Namespace, c.Execution.ID)
		if err != nil || e.State != store.ExecutionLost {
			t.Fatal(e, err)
		}
	}
}

func TestClockScheduledSlotReplay(t *testing.T) {
	_, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	at := time.Now().UTC().Truncate(time.Minute)
	seen := make(map[time.Time]string)
	for _, slot := range []time.Time{at, at.Add(time.Minute), at, at.Add(time.Minute)} {
		key, err := store.ScheduledDedupKey(j.Key, slot)
		if err != nil {
			t.Fatal(err)
		}
		tr, err := s.Enqueue(ctx, store.Trigger{ID: unique(t), Job: j.Key, Type: store.Scheduled, DedupKey: key, ConfigVersion: j.Version, ScheduledAt: slot})
		if err != nil {
			t.Fatal(err)
		}
		if old, ok := seen[slot]; ok && old != tr.ID {
			t.Fatal("duplicate slot", slot)
		}
		seen[slot] = tr.ID
	}
	if len(seen) != 2 || seen[at] == seen[at.Add(time.Minute)] {
		t.Fatal(seen)
	}
}
