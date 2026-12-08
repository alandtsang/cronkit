package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/alandtsang/cronkit/store"
)

// Store uses a caller-owned database pool. Run Migrate before using it.
type Store struct {
	db       *sql.DB
	deadlock func(error) bool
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

// NewWithDeadlockClassifier enables bounded retries for explicitly replay-safe
// transactions. classify must recognize only server-confirmed deadlock rollback
// (MySQL error 1213), not lock timeouts or transport failures.
func NewWithDeadlockClassifier(db *sql.DB, classify func(error) bool) (*Store, error) {
	s, err := New(db)
	if err != nil {
		return nil, err
	}
	if classify == nil {
		return nil, store.ErrInvalid
	}
	s.deadlock = classify
	return s, nil
}

func (s *Store) transaction(ctx context.Context, fn func(*sql.Tx) error) error {
	return s.transactionOnce(ctx, fn, nil)
}

// retryTransaction is restricted to callbacks without external side effects
// or accumulated output. Never retry Begin or Commit errors.
func (s *Store) retryTransaction(ctx context.Context, fn func(*sql.Tx) error) error {
	for attempt := 0; ; attempt++ {
		retry := false
		err := s.transactionOnce(ctx, fn, &retry)
		if !retry || attempt >= 2 || ctx.Err() != nil {
			return err
		}
		timer := time.NewTimer(time.Duration(attempt+1) * 10 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *Store) transactionOnce(ctx context.Context, fn func(*sql.Tx) error, retry *bool) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return dbError(err)
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		rollbackErr := tx.Rollback()
		if retry != nil && s.deadlock != nil && (rollbackErr == nil || errors.Is(rollbackErr, sql.ErrTxDone)) && s.deadlock(err) {
			*retry = true
		}
		return err
	}
	return dbError(tx.Commit())
}

var _ store.JobStore = (*Store)(nil)
var _ store.InstanceStore = (*Store)(nil)
