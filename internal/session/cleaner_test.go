package session_test

import (
	"ard/internal/agent"
	"ard/internal/session"
	"context"
	"errors"
	"log/slog"
	"reflect"
	"sync"
	"testing"
	"time"
)

const testRetention = 10 * time.Hour

var errNotImplemented = errors.New("not implemented in test")

type mockSessionsRepo struct {
	headers    []session.Header
	headersErr error
	deleteErr  error

	mu                sync.Mutex
	deleteAttempts    []session.ID
	deleted           []session.ID
	headersCallsCount int
}

func (m *mockSessionsRepo) Session(session.ID) (session.Session, error) {
	return nil, errNotImplemented
}

func (m *mockSessionsRepo) Save(session.Session) error {
	return errNotImplemented
}

func (m *mockSessionsRepo) Delete(sessID session.ID) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.deleteAttempts = append(m.deleteAttempts, sessID)
	if m.deleteErr != nil {
		return m.deleteErr
	}

	m.deleted = append(m.deleted, sessID)
	m.removeHeader(sessID)
	m.removeBrokenHeader(sessID)

	return nil
}

func (m *mockSessionsRepo) removeHeader(sessID session.ID) {
	kept := m.headers[:0]
	for _, h := range m.headers {
		if h.ID() != sessID {
			kept = append(kept, h)
		}
	}
	m.headers = kept
}

func (m *mockSessionsRepo) removeBrokenHeader(sessID session.ID) {
	brokenErr, ok := m.headersErr.(*session.BrokenHeadersError)
	if !ok {
		return
	}

	kept := brokenErr.Errors[:0]
	for _, broken := range brokenErr.Errors {
		if broken.SessID != sessID {
			kept = append(kept, broken)
		}
	}
	brokenErr.Errors = kept

	if len(kept) == 0 {
		m.headersErr = nil
	}
}

func (m *mockSessionsRepo) Headers() ([]session.Header, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.headersCallsCount++

	return append([]session.Header(nil), m.headers...), m.headersErr
}

func (m *mockSessionsRepo) deletedIDs() []session.ID {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]session.ID(nil), m.deleted...)
}

func (m *mockSessionsRepo) deleteAttemptCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.deleteAttempts)
}

func (m *mockSessionsRepo) headersCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.headersCallsCount
}

type stubCron struct {
	next time.Duration
	expr string
}

func (c *stubCron) NextTime() time.Duration { return c.next }

func (c *stubCron) Expression() string { return c.expr }

func fixedCronFactory(d time.Duration) agent.CronFactory {
	return func(expr string) (agent.Cron, error) {
		return &stubCron{next: d, expr: expr}, nil
	}
}

func oldHeader(id session.ID, updatedAt time.Time) session.Header {
	return session.NewHeader(id, 0, 0, updatedAt, updatedAt, "test-profile", nil)
}

func newCleaner(t *testing.T, sessRepo *mockSessionsRepo, cronFactory agent.CronFactory) *session.SessionsCleaner {
	t.Helper()

	cleaner, err := session.NewSessionsCleaner(
		sessRepo,
		testRetention,
		cronFactory,
		slog.New(slog.DiscardHandler),
	)
	if err != nil {
		t.Fatalf("create sessions cleaner: %v", err)
	}

	return cleaner
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}

	t.Fatal("condition was not met in time")
}

func TestNewSessionsCleaner_ReturnsCronError(t *testing.T) {
	_, err := session.NewSessionsCleaner(
		&mockSessionsRepo{},
		testRetention,
		func(string) (agent.Cron, error) { return nil, errors.New("bad expression") },
		slog.New(slog.DiscardHandler),
	)
	if err == nil {
		t.Fatal("expected an error from the cron factory")
	}
}

func TestClean_DeletesDeprecatedSessions(t *testing.T) {
	sessRepo := &mockSessionsRepo{
		headers: []session.Header{
			oldHeader("sess-old", time.Now().Add(-24*time.Hour)),
			oldHeader("sess-new", time.Now()),
		},
	}
	cleaner := newCleaner(t, sessRepo, fixedCronFactory(time.Hour))

	if err := cleaner.Clean(testRetention); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []session.ID{"sess-old"}
	if got := sessRepo.deletedIDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("deleted sessions %v, want %v", got, want)
	}
}

func TestClean_KeepsRecentSessions(t *testing.T) {
	sessRepo := &mockSessionsRepo{
		headers: []session.Header{
			oldHeader("s1", time.Now()),
			oldHeader("s2", time.Now().Add(-time.Hour)),
		},
	}
	cleaner := newCleaner(t, sessRepo, fixedCronFactory(time.Hour))

	if err := cleaner.Clean(testRetention); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := sessRepo.deletedIDs(); len(got) != 0 {
		t.Fatalf("expected no deletions, got %v", got)
	}
}

