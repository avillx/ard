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

				create := fsnotify.Event{Name: "config.toml", Op: fsnotify.Create}
				write := fsnotify.Event{Name: "config.toml", Op: fsnotify.Write}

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

func TestSentinel_WatchesFileCreation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()

		notified := make(chan fsnotify.Event, 4)
		sentinel := files.NewSentinel(dir, slog.New(slog.DiscardHandler),
			files.WithSentinelWatch("created.txt", func(_ context.Context, ev fsnotify.Event) error {
				notified <- ev
				return nil
			}),
		)

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- sentinel.Run(ctx) }()

		f, err := os.Create(filepath.Join(dir, "created.txt"))
		if err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		if err := f.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}

		cancel()
		synctest.Wait()
		time.Sleep(files.SentinelDebounce + time.Second)
		synctest.Wait()

		select {
		case ev := <-notified:
			if ev.Op&fsnotify.Create == 0 {
				t.Fatalf("expected Create op, got %v", ev.Op)
			}
		default:
			t.Fatal("no notification")
		}

		if err := <-done; err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	})
}
