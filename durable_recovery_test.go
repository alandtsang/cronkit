package cronkit

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/alandtsang/cronkit/store"
)

type recoveryFake struct {
	store.Store
	namespace string
	limit     int
}

func (f *recoveryFake) RecoverExpired(_ context.Context, ns string, limit int) (int, error) {
	f.namespace, f.limit = ns, limit
	return 2, nil
}

func TestDurableRecoveryBatch(t *testing.T) {
	f := &recoveryFake{}
	m := &DurableManager{opts: DurableOptions{Store: f, Namespace: "ns", RecoveryBatch: 100}}
	n, err := m.RecoverExpired(context.Background())
	if err != nil || n != 2 || f.namespace != "ns" || f.limit != 100 {
		t.Fatal(n, err, f)
	}
}

func TestDurableHeartbeatGate(t *testing.T) {
	m := &DurableManager{opts: DurableOptions{OfflineAfter: 30 * time.Second}}
	now := time.Now()
	if m.heartbeatFresh(now) {
		t.Fatal("unregistered instance admitted")
	}
	m.recordHeartbeat(now)
	if !m.heartbeatFresh(now.Add(29*time.Second)) || m.heartbeatFresh(now.Add(30*time.Second)) {
		t.Fatal("incorrect heartbeat boundary")
	}
}

func TestDurableProviderSafety(t *testing.T) {
	if safeDurableCall(func() error { panic(nil) }) == nil {
		t.Fatal("panic not reported")
	}
	want := errors.New("failure")
	if !errors.Is(safeDurableCall(func() error { return want }), want) {
		t.Fatal("error not preserved")
	}
	s := durableErrorText(strings.Repeat("中", 30000) + "\xff")
	if len(s) > 65535 || !utf8.ValidString(s) || !utf8.ValidString(durableErrorText("\xff")) {
		t.Fatal("invalid persisted error")
	}
}