func TestClean_DeletesBrokenSessions(t *testing.T) {
	sessRepo := &mockSessionsRepo{
		headersErr: session.NewBrokenHeadersError(
			session.NewBrokenHeaderError("broken-1", errors.New("cause")),
			session.NewBrokenHeaderError("broken-2", errors.New("cause")),
		),
	}
	cleaner := newCleaner(t, sessRepo, fixedCronFactory(time.Hour))

	if err := cleaner.Clean(testRetention); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []session.ID{"broken-1", "broken-2"}
	if got := sessRepo.deletedIDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("deleted sessions %v, want %v", got, want)
	}
}

func TestClean_DeletesBrokenAndDeprecatedSessions(t *testing.T) {
	sessRepo := &mockSessionsRepo{
		headers: []session.Header{
			oldHeader("sess-old", time.Now().Add(-24*time.Hour)),
		},
		headersErr: session.NewBrokenHeadersError(
			session.NewBrokenHeaderError("broken-1", errors.New("cause")),
		),
	}
	cleaner := newCleaner(t, sessRepo, fixedCronFactory(time.Hour))

	if err := cleaner.Clean(testRetention); err != nil {
		t.Fatalf("cleanup must not fail after broken sessions are deleted: %v", err)
	}

	want := []session.ID{"broken-1", "sess-old"}
	if got := sessRepo.deletedIDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("deleted sessions %v, want %v", got, want)
	}
}

func TestClean_PropagatesHeadersError(t *testing.T) {
	sentinel := errors.New("read failure")
	sessRepo := &mockSessionsRepo{
		headersErr: sentinel,
	}
	cleaner := newCleaner(t, sessRepo, fixedCronFactory(time.Hour))

	err := cleaner.Clean(testRetention)
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected headers error to be propagated, got %v", err)
	}

	if got := sessRepo.deletedIDs(); len(got) != 0 {
		t.Fatalf("expected no deletions, got %v", got)
	}
}

func TestClean_ContinuesOnDeleteError(t *testing.T) {
	old := time.Now().Add(-24 * time.Hour)
	sessRepo := &mockSessionsRepo{
		headers: []session.Header{
			oldHeader("s1", old),
			oldHeader("s2", old),
		},
		deleteErr: errors.New("disk full"),
	}
	cleaner := newCleaner(t, sessRepo, fixedCronFactory(time.Hour))

	if err := cleaner.Clean(testRetention); err != nil {
		t.Fatalf("delete error must not abort cleanup: %v", err)
	}

	if got := sessRepo.deleteAttemptCount(); got != 2 {
		t.Fatalf("expected both sessions attempted for deletion, got %d", got)
	}
	if got := sessRepo.deletedIDs(); len(got) != 0 {
		t.Fatalf("expected no successful deletions, got %v", got)
	}
}

func TestClean_IsConcurrencySafe(t *testing.T) {
	old := time.Now().Add(-24 * time.Hour)
	sessRepo := &mockSessionsRepo{
		headers: []session.Header{
			oldHeader("s1", old),
			oldHeader("s2", old),
		},
	}
	cleaner := newCleaner(t, sessRepo, fixedCronFactory(time.Hour))

	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if err := cleaner.Clean(testRetention); err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
	wg.Wait()

	want := []session.ID{"s1", "s2"}
	if got := sessRepo.deletedIDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("deleted sessions %v, want %v", got, want)
	}
	if got := sessRepo.deleteAttemptCount(); got != len(want) {
		t.Fatalf("expected %d delete attempts, got %d", len(want), got)
	}
}

func TestRun_CleansOnSchedule(t *testing.T) {
	sessRepo := &mockSessionsRepo{
		headers: []session.Header{
			oldHeader("sess-old", time.Now().Add(-24*time.Hour)),
			oldHeader("sess-new", time.Now()),
		},
	}
	cleaner := newCleaner(t, sessRepo, fixedCronFactory(time.Millisecond))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- cleaner.Run(ctx)
	}()

	waitFor(t, func() bool {
		return len(sessRepo.deletedIDs()) >= 1 && sessRepo.headersCalls() >= 2
	})

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop after context cancel")
	}

	want := session.ID("sess-old")
	deleted := sessRepo.deletedIDs()
	for _, id := range deleted {
		if id != want {
			t.Fatalf("deleted session %q, want only %q", id, want)
		}
	}
}

func TestRun_StopsOnContextCancel(t *testing.T) {
	sessRepo := &mockSessionsRepo{}
	cleaner := newCleaner(t, sessRepo, fixedCronFactory(time.Hour))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- cleaner.Run(ctx)
	}()

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop after context cancel")
	}

	if got := sessRepo.headersCalls(); got != 0 {
		t.Fatalf("expected no cleanup before the schedule, got %d calls", got)
	}
}
