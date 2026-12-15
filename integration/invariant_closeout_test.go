package integration

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/alandtsang/cronkit"
	"github.com/alandtsang/cronkit/locker"
	ml "github.com/alandtsang/cronkit/locker/mysql"
	"github.com/alandtsang/cronkit/store"
)

func TestInvariantBacklogReopen(t *testing.T) {
	db, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	other := createJob(t, ctx, s, unique(t))
	ids := make(map[string]bool)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		id := unique(t)
		ids[id] = true
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			got, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version})
			if err != nil || got.ID != id {
				t.Error(got, err)
			}
		}(id)
	}
	wg.Wait()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	_, reopened := database(t)
	for _, job := range []store.JobConfig{j, other} {
		if err := reopened.RegisterInstance(ctx, store.Instance{Namespace: job.Key.Namespace, ID: "worker", State: store.Online, Jobs: []string{"job"}}); err != nil {
			t.Fatal(err)
		}
	}
	req := store.ClaimRequest{Namespace: other.Key.Namespace, InstanceID: "worker", Jobs: []string{"job"}, TTL: time.Minute}
	if _, err := reopened.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) {
		t.Fatal(err)
	}
	req.Namespace = j.Key.Namespace
	for i := 0; i < 100; i++ {
		c, err := reopened.Claim(ctx, req)
		if err != nil || !ids[c.Trigger.ID] || c.Trigger.Attempt != 1 {
			t.Fatal(c, err)
		}
		delete(ids, c.Trigger.ID)
		if _, err := reopened.RenewClaim(ctx, other.Key.Namespace, c.Trigger.ID, c.Token, time.Minute); !errors.Is(err, store.ErrClaimLost) {
			t.Fatal("cross namespace renew", err)
		}
		if err := reopened.Complete(ctx, store.Completion{Namespace: other.Key.Namespace, TriggerID: c.Trigger.ID, ClaimToken: c.Token, State: store.Succeeded}); !errors.Is(err, store.ErrClaimLost) {
			t.Fatal("cross namespace complete", err)
		}
		if err := reopened.Complete(ctx, store.Completion{Namespace: j.Key.Namespace, TriggerID: c.Trigger.ID, ClaimToken: c.Token, State: store.Succeeded}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := reopened.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) || len(ids) != 0 {
		t.Fatal(len(ids), err)
	}
}

func TestInvariantRetryTerminal(t *testing.T) {
	for _, change := range []bool{false, true} {
		_, s := database(t)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		j := createJob(t, ctx, s, unique(t))
		j.Retry.MaxAttempts = 2
		j.Retry.InitialBackoff = 200 * time.Millisecond
		j, err := s.UpdateJob(ctx, j, j.Version)
		if err != nil {
			t.Fatal(err)
		}
		req := store.ClaimRequest{Namespace: j.Key.Namespace, InstanceID: "worker", Jobs: []string{"job"}, TTL: time.Minute}
		if err := s.RegisterInstance(ctx, store.Instance{Namespace: req.Namespace, ID: req.InstanceID, State: store.Online, Jobs: req.Jobs}); err != nil {
			t.Fatal(err)
		}
		id := unique(t)
		if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version}); err != nil {
			t.Fatal(err)
		}
		want := 2
		if change {
			want = 1
		}
		for i := 1; i <= want; i++ {
			c, err := s.Claim(ctx, req)
			if err != nil || c.Trigger.ID != id || c.Trigger.Attempt != i {
				t.Fatal(c, err)
			}
			if change {
				if _, err := s.UpdateJob(ctx, j, j.Version); err != nil {
					t.Fatal(err)
				}
			}
			delay := time.Duration(0)
			if err := s.Complete(ctx, store.Completion{Namespace: req.Namespace, TriggerID: id, ClaimToken: c.Token, State: store.Failed, RetryAfter: &delay}); err != nil {
				t.Fatal(err)
			}
		}
		tr, err := s.GetTrigger(ctx, req.Namespace, id)
		if err != nil || tr.State != store.Completed {
			t.Fatal(tr, err)
		}
		if _, err := s.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) {
			t.Fatal(err)
		}
		p, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: req.Namespace, TriggerID: id})
		if err != nil || len(p.Items) != want {
			t.Fatal(p, err)
		}
		for _, e := range p.Items {
			if e.State != store.Failed {
				t.Fatal(e)
			}
		}
	}
}

