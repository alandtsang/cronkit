package cronkit

import (
	"testing"
	"time"
)

func TestPreviewSchedule(t *testing.T) {
	from := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	items, err := PreviewSchedule("0 9 * * *", "Asia/Shanghai", from, 2)
	if err != nil || len(items) != 2 || !items[0].Equal(from.Add(time.Hour)) || !items[1].Equal(from.Add(25*time.Hour)) {
		t.Fatal(items, err)
	}
	for _, spec := range []string{"@every 1m", "invalid", "CRON_TZ=UTC * * * * *"} {
		if _, err := PreviewSchedule(spec, "UTC", from, 1); err == nil {
			t.Fatal(spec)
		}
	}
	for _, n := range []int{0, 101} {
		if _, err := PreviewSchedule("* * * * *", "UTC", from, n); err == nil {
			t.Fatal(n)
		}
	}
	items, err = PreviewSchedule("0 0 31 2 *", "UTC", from, 2)
	if err != nil || len(items) != 0 {
		t.Fatal(items, err)
	}
}
