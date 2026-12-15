package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alandtsang/cronkit"
	ml "github.com/alandtsang/cronkit/locker/mysql"
	"github.com/alandtsang/cronkit/store"
)

func TestFinalDurableConcurrency(t *testing.T) {
	for _, allow := range []bool{true, false} {
		name := "forbid"
		if allow {
			name = "allow"
		}
		t.Run(name, func(t *testing.T) {
			db, s := database(t)
			l, err := ml.New(db)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			ns := unique(t)
			entered := make(chan struct{}, 2)
			release := make(chan struct{})
			m, err := cronkit.NewDurable(cronkit.DurableOptions{Store: s, Locker: l, Namespace: ns, InstanceID: unique(t), Workers: 1, PollInterval: 10 * time.Millisecond, LeaseTTL: 6 * time.Second})
			if err != nil {
				t.Fatal(err)
			}
			d := cronkit.JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Concurrency: cronkit.Forbid, Handler: func(ctx context.Context) error {
				entered <- struct{}{}
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}}
			if allow {
				d.Concurrency = cronkit.Allow
			}
			if err := m.Register(ctx, d); err != nil {
				t.Fatal(err)
			}
			if err := m.Start(ctx); err != nil {
				t.Fatal(err)
			}
			defer func() {
				stop, done := context.WithTimeout(context.Background(), 10*time.Second)
				defer done()
				if err := m.Shutdown(stop); err != nil {
					t.Error(err)
				}
			}()
			if _, err := m.Trigger(ctx, "job", "first"); err != nil {
				t.Fatal(err)
			}
			select {
			case <-entered:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			other, err := cronkit.NewDurable(cronkit.DurableOptions{Store: s, Locker: l, Namespace: ns, InstanceID: unique(t), Workers: 1, PollInterval: 10 * time.Millisecond, LeaseTTL: 6 * time.Second})
			if err != nil {
				t.Fatal(err)
			}
			if err := other.Register(ctx, d); err != nil {
				t.Fatal(err)
			}
			if err := other.Start(ctx); err != nil {
				t.Fatal(err)
			}
			defer func() {
				stop, done := context.WithTimeout(context.Background(), 10*time.Second)
				defer done()
				if err := other.Shutdown(stop); err != nil {
					t.Error(err)
				}
			}()
			if _, err := other.Trigger(ctx, "job", "second"); err != nil {
				t.Fatal(err)
			}
			if allow {
				select {
				case <-entered:
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			} else {
				for {
					p, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: ns})
					if err != nil {
						t.Fatal(err)
					}
					skipped := false
					for _, e := range p.Items {
						skipped = skipped || e.State == store.Skipped
					}
					if skipped {
						break
					}
					select {
					case <-entered:
						t.Fatal("forbid admitted concurrent handler")
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					case <-time.After(10 * time.Millisecond):
					}
				}
			}
			close(release)
			for {
				p, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: ns})
				if err != nil {
					t.Fatal(err)
				}
				success, skipped := 0, 0
				for _, e := range p.Items {
					if e.State == store.Succeeded {
						success++
					}
					if e.State == store.Skipped {
						skipped++
					}
				}
				if len(p.Items) == 2 && ((allow && success == 2) || (!allow && success == 1 && skipped == 1)) {
					break
				}
				select {
				case <-ctx.Done():
					t.Fatal(p, ctx.Err())
				case <-time.After(10 * time.Millisecond):
				}
			}
		})
	}
}

func TestFinalRecoveryAndDraining(t *testing.T) {
	db, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	i := store.Instance{Namespace: j.Key.Namespace, ID: unique(t), State: store.Online, Jobs: []string{j.Key.Name}}
	if err := s.RegisterInstance(ctx, i); err != nil {
		t.Fatal(err)
	}
	id := unique(t)
	if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version}); err != nil {
		t.Fatal(err)
	}
	req := store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute}
	c, err := s.Claim(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE cron_triggers SET lease_until=TIMESTAMPADD(SECOND,-1,UTC_TIMESTAMP(6)) WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	type result struct {
		n   int
		err error
	}
	recovered := make(chan result, 2)
	for k := 0; k < 2; k++ {
		go func() {
			n, err := s.RecoverExpired(ctx, i.Namespace, 100)
			recovered <- result{n, err}
		}()
	}
	total := 0
	for k := 0; k < 2; k++ {
		r := <-recovered
		if r.err != nil {
			t.Fatal(r.err)
		}
		total += r.n
	}
	if total != 1 {
		t.Fatal(total)
	}
	tr, err := s.GetTrigger(ctx, i.Namespace, id)
	if err != nil || tr.State != store.Lost {
		t.Fatal(tr, err)
	}
	e, err := s.GetExecution(ctx, i.Namespace, c.Execution.ID)
	if err != nil || e.State != store.ExecutionLost {
		t.Fatal(e, err)
	}
	if err := s.Complete(ctx, store.Completion{Namespace: i.Namespace, TriggerID: id, ClaimToken: c.Token, State: store.Succeeded}); !errors.Is(err, store.ErrClaimLost) {
		t.Fatal(err)
	}
	if _, err := s.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) {
		t.Fatal(err)
	}
	draining := i
	draining.State = store.Draining
	if err := s.Heartbeat(ctx, draining); err != nil {
		t.Fatal(err)
	}
	if err := s.Heartbeat(ctx, i); !errors.Is(err, store.ErrConflict) {
		t.Fatal(err)
	}
	id = unique(t)
	if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) {
		t.Fatal(err)
	}
	tr, err = s.GetTrigger(ctx, i.Namespace, id)
	if err != nil || tr.State != store.Pending {
		t.Fatal(tr, err)
	}
}

