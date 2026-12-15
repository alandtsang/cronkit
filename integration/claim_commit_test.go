package integration

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
	ms "github.com/alandtsang/cronkit/store/mysql"
	mysql "github.com/go-sql-driver/mysql"
)

var errClaimCommitInjected = errors.New("injected claim commit failure")

type claimCommitConnector struct {
	driver.Connector
	before     func() error
	after      bool
	failInsert bool
}

func (c claimCommitConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &claimCommitConn{Conn: conn, config: c}, nil
}

type claimCommitConn struct {
	driver.Conn
	config claimCommitConnector
}

func (c *claimCommitConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.Conn.(driver.ConnBeginTx).BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &claimCommitTx{Tx: tx, config: c.config}, nil
}

func (c *claimCommitConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	if c.config.failInsert && strings.HasPrefix(q, "INSERT INTO cron_executions") {
		return nil, errClaimCommitInjected
	}
	return c.Conn.(driver.ExecerContext).ExecContext(ctx, q, args)
}

func (c *claimCommitConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, q, args)
}

type claimCommitTx struct {
	driver.Tx
	config claimCommitConnector
}

func (tx *claimCommitTx) Commit() error {
	if tx.config.before != nil {
		if err := tx.config.before(); err != nil {
			if rollbackErr := tx.Tx.Rollback(); rollbackErr != nil {
				return rollbackErr
			}
			return err
		}
	}
	if err := tx.Tx.Commit(); err != nil {
		return err
	}
	if tx.config.after {
		return errClaimCommitInjected
	}
	return nil
}

func claimCommitStore(t *testing.T, before func() error, after bool) *ms.Store {
	t.Helper()
	cfg, err := mysql.ParseDSN(os.Getenv("CRONKIT_MYSQL_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(claimCommitConnector{Connector: connector, before: before, after: after})
	t.Cleanup(func() { db.Close() })
	s, err := ms.New(db)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestClaimCommitBoundary(t *testing.T) {
	for _, committed := range []bool{false, true} {
		name := "rollback_before_commit"
		if committed {
			name = "response_lost_after_commit"
		}
		t.Run(name, func(t *testing.T) {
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
			calls := 0
			fault := claimCommitStore(t, func() error {
				calls++
				if !committed {
					return errClaimCommitInjected
				}
				return nil
			}, committed)
			req := store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute}
			_, err := fault.Claim(ctx, req)
			if !errors.Is(err, errClaimCommitInjected) || calls != 1 {
				t.Fatal(err, calls)
			}
			tr, err := s.GetTrigger(ctx, i.Namespace, id)
			if err != nil {
				t.Fatal(err)
			}
			var n int
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_executions WHERE namespace=?", i.Namespace).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if committed {
				if tr.State != store.Claimed || tr.Attempt != 1 || n != 1 {
					t.Fatal(tr, n)
				}
				if _, err := s.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) {
					t.Fatal(err)
				}
			} else {
				if tr.State != store.Pending || tr.Attempt != 0 || n != 0 {
					t.Fatal(tr, n)
				}
				c, err := s.Claim(ctx, req)
				if err != nil || c.Trigger.ID != id || c.Trigger.Attempt != 1 {
					t.Fatal(c, err)
				}
			}
		})
	}
}

