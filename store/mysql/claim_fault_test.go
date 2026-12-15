package mysql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

type claimFaultDriver struct {
	telemetryDriver
	failure error
	writes  int
}

func (d *claimFaultDriver) Connect(context.Context) (driver.Conn, error) {
	return &claimFaultConn{telemetryConn: telemetryConn{&d.telemetryDriver}, fault: d}, nil
}

type claimFaultConn struct {
	telemetryConn
	fault *claimFaultDriver
}

func (c *claimFaultConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	_, err := c.telemetryConn.BeginTx(ctx, opts)
	return c, err
}

func (c *claimFaultConn) QueryContext(_ context.Context, q string, _ []driver.NamedValue) (driver.Rows, error) {
	now := time.Now().UTC()
	switch {
	case strings.Contains(q, "FROM cron_instances"):
		return &enqueueRows{cols: []string{"state"}, values: []driver.Value{"online"}}, nil
	case strings.Contains(q, "FROM cron_jobs"):
		return &enqueueRows{cols: strings.Split(jobColumns, ", "), values: []driver.Value{"ns", "job", "* * * * *", "UTC", true, int64(1), int64(0), "forbid", []byte("{}"), now, now}}, nil
	case strings.Contains(q, "FROM cron_triggers"):
		values := []driver.Value{"id", "ns", "job", "manual", "pending", "m:key", int64(1), "", "", nil, now, now, int64(0), nil, nil, nil}
		if c.fault.writes > 0 {
			values[4], values[12], values[13], values[14], values[15] = "claimed", int64(1), "instance", "token", now.Add(time.Minute)
		}
		return &enqueueRows{cols: strings.Split(triggerColumns, ", "), values: values}, nil
	default:
		return &enqueueRows{cols: []string{"started_at"}, values: []driver.Value{now}}, nil
	}
}

func (c *claimFaultConn) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	c.fault.writes++
	if c.fault.writes == 2 && c.fault.failure != nil {
		return nil, c.fault.failure
	}
	return driver.RowsAffected(1), nil
}

func TestClaimFaultPolicy(t *testing.T) {
	deadlock := errors.New("simulated confirmed deadlock")
	unknown := errors.New("simulated commit transport failure")
	for _, tc := range []struct {
		name           string
		write, commit  error
		want           error
		commits, rolls int
	}{
		{"success", nil, nil, nil, 1, 0},
		{"execution_insert_deadlock", deadlock, nil, deadlock, 0, 1},
		{"commit_unknown", nil, unknown, unknown, 1, 0},
		{"commit_classifiable", nil, deadlock, deadlock, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &claimFaultDriver{telemetryDriver: telemetryDriver{commit: tc.commit}, failure: tc.write}
			db := sql.OpenDB(d)
			defer db.Close()
			s, err := NewWithDeadlockClassifier(db, func(error) bool { panic("claim must not invoke classifier") })
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.Claim(context.Background(), store.ClaimRequest{Namespace: "ns", InstanceID: "instance", Jobs: []string{"job"}, TTL: time.Minute})
			if !errors.Is(err, tc.want) || d.begins != 1 || d.writes != 2 || d.commits != tc.commits || d.rollbacks != tc.rolls {
				t.Fatal(got, err, d.begins, d.writes, d.commits, d.rollbacks)
			}
			if tc.want == nil && (got.Trigger.ID != "id" || got.Execution.TriggerID != "id" || got.Execution.Attempt != 1) {
				t.Fatal(got)
			}
		})
	}
}
