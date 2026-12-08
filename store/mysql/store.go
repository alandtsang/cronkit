package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/alandtsang/cronkit/store"
)

// Store uses a caller-owned database pool. Run Migrate before using it.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) (*Store, error) {
	if db == nil {
		return nil, store.ErrInvalid
	}
	return &Store{db: db}, nil
}

type scanner interface {
	Scan(...interface{}) error
}

func dbError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return store.ErrNotFound
	}
	// Preserve driver errors for diagnosis; a transport error does not prove
	// that the mutation failed to commit.
	return fmt.Errorf("cronkit/mysql: %w", err)
}

func validID(s string) bool {
	return len(s) > 0 && len(s) <= 128
}

func validKey(k store.JobKey) bool {
	return validID(k.Namespace) && validID(k.Name)
}

func (s *Store) transaction(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return dbError(err)
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return dbError(tx.Commit())
}

var _ store.JobStore = (*Store)(nil)
var _ store.InstanceStore = (*Store)(nil)
