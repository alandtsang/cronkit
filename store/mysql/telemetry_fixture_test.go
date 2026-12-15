package mysql

import (
	"context"
	"database/sql/driver"
	"errors"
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
