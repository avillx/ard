package files_test

import (
	"ard/internal/files"
	"ard/internal/profile"
	"ard/internal/task"
	"context"
	"reflect"
	"testing"
)

func taskConfigFixture() []task.Config {
	return []task.Config{
		{
			Name:        "nightly-backup",
			Description: "archive databases every night",
			Recipients:  []profile.ID{"coder"},
			Reglament:   "0 2 * * *",
			Request:     "Run backup skill\nconfirm result",
		},
		{
			Name:        "weekly-report",
			Description: "summarize week activity",
			Recipients:  []profile.ID{"reviewer", "coder"},
			Reglament:   "0 9 * * 1",
			Oneshot:     true,
			Request:     "Collect activity logs\nwrite summary",
		},
		{
			Name:        "hourly-sync",
			Description: "sync external trackers",
			Recipients:  []profile.ID{"sync-agent"},
			Reglament:   "0 * * * *",
			Request:     "Sync trackers",
		},
	}
}

func newTaskConfigFile(t *testing.T) *files.TaskConfigFile {
	t.Helper()

	storage := files.NewStorage()
	if err := storage.Init(context.Background(), t.TempDir()); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	SetRecursiveChmod(storage, t)

	return files.NewTaskConfigFile(storage)
}

func TestConfigTask_GetReturnsSavedConfig(t *testing.T) {
	tcfg := newTaskConfigFile(t)

	saved := taskConfigFixture()[0]

	if err := tcfg.Save(saved); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	got, err := tcfg.Get(saved.Name)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	if !reflect.DeepEqual(got, saved) {
		t.Fatalf("Get() = %#v, want %#v", got, saved)
	}
}

func TestConfigTask_AllReturnsSavedTasks(t *testing.T) {
	tcfg := newTaskConfigFile(t)

	fixture := taskConfigFixture()
	for _, cfg := range fixture {
		if err := tcfg.Save(cfg); err != nil {
			t.Fatalf("Save(%q) error = %v", cfg.Name, err)
		}
	}

	all, err := tcfg.All()
	if err != nil {
		t.Fatalf("All() error = %v", err)
	}

	if len(all) != len(fixture) {
		t.Fatalf("All() returned %d tasks, want %d", len(all), len(fixture))
	}

	cases := []struct {
		name string
		want task.Config
	}{
		{"nightly-backup", fixture[0]},
		{"weekly-report", fixture[1]},
		{"hourly-sync", fixture[2]},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := all[tc.name]
			if !ok {
				t.Fatalf("All() missing task %q", tc.name)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("All()[%q] = %#v, want %#v", tc.name, got, tc.want)
			}
		})
	}
}

func TestConfigTask_DeleteLeavesEmptyAll(t *testing.T) {
	tcfg := newTaskConfigFile(t)

	saved := taskConfigFixture()[0]

	if err := tcfg.Save(saved); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	if err := tcfg.Delete(saved.Name); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	all, err := tcfg.All()
	if err != nil {
		t.Fatalf("All() error = %v", err)
	}

	if all == nil || len(all) != 0 {
		t.Fatalf("All() = %#v, want empty map", all)
	}
}
