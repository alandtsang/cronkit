package cronkit

import (
	"context"
	"testing"

	"github.com/alandtsang/cronkit/observe"
)

func BenchmarkHandlerPath(b *testing.B) {
	ctx := context.Background()
	handler := JobHandler(func(ctx context.Context) error { return ctx.Err() })
	for _, enabled := range []bool{false, true} {
		name := "disabled"
		m := &DurableManager{}
		if enabled {
			name = "observed"
			m.observer = observe.New(1)
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				var err error
				if m.observer == nil {
					err = handler(ctx)
				} else {
					err = m.observeHandler(ctx, handler)
					<-m.observer.Events()
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
