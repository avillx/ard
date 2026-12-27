package files_test

import (
	"ard/internal/files"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/fsnotify/fsnotify"
)

const testFileName = "created.txt"

func TestDebouncedAction(t *testing.T) {
	tests := []struct {
		name string
		gap  time.Duration
		want int
	}{
		{name: "second event within debounce window", gap: 0, want: 1},
		{name: "second event after debounce window", gap: files.SentinelDebounce, want: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				got := []fsnotify.Event{}
				var mu sync.Mutex
				t.Cleanup(mu.Unlock)

				action := files.NewDebouncedAction(func(_ context.Context, ev fsnotify.Event) error {
					mu.Lock()
					defer mu.Unlock()
					got = append(got, ev)
					return nil
				}, slog.New(slog.DiscardHandler))

				create := fsnotify.Event{Name: testFileName, Op: fsnotify.Create}
				write := fsnotify.Event{Name: testFileName, Op: fsnotify.Write}

				ctx := context.Background()
				action.Do(ctx, create)
				time.Sleep(tt.gap)
				synctest.Wait()
				action.Do(ctx, write)
				time.Sleep(files.SentinelDebounce)
				synctest.Wait()

				// to await
				mu.Lock()

				if len(got) != tt.want {
					t.Fatalf("action invocations = %d, want %d", len(got), tt.want)
				}
				if got[0] != create {
					t.Errorf("first invocation event = %v, want %v", got[0], create)
				}
				if tt.want == 2 && got[1] != write {
					t.Errorf("second invocation event = %v, want %v", got[1], write)
				}
			})
		})
	}
}

// Not synctest-based: fsnotify events arrive from real kernel syscalls,
// which synctest cannot virtualize nor wait for.
func TestSentinel_WatchesFileCreation(t *testing.T) {
	dir := t.TempDir()

	notified := make(chan fsnotify.Event, 4)
	sentinel := files.NewSentinel(dir, slog.New(slog.DiscardHandler),
		files.WithSentinelWatch(testFileName, func(_ context.Context, ev fsnotify.Event) error {
			notified <- ev
			return nil
		}),
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- sentinel.Run(ctx) }()

	// Give the watcher time to start before triggering the event.
	time.Sleep(100 * time.Millisecond)

	f, err := os.Create(filepath.Join(dir, testFileName))
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	select {
	case ev := <-notified:
		if ev.Op&fsnotify.Create == 0 {
			t.Fatalf("expected Create op, got %v", ev.Op)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for notification")
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run() error = %v", err)
	}
}
