package files_test

import (
	"ard/internal/activity"
	"ard/internal/files"
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestActivityLogFiles_GetRange(t *testing.T) {
	dir := t.TempDir()

	storage := files.NewStorage()
	if err := storage.Init(context.Background(), dir); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	SetRecursiveChmod(storage, t)

	var tests []struct {
		name     string
		from     time.Time
		to       time.Time
		wantLogs int
		wantRecs int
	}

	repo := files.NewActivityLogFiles(storage)
	synctest.Test(t, func(t *testing.T) {
		day1 := time.Now().UTC().Truncate(24 * time.Hour) // 5 records
		seedRecords(t, repo, 5)

		time.Sleep(24 * time.Hour) // day2 has no records
		day2 := time.Now().UTC().Truncate(24 * time.Hour)

		time.Sleep(24 * time.Hour) // day3: 3 records
		seedRecords(t, repo, 3)

		time.Sleep(24 * time.Hour) // day4: 1 record
		day4 := time.Now().UTC().Truncate(24 * time.Hour)
		seedRecords(t, repo, 1)

		tests = []struct {
			name     string
			from     time.Time
			to       time.Time
			wantLogs int
			wantRecs int
		}{
			{
				name:     "full range returns every recorded day",
				from:     day1,
				to:       day4,
				wantLogs: 3,
				wantRecs: 9,
			},
			{
				name:     "range before the first record is empty",
				from:     day1.AddDate(0, 0, -2),
				to:       day1.AddDate(0, 0, -1),
				wantLogs: 0,
				wantRecs: 0,
			},
			{
				name:     "range over a day without records is empty",
				from:     day2,
				to:       day2,
				wantLogs: 0,
				wantRecs: 0,
			},
			{
				name:     "range from an empty day up to now",
				from:     day2,
				to:       time.Time{},
				wantLogs: 2,
				wantRecs: 4,
			},
		}
	})

	for _, tc := range tests {
		logs, err := repo.GetRange(tc.from, tc.to)
		if err != nil {
			t.Fatalf("%s: GetRange() error = %v", tc.name, err)
		}

		if len(logs) != tc.wantLogs {
			t.Fatalf("%s: GetRange() returned %d logs, want %d", tc.name, len(logs), tc.wantLogs)
		}

		if got := countRecords(logs); got != tc.wantRecs {
			t.Fatalf("%s: GetRange() contains %d records, want %d", tc.name, got, tc.wantRecs)
		}
	}
}

func seedRecords(t *testing.T, repo *files.ActivityLogFiles, n int) {
	t.Helper()

	for range n {
		if err := repo.Log(activity.NewRecord("activity entry")); err != nil {
			t.Fatalf("Log() error = %v", err)
		}
	}
}

func countRecords(logs []activity.Log) int {
	total := 0
	for _, l := range logs {
		for line := range strings.SplitSeq(l.Content, "\n") {
			if strings.HasPrefix(line, "## ") {
				total++
			}
		}
	}
	return total
}