func TestClaimFirstJobUpdateCommitBarrier(t *testing.T) {
	for _, disable := range []bool{false, true} {
		name := "update"
		if disable {
			name = "disable"
		}
		t.Run(name, func(t *testing.T) {
			db, s := database(t)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			j := createJob(t, ctx, s, unique(t))
			i := store.Instance{Namespace: j.Key.Namespace, ID: unique(t), State: store.Online, Jobs: []string{j.Key.Name}}
			if err := s.RegisterInstance(ctx, i); err != nil {
				t.Fatal(err)
			}
			for k := 0; k < 2; k++ {
				id := unique(t)
				if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version}); err != nil {
					t.Fatal(err)
				}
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
			claimed := make(chan error, 1)
			go func() { _, err := fault.Claim(ctx, req); claimed <- err }()
			select {
			case <-entered:
			case err := <-claimed:
				t.Fatal("claim exited before commit barrier", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			next := j
			next.Enabled = !disable
			next.Timeout = time.Second
			writer := make(chan error, 1)
			go func() { _, err := s.UpdateJob(ctx, next, j.Version); writer <- err }()
			waitClaimLock(t, ctx, db, "cron_jobs")
			close(release)
			for _, done := range []chan error{claimed, writer} {
				select {
				case err := <-done:
					if err != nil {
						t.Fatal(err)
					}
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}
			got, err := s.GetJob(ctx, j.Key)
			if err != nil || got.Version != j.Version+1 || got.Enabled != !disable {
				t.Fatal(got, err)
			}
			if _, err := s.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) {
				t.Fatal(err)
			}
			var executions, cancelled int
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_executions WHERE namespace=?", i.Namespace).Scan(&executions); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_triggers WHERE namespace=? AND state='cancelled'", i.Namespace).Scan(&cancelled); err != nil {
				t.Fatal(err)
			}
			if executions != 1 || cancelled != 1 {
				t.Fatal(executions, cancelled)
			}
		})
	}
}

func TestInvariantCompleteCommitBoundary(t *testing.T) {
	for _, committed := range []bool{false, true} {
		_, s := database(t)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		j := createJob(t, ctx, s, unique(t))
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
		calls := 0
		fault := claimCommitStore(t, func() error {
			calls++
			if !committed {
				return errClaimCommitInjected
			}
			return nil
		}, committed)
		result := store.Completion{Namespace: req.Namespace, TriggerID: id, ClaimToken: c.Token, State: store.Succeeded}
		if err := fault.Complete(ctx, result); !errors.Is(err, errClaimCommitInjected) || calls != 1 {
			t.Fatal(err, calls)
		}
		tr, err := s.GetTrigger(ctx, req.Namespace, id)
		if err != nil {
			t.Fatal(err)
		}
		e, err := s.GetExecution(ctx, req.Namespace, c.Execution.ID)
		if err != nil {
			t.Fatal(err)
		}
		if committed {
			if tr.State != store.Completed || e.State != store.Succeeded {
				t.Fatal(tr, e)
			}
			if err := s.Complete(ctx, result); !errors.Is(err, store.ErrClaimLost) {
				t.Fatal(err)
			}
		} else {
			if tr.State != store.Claimed || e.State != store.Running {
				t.Fatal(tr, e)
			}
			if err := s.Complete(ctx, result); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestInvariantClaimInsertRollback(t *testing.T) {
	_, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	req := store.ClaimRequest{Namespace: j.Key.Namespace, InstanceID: unique(t), Jobs: []string{j.Key.Name}, TTL: time.Minute}
	if err := s.RegisterInstance(ctx, store.Instance{Namespace: req.Namespace, ID: req.InstanceID, State: store.Online, Jobs: req.Jobs}); err != nil {
		t.Fatal(err)
	}
	id := unique(t)
	if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version}); err != nil {
		t.Fatal(err)
	}
	cfg, err := mysql.ParseDSN(os.Getenv("CRONKIT_MYSQL_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(claimCommitConnector{Connector: connector, failInsert: true})
	defer db.Close()
	fault, err := ms.New(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fault.Claim(ctx, req); !errors.Is(err, errClaimCommitInjected) {
		t.Fatal(err)
	}
	tr, err := s.GetTrigger(ctx, req.Namespace, id)
	if err != nil || tr.State != store.Pending || tr.Attempt != 0 {
		t.Fatal(tr, err)
	}
	p, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: req.Namespace})
	if err != nil || len(p.Items) != 0 {
		t.Fatal(p, err)
	}
	c, err := s.Claim(ctx, req)
	if err != nil || c.Trigger.ID != id || c.Trigger.Attempt != 1 {
		t.Fatal(c, err)
	}
}
