package mysql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

type enqueueFaultDriver struct {
	telemetryDriver
	insertErr error
	inserts   int
}

func (d *enqueueFaultDriver) Connect(context.Context) (driver.Conn, error) {
	return &enqueueFaultConn{telemetryConn: telemetryConn{&d.telemetryDriver}, fault: d}, nil
}

type enqueueFaultConn struct {
	telemetryConn
	fault *enqueueFaultDriver
}

func (c *enqueueFaultConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	_, err := c.telemetryConn.BeginTx(ctx, opts)
	return c, err
}

func (c *enqueueFaultConn) QueryContext(_ context.Context, q string, _ []driver.NamedValue) (driver.Rows, error) {
	now := time.Now().UTC()
	if strings.Contains(q, "FROM cron_jobs") {
		return &enqueueRows{cols: strings.Split(jobColumns, ", "), values: []driver.Value{"ns", "job", "* * * * *", "UTC", true, int64(1), int64(0), "forbid", []byte("{}"), now, now}}, nil
	}
	r := &enqueueRows{cols: strings.Split(triggerColumns, ", ")}
	if c.fault.inserts > 0 && (c.fault.insertErr == nil || c.fault.inserts > 1) {
		r.values = []driver.Value{"id", "ns", "job", "manual", "pending", "m:key", int64(1), "", "", nil, now, now, int64(0), nil, nil, nil}
	}
	return r, nil
}

func (c *enqueueFaultConn) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	c.fault.inserts++
	if c.fault.inserts == 1 && c.fault.insertErr != nil {
		return nil, c.fault.insertErr
	}
	return driver.RowsAffected(1), nil
}

type enqueueRows struct {
	cols   []string
	values []driver.Value
}

func (r *enqueueRows) Columns() []string { return r.cols }
func (r *enqueueRows) Close() error      { return nil }
func (r *enqueueRows) Next(dst []driver.Value) error {
	if r.values == nil {
		return io.EOF
	}
	copy(dst, r.values)
	r.values = nil
	return nil
}

func TestEnqueueFaultPolicy(t *testing.T) {
	deadlock := errors.New("simulated confirmed 1213")
	unknown := errors.New("simulated commit transport failure")
	for _, tc := range []struct {
		name           string
		insert, commit error
		classify       bool
		want           error
		begins, writes int
	}{
		{"retry", deadlock, nil, true, nil, 2, 2},
		{"default", deadlock, nil, false, deadlock, 1, 1},
		{"commit_unknown", nil, unknown, true, unknown, 1, 1},
		{"commit_even_if_classified", nil, deadlock, true, deadlock, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &enqueueFaultDriver{telemetryDriver: telemetryDriver{commit: tc.commit}, insertErr: tc.insert}
			db := sql.OpenDB(d)
			defer db.Close()
			s, err := New(db)
			if err != nil {
				t.Fatal(err)
			}
			if tc.classify {
				s.deadlock = func(err error) bool { return errors.Is(err, deadlock) }
			}
			tr := store.Trigger{ID: "id", Job: store.JobKey{Namespace: "ns", Name: "job"}, Type: store.Manual, DedupKey: "m:key", ConfigVersion: 1}
			got, err := s.Enqueue(context.Background(), tr)
			if !errors.Is(err, tc.want) || d.begins != tc.begins || d.inserts != tc.writes {
				t.Fatal(got, err, d.begins, d.inserts)
			}
			if tc.want == nil && got.ID != tr.ID {
				t.Fatal(got)
			}
		})
	}
}
