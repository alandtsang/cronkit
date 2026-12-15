package observe

import (
	"testing"
	"time"
)

func BenchmarkRecordParallelFull(b *testing.B) {
	s := New(1)
	s.Record("claim", time.Now(), OK)
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			s.Record("claim", time.Now(), OK)
		}
	})
	b.StopTimer()
	if s.Dropped() != uint64(b.N) {
		b.Fatal(s.Dropped())
	}
}

func BenchmarkRecordParallelDrain(b *testing.B) {
	s := New(4096)
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case <-s.Events():
			}
		}
	}()
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			s.Record("claim", time.Now(), OK)
		}
	})
	b.StopTimer()
	close(stop)
	<-done
	b.ReportMetric(float64(s.Dropped())/float64(b.N), "drops/op")
}
