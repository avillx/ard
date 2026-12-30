package files

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const SentinelDebounce = 300 * time.Millisecond

var ErrClosedWatcher = errors.New("fsnotify watcher closed")

type OnNotifyAction func(ctx context.Context, ev fsnotify.Event) error

type DebouncedAction struct {
	dropUpdates   bool
	debounceTimer *time.Timer
	debounceMu    sync.Mutex
	action        OnNotifyAction
	logger        *slog.Logger
}

func NewDebouncedAction(a OnNotifyAction, logger *slog.Logger) *DebouncedAction {
	return &DebouncedAction{
		action: a,
		logger: logger,
	}
}

func (a *DebouncedAction) Do(ctx context.Context, ev fsnotify.Event) {
	a.debounceMu.Lock()
	defer a.debounceMu.Unlock()

	if a.dropUpdates {
		return
	}

	a.dropUpdates = true
	a.logger.DebugContext(ctx, "update detected, actions started")

	a.debounceTimer = time.AfterFunc(SentinelDebounce, func() {
		if err := a.action(ctx, ev); err != nil {
			a.logger.ErrorContext(ctx, "action failed", "error", err)
		}

		a.debounceMu.Lock()
		defer a.debounceMu.Unlock()

		a.dropUpdates = false
	})
}

type SentinelOption func(*Sentinel)

type Sentinel struct {
	cwd     string
	actions map[string]*DebouncedAction
	logger  *slog.Logger
	mu      sync.RWMutex
}

func NewSentinel(cwd string, logger *slog.Logger, opts ...SentinelOption) *Sentinel {
	s := &Sentinel{
		cwd:     filepath.Clean(cwd),
		actions: map[string]*DebouncedAction{},
		logger:  logger.WithGroup("file_sentinel"),
	}

	for _, opt := range opts {
		opt(s)
	}

	return s
}

func (s *Sentinel) Run(ctx context.Context) error {
	watcher, err := fsnotify.NewBufferedWatcher(1)
	if err != nil {
		return err
	}
	defer watcher.Close()

	if err := watcher.Add(s.cwd); err != nil {
		return err
	}

	for {
		select {
		case ev, ok := <-watcher.Events:
			if !ok {
				return fmt.Errorf("%s: %w", s.cwd, ErrClosedWatcher)
			}

			// In a own scope to prevent panics locked mutex
			func() {
				s.mu.RLock()
				defer s.mu.RUnlock()
				if a, ok := s.actions[ev.Name]; ok {
					go a.Do(ctx, ev)
				}
			}()

		case err, ok := <-watcher.Errors:
			if !ok {
				return err
			}
			s.logger.ErrorContext(ctx, "can't backup new data", "error", err)

		case <-ctx.Done():
			return nil
		}
	}
}

func WithSentinelWatch(p string, a OnNotifyAction) SentinelOption {
	return func(s *Sentinel) {
		s.mu.Lock()
		defer s.mu.Unlock()

		p = filepath.Join(s.cwd, p)
		s.actions[p] = NewDebouncedAction(a, s.logger.With("path", p))
	}
}
