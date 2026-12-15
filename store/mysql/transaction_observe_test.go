package mysql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	"github.com/alandtsang/cronkit/observe"
)

type telemetryDriver struct {
	begin, commit, rollback    error
	begins, commits, rollbacks int
}

func (d *telemetryDriver) Connect(context.Context) (driver.Conn, error) {
	return &telemetryConn{d}, nil
}
func (d *telemetryDriver) Driver() driver.Driver { return d }
func (d *telemetryDriver) Open(string) (driver.Conn, error) {
	return &telemetryConn{d}, nil
}

type telemetryConn struct{ d *telemetryDriver }

func (c *telemetryConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unsupported")
}
func (c *telemetryConn) Close() error { return nil }
func (c *telemetryConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}
func (c *telemetryConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	c.d.begins++
	if c.d.begin != nil {
		return nil, c.d.begin
	}
	return c, nil
}
func (c *telemetryConn) Commit() error {
	c.d.commits++
	return c.d.commit
}
func (c *telemetryConn) Rollback() error {
	c.d.rollbacks++
	return c.d.rollback
}

func TestTransactionTelemetry(t *testing.T) {
	failure := errors.New("injected failure")
	deadlock := errors.New("confirmed deadlock")
	for _, tc := range []struct {
		name                              string
		begin, commit, rollback, callback error
		retry                             bool
		want                              []observe.Result
		begins, commits, rollbacks        int
	}{
		{"commit", nil, nil, nil, nil, false, []observe.Result{"ok"}, 1, 1, 0},
		{"begin", failure, nil, nil, nil, true, []observe.Result{"begin_error"}, 1, 0, 0},
		{"rollback", nil, nil, nil, failure, true, []observe.Result{"rollback"}, 1, 0, 1},
		{"rollback_error", nil, nil, failure, deadlock, true, []observe.Result{"rollback_error"}, 1, 0, 1},
		{"commit_unknown", nil, deadlock, nil, nil, true, []observe.Result{"commit_unknown"}, 1, 1, 0},
		{"deadlock_no_retry", nil, nil, nil, deadlock, false, []observe.Result{"rollback"}, 1, 0, 1},
		{"deadlock_exhausted", nil, nil, nil, deadlock, true, []observe.Result{"deadlock", "ok", "deadlock", "ok", "deadlock"}, 3, 0, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &telemetryDriver{begin: tc.begin, commit: tc.commit, rollback: tc.rollback}
			db := sql.OpenDB(d)
			defer db.Close()
			sink := observe.New(16)
			s, err := NewObserved(db, func(e error) bool { return errors.Is(e, deadlock) }, sink)
			if err != nil {
				t.Fatal(err)
			}
			run := s.transaction
			if tc.retry {
				run = s.retryTransaction
			}
			err = run(context.Background(), func(*sql.Tx) error { return tc.callback })
			wantErr := tc.begin
			if wantErr == nil {
				wantErr = tc.callback
			}
			if wantErr == nil {
				wantErr = tc.commit
			}
			if !errors.Is(err, wantErr) {
				t.Fatalf("error=%v want=%v", err, wantErr)
			}
			if d.begins != tc.begins || d.commits != tc.commits || d.rollbacks != tc.rollbacks {
				t.Fatalf("counts: %+v", d)
			}
			for i, want := range tc.want {
				select {
				case e := <-sink.Events():
					op := "transaction"
					if tc.name == "deadlock_exhausted" && i%2 == 1 {
						op = "transaction_retry"
					}
					if e.Operation != op || e.Result != want || e.Duration < 0 {
						t.Fatal(e, want)
					}
				default:
					t.Fatal("missing event")
				}
			}
			if len(sink.Events()) != 0 || sink.Dropped() != 0 {
				t.Fatal("unexpected events")
			}
		})
	}
}

func TestTelemetryDoesNotInvokeClassifierOnNonReplayableTransaction(t *testing.T) {
	db := sql.OpenDB(&telemetryDriver{})
	defer db.Close()
	s, err := NewObserved(db, func(error) bool { panic("unexpected classifier call") }, observe.New(1))
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("callback failure")
	if err := s.transaction(context.Background(), func(*sql.Tx) error { return failure }); !errors.Is(err, failure) {
		t.Fatal(err)
	}
}
