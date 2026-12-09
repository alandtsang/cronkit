package cronkit

import (
	"time"

	"github.com/alandtsang/cronkit/store"
)

// PreviewSchedule returns up to count nominal UTC instants strictly after from.
// It uses the durable scheduler parser and does not enqueue any work.
func PreviewSchedule(schedule, timezone string, from time.Time, count int) ([]time.Time, error) {
	if len(schedule) > 512 || len(timezone) > 128 || from.IsZero() || count < 1 || count > 100 {
		return nil, store.ErrInvalid
	}
	s, err := parseDurableSchedule(store.JobConfig{Schedule: schedule, Timezone: timezone})
	if err != nil {
		return nil, err
	}
	out := make([]time.Time, 0, count)
	at := from.UTC()
	for i := 0; i < count; i++ {
		next := s.Next(at)
		if next.IsZero() {
			break
		}
		if !next.After(at) {
			return nil, store.ErrInvalid
		}
		out = append(out, next.UTC())
		at = next
	}
	return out, nil
}
