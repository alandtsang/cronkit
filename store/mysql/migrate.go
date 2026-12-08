// Package mysql provides MySQL 8 schema management for durable CronKit stores.
package mysql

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"embed"
	"encoding/hex"
	"fmt"
	"sort"
	"time"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

type migration struct {
	name     string
	sql      string
	checksum string
}

func migrations() ([]migration, error) {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	out := make([]migration, 0, len(entries))
	for _, entry := range entries {
		data, err := migrationFS.ReadFile("migrations/" + entry.Name())
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(data)
		out = append(out, migration{entry.Name(), string(data), hex.EncodeToString(sum[:])})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out, nil
}

// Migrate applies immutable, ordered, single-statement migrations. MySQL DDL
// implicitly commits; each migration must be safe to replay after interruption.
// The caller owns db. Run before starting distributed workers.
func Migrate(ctx context.Context, db *sql.DB) (err error) {
	if db == nil {
		return fmt.Errorf("cronkit/mysql: nil database")
	}
	list, err := migrations()
	if err != nil {
		return err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var acquired sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(CONCAT('cronkit:', SHA2(DATABASE(), 224)), 30)").Scan(&acquired); err != nil || !acquired.Valid || acquired.Int64 != 1 {
		// A cancelled query may have acquired the session lock. Discard the
		// physical connection rather than returning it to the pool.
		discard(conn)
		return fmt.Errorf("cronkit/mysql: migration lock not acquired: %v", err)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var released sql.NullInt64
		releaseErr := conn.QueryRowContext(cleanup, "SELECT RELEASE_LOCK(CONCAT('cronkit:', SHA2(DATABASE(), 224)))").Scan(&released)
		if releaseErr != nil || !released.Valid || released.Int64 != 1 {
			discard(conn)
			if err == nil {
				err = fmt.Errorf("cronkit/mysql: migration lock release failed: %v", releaseErr)
			}
		}
	}()
	if _, err := conn.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS cron_schema_migrations (version VARBINARY(128) PRIMARY KEY, checksum CHAR(64) NOT NULL, applied_at DATETIME(6) NOT NULL) ENGINE=InnoDB"); err != nil {
		return err
	}
	for _, m := range list {
		var checksum string
		err := conn.QueryRowContext(ctx, "SELECT checksum FROM cron_schema_migrations WHERE version = ?", m.name).Scan(&checksum)
		switch err {
		case nil:
			if checksum != m.checksum {
				return fmt.Errorf("cronkit/mysql: migration checksum mismatch: %s", m.name)
			}
			continue
		case sql.ErrNoRows:
		default:
			return err
		}
		if _, err := conn.ExecContext(ctx, m.sql); err != nil {
			return fmt.Errorf("cronkit/mysql: apply %s: %w", m.name, err)
		}
		if _, err := conn.ExecContext(ctx, "INSERT INTO cron_schema_migrations (version, checksum, applied_at) VALUES (?, ?, UTC_TIMESTAMP(6))", m.name, m.checksum); err != nil {
			return fmt.Errorf("cronkit/mysql: record %s: %w", m.name, err)
		}
	}
	return nil
}

func discard(conn *sql.Conn) {
	_ = conn.Raw(func(interface{}) error { return driver.ErrBadConn })
}
