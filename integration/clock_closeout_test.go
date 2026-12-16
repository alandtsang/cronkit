package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/alandtsang/cronkit"
	"github.com/alandtsang/cronkit/locker"
	ml "github.com/alandtsang/cronkit/locker/mysql"
	"github.com/alandtsang/cronkit/store"
)

func TestClockPausedWorkerChild(t *testing.T) {
	dir := os.Getenv("CRONKIT_PAUSE_CHILD")
	if dir == "" {
		t.Skip("subprocess only")
	}
	db, s := database(t)
	l, err := ml.New(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	m, err := cronkit.NewDurable(cronkit.DurableOptions{Store: s, Locker: l, Namespace: os.Getenv("CRONKIT_PAUSE_NS"), InstanceID: unique(t), Workers: 1, PollInterval: 20 * time.Millisecond, LeaseTTL: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Register(ctx, cronkit.JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Concurrency: cronkit.Forbid, Handler: func(ctx context.Context) error {
		if err := os.WriteFile(filepath.Join(dir, "entered"), []byte("1"), 0600); err != nil {
			return err
		}
		<-ctx.Done()
		return os.WriteFile(filepath.Join(dir, "cancelled"), []byte("1"), 0600)
	}}); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Trigger(ctx, "job", "pause"); err != nil {
		t.Fatal(err)
	}
	<-ctx.Done()
}

func TestClockPausedWorker(t *testing.T) {
	if os.Getenv("CRONKIT_CLOCKFAULT_DIR") == "" {
		t.Skip("isolated fault workflow only")
	}
	_, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	dir, ns := t.TempDir(), unique(t)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestClockPausedWorkerChild$")
	cmd.Env = append(os.Environ(), "CRONKIT_PAUSE_CHILD="+dir, "CRONKIT_PAUSE_NS="+ns)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	waitFile := func(name string) {
		t.Helper()
		for {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatal(name, ctx.Err())
			case <-time.After(20 * time.Millisecond):
			}
		}
	}
	waitFile("entered")
	if err := cmd.Process.Signal(syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	for {
		n, err := s.RecoverExpired(ctx, ns, 10)
		if err != nil {
			t.Fatal(err)
		}
		if n == 1 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
	if err := cmd.Process.Signal(syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	waitFile("cancelled")
	p, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: ns})
	if err != nil || len(p.Items) != 1 || p.Items[0].State != store.ExecutionLost {
		t.Fatal(p, err)
	}
}

func TestClockExternalFence(t *testing.T) {
	db, _ := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	l, err := ml.New(db)
	if err != nil {
		t.Fatal(err)
	}
	key := unique(t)
	a, err := l.Acquire(ctx, key, locker.AcquireOptions{Owner: "a", TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Release(ctx); err != nil {
		t.Fatal(err)
	}
	b, err := l.Acquire(ctx, key, locker.AcquireOptions{Owner: "b", TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Release(ctx)
	table := "fence_" + unique(t)
	if _, err := db.ExecContext(ctx, "CREATE TABLE "+table+" (id INT PRIMARY KEY, epoch BIGINT UNSIGNED NOT NULL, value INT NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP TABLE " + table)
	if _, err := db.ExecContext(ctx, "INSERT INTO "+table+" VALUES (1,0,0)"); err != nil {
		t.Fatal(err)
	}
	write := func(lease locker.Lease, value int) int64 {
		t.Helper()
		r, err := db.ExecContext(ctx, "UPDATE "+table+" SET epoch=?, value=? WHERE id=1 AND epoch<?", lease.(locker.FencedLease).FencingToken(), value, lease.(locker.FencedLease).FencingToken())
		if err != nil {
			t.Fatal(err)
		}
		n, err := r.RowsAffected()
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if write(b, 2) != 1 || write(a, 1) != 0 || write(b, 2) != 0 {
		t.Fatal("fence or same-epoch replay accepted")
	}
}
