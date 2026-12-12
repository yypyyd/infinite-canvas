package service

import (
	"testing"
	"time"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
	"pgregory.net/rapid"
)

func TestDashboardHourFollowsBeijingTime(t *testing.T) {
	location := repository.DashboardLocation()
	today := time.Date(2026, 11, 11, 0, 0, 0, 0, location)
	created := time.Date(2026, 11, 11, 11, 40, 0, 0, time.UTC).Format(timestampLayout)
	rows := []repository.DashboardTaskRow{{
		CreatedAt: created,
		Status:    model.GenerationTaskStatusSuccess,
		Modality:  "image",
		Model:     "gpt-image-2.6",
		Credits:   1,
	}}

	hourly, _, _, _, _, _ := aggregateDashboardSeries(rows, today, 1)
	if hourly[11].Tasks != 0 || hourly[19].Tasks != 1 {
		t.Fatalf("11:40 UTC should land at 19:00 Beijing, got hour 11 = %d and hour 19 = %d", hourly[11].Tasks, hourly[19].Tasks)
	}
}

// 9ca5fa2: UTC timestamps must land in exactly one Beijing bucket in [start, end).
func TestPropertyDashboardPeriod(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		days := rapid.IntRange(1, 31).Draw(t, "days")
		offset := rapid.IntRange(-86400, days*86400+86400).Draw(t, "seconds")
		start := time.Date(2025, 12, 27, 0, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
		today := start.AddDate(0, 0, days-1).In(repository.DashboardLocation())
		created := start.Add(time.Duration(offset) * time.Second).UTC().Format(timestampLayout)
		rows := []repository.DashboardTaskRow{{CreatedAt: created, Status: model.GenerationTaskStatusSuccess}}
		hourly, daily, _, _, _, _ := aggregateDashboardSeries(rows, today, days)
		for i, point := range daily {
			if (point.Tasks == 1) != (offset >= i*86400 && offset < (i+1)*86400) {
				t.Fatalf("offset %d, day %d: got %d tasks", offset, i, point.Tasks)
			}
		}
		for i, point := range hourly {
			hour := (days-1)*86400 + i*3600
			if (point.Tasks == 1) != (offset >= hour && offset < hour+3600) {
				t.Fatalf("offset %d, hour %d: got %d tasks", offset, i, point.Tasks)
			}
		}
	})
}
