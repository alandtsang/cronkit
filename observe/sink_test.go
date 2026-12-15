package observe

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

func TestBoundedConcurrentSink(t *testing.T) {
	s := New(1)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.Record("claim", time.Now(), OK)
		}()
	}
	wg.Wait()
	if s.Dropped() != 99 {
		t.Fatal(s.Dropped())
	}
	e := <-s.Events()
	if e.Operation != "claim" || e.Result != OK || e.Duration < 0 {
		t.Fatal(e)
	}
}

func TestClassify(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want Result
	}{
		{nil, OK},
		{store.ErrNoWork, "no_work"},
		{store.ErrClaimLost, "claim_lost"},
		{context.Canceled, "cancelled"},
		{context.DeadlineExceeded, "timeout"},
	} {
		if got := Classify(tc.err); got != tc.want {
			t.Fatalf("got %s, want %s", got, tc.want)
		}
	}
}

func BenchmarkRecord(b *testing.B) {
	s := New(1)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.Record("claim", time.Now(), OK)
		<-s.Events()
	}
}