func TestFinalPauseResumeVersion(t *testing.T) {
	_, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	i := store.Instance{Namespace: j.Key.Namespace, ID: unique(t), State: store.Online, Jobs: []string{j.Key.Name}}
	if err := s.RegisterInstance(ctx, i); err != nil {
		t.Fatal(err)
	}
	old := unique(t)
	if _, err := s.Enqueue(ctx, store.Trigger{ID: old, Job: j.Key, Type: store.Manual, DedupKey: "m:" + old, ConfigVersion: j.Version}); err != nil {
		t.Fatal(err)
	}
	j.Enabled = false
	paused, err := s.UpdateJob(ctx, j, j.Version)
	if err != nil {
		t.Fatal(err)
	}
	id := unique(t)
	if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: paused.Version}); !errors.Is(err, store.ErrJobDisabled) {
		t.Fatal(err)
	}
	paused.Enabled = true
	resumed, err := s.UpdateJob(ctx, paused, paused.Version)
	if err != nil {
		t.Fatal(err)
	}
	req := store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute}
	if _, err := s.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) {
		t.Fatal(err)
	}
	tr, err := s.GetTrigger(ctx, i.Namespace, old)
	if err != nil || tr.State != store.Cancelled {
		t.Fatal(tr, err)
	}
	if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: resumed.Version}); err != nil {
		t.Fatal(err)
	}
	c, err := s.Claim(ctx, req)
	if err != nil || c.Trigger.ID != id {
		t.Fatal(c, err)
	}
}

func TestFinalDurableQueueRejected(t *testing.T) {
	db, s := database(t)
	l, err := ml.New(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	m, err := cronkit.NewDurable(cronkit.DurableOptions{Store: s, Locker: l, Namespace: unique(t), InstanceID: unique(t)})
	if err != nil {
		t.Fatal(err)
	}
	err = m.Register(ctx, cronkit.JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Concurrency: cronkit.Queue, Handler: func(context.Context) error { return nil }})
	if !errors.Is(err, store.ErrInvalid) {
		t.Fatal(err)
	}
}

func TestFinalClaimRecoveryBarrier(t *testing.T) {
	db, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	i := store.Instance{Namespace: j.Key.Namespace, ID: unique(t), State: store.Online, Jobs: []string{j.Key.Name}}
	if err := s.RegisterInstance(ctx, i); err != nil {
		t.Fatal(err)
	}
	id := unique(t)
	if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version}); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	fault := claimCommitStore(t, func() error {
		close(entered)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}, false)
	req := store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute}
	type result struct {
		c   store.Claim
		err error
	}
	done := make(chan result, 1)
	go func() {
		c, err := fault.Claim(ctx, req)
		done <- result{c, err}
	}()
	select {
	case <-entered:
	case r := <-done:
		t.Fatal("claim exited before barrier", r.err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if n, err := s.RecoverExpired(ctx, i.Namespace, 100); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	close(release)
	var r result
	select {
	case r = <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if r.err != nil || r.c.Trigger.ID != id {
		t.Fatal(r.c, r.err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE cron_triggers SET lease_until=TIMESTAMPADD(SECOND,-1,UTC_TIMESTAMP(6)) WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	if n, err := s.RecoverExpired(ctx, i.Namespace, 100); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if _, err := s.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) {
		t.Fatal(err)
	}
	e, err := s.GetExecution(ctx, i.Namespace, r.c.Execution.ID)
	if err != nil || e.State != store.ExecutionLost {
		t.Fatal(e, err)
	}
}