func TestInvariantMySQLLockerUnavailable(t *testing.T) {
	_, s := database(t)
	lockDB, _ := database(t)
	l, err := ml.New(lockDB)
	if err != nil {
		t.Fatal(err)
	}
	if err := lockDB.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ns := unique(t)
	entered := make(chan struct{}, 1)
	m, err := cronkit.NewDurable(cronkit.DurableOptions{Store: s, Locker: l, Namespace: ns, InstanceID: unique(t), Workers: 1, PollInterval: 20 * time.Millisecond, LeaseTTL: 6 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Register(ctx, cronkit.JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Concurrency: cronkit.Forbid, Handler: func(context.Context) error {
		entered <- struct{}{}
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stop, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		if err := m.Shutdown(stop); err != nil {
			t.Error(err)
		}
	}()
	if _, err := m.Trigger(ctx, "job", "outage"); err != nil {
		t.Fatal(err)
	}
	for {
		p, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: ns})
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Items) == 1 && p.Items[0].State == store.Failed {
			break
		}
		select {
		case <-entered:
			t.Fatal("handler entered without job lease")
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
	select {
	case <-entered:
		t.Fatal("handler entered without job lease")
	default:
	}
}

func TestInvariantPauseDedupPrecedence(t *testing.T) {
	_, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	tr := store.Trigger{ID: unique(t), Job: j.Key, Type: store.Manual, DedupKey: "m:original", ConfigVersion: j.Version}
	if _, err := s.Enqueue(ctx, tr); err != nil {
		t.Fatal(err)
	}
	j.Enabled = false
	paused, err := s.UpdateJob(ctx, j, j.Version)
	if err != nil {
		t.Fatal(err)
	}
	replay := tr
	replay.ID = unique(t)
	got, err := s.Enqueue(ctx, replay)
	if err != nil || got.ID != tr.ID {
		t.Fatal(got, err)
	}
	replay.DedupKey = "m:new"
	replay.ConfigVersion = paused.Version
	if _, err := s.Enqueue(ctx, replay); !errors.Is(err, store.ErrJobDisabled) {
		t.Fatal(err)
	}
}

func TestInvariantRetryBackoff(t *testing.T) {
	db, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	j.Retry.MaxAttempts = 2
	j.Retry.InitialBackoff = 2 * time.Second
	j, err := s.UpdateJob(ctx, j, j.Version)
	if err != nil {
		t.Fatal(err)
	}
	req := store.ClaimRequest{Namespace: j.Key.Namespace, InstanceID: unique(t), Jobs: []string{j.Key.Name}, TTL: time.Minute}
	if err := s.RegisterInstance(ctx, store.Instance{Namespace: req.Namespace, ID: req.InstanceID, State: store.Online, Jobs: req.Jobs}); err != nil {
		t.Fatal(err)
	}
	id := unique(t)
	if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version}); err != nil {
		t.Fatal(err)
	}
	c, err := s.Claim(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	delay := j.Retry.InitialBackoff
	var before time.Time
	if err := db.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP(6)").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := s.Complete(ctx, store.Completion{Namespace: req.Namespace, TriggerID: id, ClaimToken: c.Token, State: store.Failed, RetryAfter: &delay}); err != nil {
		t.Fatal(err)
	}
	tr, err := s.GetTrigger(ctx, req.Namespace, id)
	if err != nil || tr.State != store.Pending || tr.AvailableAt.Before(before.Add(delay)) {
		t.Fatal(tr, err)
	}
	if _, err := s.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) {
		t.Fatal("premature retry", err)
	}
	for {
		next, err := s.Claim(ctx, req)
		if err == nil {
			if next.Trigger.ID != id || next.Trigger.Attempt != 2 || next.Token == c.Token {
				t.Fatal(next)
			}
			if err := s.Complete(ctx, store.Completion{Namespace: req.Namespace, TriggerID: id, ClaimToken: next.Token, State: store.Succeeded}); err != nil {
				t.Fatal(err)
			}
			break
		}
		if !errors.Is(err, store.ErrNoWork) {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
}

type invariantAcquireBarrier struct {
	locker.Locker
	entered chan struct{}
	release chan struct{}
}

func (b invariantAcquireBarrier) Acquire(ctx context.Context, key string, opts locker.AcquireOptions) (locker.Lease, error) {
	close(b.entered)
	select {
	case <-b.release:
		return b.Locker.Acquire(ctx, key, opts)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestInvariantPauseBeforeHandler(t *testing.T) {
	db, s := database(t)
	l, err := ml.New(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ns := unique(t)
	b := invariantAcquireBarrier{Locker: l, entered: make(chan struct{}), release: make(chan struct{})}
	entered := make(chan struct{}, 1)
	m, err := cronkit.NewDurable(cronkit.DurableOptions{Store: s, Locker: b, Namespace: ns, InstanceID: unique(t), Workers: 1, PollInterval: 20 * time.Millisecond, LeaseTTL: 15 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Register(ctx, cronkit.JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Concurrency: cronkit.Forbid, Handler: func(context.Context) error {
		entered <- struct{}{}
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stop, done := context.WithTimeout(context.Background(), 6*time.Second)
		defer done()
		if err := m.Shutdown(stop); err != nil {
			t.Error(err)
		}
	}()
	if _, err := m.Trigger(ctx, "job", "pause"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-b.entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	j, err := s.GetJob(ctx, store.JobKey{Namespace: ns, Name: "job"})
	if err != nil {
		t.Fatal(err)
	}
	j.Enabled = false
	if _, err := s.UpdateJob(ctx, j, j.Version); err != nil {
		t.Fatal(err)
	}
	close(b.release)
	for {
		p, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: ns})
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Items) == 1 && p.Items[0].State == store.Skipped {
			break
		}
		select {
		case <-entered:
			t.Fatal("handler entered after pause barrier")
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
	select {
	case <-entered:
		t.Fatal("handler entered after pause barrier")
	default:
	}
}
