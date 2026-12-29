package subagent_test

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/profile"
	"ard/internal/session"
	"ard/internal/subagent"
	"ard/internal/todo"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
)

type stubExecutor struct {
	events   []agent.Event
	chatErr  error
	requests []chat.Request
}

func (e *stubExecutor) Chat(ctx context.Context, r chat.Request) error {
	e.requests = append(e.requests, r)

	for _, ev := range e.events {
		if err := dispatchEvent(ctx, r.Handler, ev); err != nil {
			return err
		}
	}

	return e.chatErr
}

func dispatchEvent(ctx context.Context, h chat.EventHandler, ev agent.Event) error {
	switch ev := ev.(type) {
	case *agent.CompleteEvent:
		return h.HandleCompleteEvent(ctx, ev)
	case *agent.LoopExitEvent:
		return h.HandleLoopExitEvent(ctx, ev)
	case *agent.CompactionEvent:
		return h.HandleCompactionEvent(ctx, ev)
	case *agent.CompletionMistakeEvent:
		return h.HandleCompletionMistakeEvent(ctx, ev)
	case *agent.ToolCallErrEvent:
		return h.HandleToolCallErrEvent(ctx, ev)
	case *agent.ToolResultEvent:
		return h.HandleToolResultEvent(ctx, ev)
	default:
		return fmt.Errorf("unexpected event type %T", ev)
	}
}

type stubSessionsRepo struct {
	headers    []session.Header
	headersErr error
}

func (r *stubSessionsRepo) Session(session.ID) (session.Session, error) {
	return nil, nil
}

func (r *stubSessionsRepo) Save(_ session.Session) error {
	return nil
}

func (r *stubSessionsRepo) Delete(session.ID) error {
	return nil
}

func (r *stubSessionsRepo) Headers() ([]session.Header, error) {
	return r.headers, r.headersErr
}

type stubUUID struct {
	id string
}

func (u stubUUID) New() string {
	return u.id
}

type stubProfileChecker struct {
	exists bool
	err    error
}

var _ profile.SourceOfTruth = (*stubProfileChecker)(nil)

func (c stubProfileChecker) AttachSyncer(syncer profile.Syncer) {
}

func (c stubProfileChecker) IsExist(profile.ID) (bool, error) {
	return c.exists, c.err
}

type stubProfileStorage struct {
	profiles map[profile.ID]profile.Profile
	err      error
}

func newStubProfileStorage(profiles ...profile.Profile) *stubProfileStorage {
	storage := &stubProfileStorage{profiles: map[profile.ID]profile.Profile{}}
	for _, p := range profiles {
		storage.profiles[p.ID()] = p
	}
	return storage
}

func (s *stubProfileStorage) Get(id profile.ID) (profile.Profile, error) {
	if s.err != nil {
		return nil, s.err
	}
	p, ok := s.profiles[id]
	if !ok {
		return nil, profile.ErrProfileIsNotExist
	}
	return p, nil
}

type todoService interface {
	Add(session.ID, ...string) error
	UnresolvedTODOsList(session.ID) ([]todo.Item, error)
	List(session.ID) ([]todo.Item, error)
}

type todoToolServer interface {
	Tools() []agent.Tool
}

type stubTodoToolServer struct {
	tools []agent.Tool
}

func (s *stubTodoToolServer) Tools() []agent.Tool { return s.tools }

func newTestService(
	t *testing.T,
	chatExec chat.Executor,
	repo session.SessionsRepo,
	profiles *stubProfileStorage,
	todoSvc todoService,
	todoToolServer todoToolServer,
) *subagent.Service {
	t.Helper()

	if profiles == nil {
		profiles = newStubProfileStorage(profile.NewProfile(
			"sub-agent",
			"desc",
			"prompt",
			"model",
			nil,
			false,
		))
	}
	if todoSvc == nil {
		todoSvc = todo.NewService(todo.NewInMemoryStore())
	}
	if todoToolServer == nil {
		todoToolServer = &stubTodoToolServer{}
	}

	profileChecker := stubProfileChecker{exists: true}

	sessService := session.NewService(
		repo,
		stubUUID{id: "session-1"},
		profileChecker,
		profileChecker,
		slog.New(slog.DiscardHandler),
	)

	return subagent.NewService(
		chatExec,
		sessService,
		todoToolServer,
		todoSvc,
		profiles,
		[]string{"agent"},
		"todo",
		slog.New(slog.DiscardHandler),
	)
}

// callerAgentContext mimics a running agent: Chat.Run seeds the caller session ID required by subagent.Call.
func callerAgentContext() context.Context {
	return chat.WithSessionID(context.Background(), "caller-session")
}

func TestCall_HappyPath(t *testing.T) {
	repo := &stubSessionsRepo{}
	chatExec := &stubExecutor{
		events: []agent.Event{
			agent.NewCompleteEvent(&agent.Completion{Content: "done", Done: true}),
			agent.NewLoopExitEvent(nil),
		},
	}

	svc := newTestService(t, chatExec, repo, nil, nil, nil)

	got, err := svc.Call(callerAgentContext(), "", profile.ID("sub-agent"), "please do", nil)
	if err != nil {
		t.Fatalf("Call() error = %v", err)
	}
	if !strings.Contains(got, "done") {
		t.Fatalf("Call() = %q, want response containing %q", got, "done")
	}
}

func TestCall_ResumeSession(t *testing.T) {
	now := time.Now()
	repo := &stubSessionsRepo{
		headers: []session.Header{
			session.NewHeader("sess-existing", 0, 0, now, now, "sub-agent", map[string]any{
				subagent.ExtrasParentSessionIDKey: "caller-session",
			}),
		},
	}
	chatExec := &stubExecutor{
		events: []agent.Event{
			agent.NewCompleteEvent(&agent.Completion{Content: "resumed", Done: true}),
			agent.NewLoopExitEvent(nil),
		},
	}

	svc := newTestService(t, chatExec, repo, nil, nil, nil)

	got, err := svc.Call(callerAgentContext(), "sess-existing", "", "continue", nil)
	if err != nil {
		t.Fatalf("Call() error = %v", err)
	}
	if !strings.Contains(got, "resumed") {
		t.Fatalf("Call() = %q, want response containing %q", got, "resumed")
	}
	if len(chatExec.requests) != 1 {
		t.Fatalf("expected one chat request, got %d", len(chatExec.requests))
	}
	if got := chatExec.requests[0].SessionID; got != "sess-existing" {
		t.Fatalf("chat request session = %q, want %q", got, "sess-existing")
	}
}

func TestCall_RequiresProfileOrSession(t *testing.T) {
	svc := newTestService(t, &stubExecutor{}, &stubSessionsRepo{}, nil, nil, nil)

	got, err := svc.Call(callerAgentContext(), "", "", "please do", nil)
	if !errors.Is(err, subagent.ErrProfileOrSessIDRequired) {
		t.Fatalf("Call() error = %v, want %v", err, subagent.ErrProfileOrSessIDRequired)
	}
	if got != "" {
		t.Fatalf("Call() = %q, want empty result", got)
	}
}

func TestCall_RejectsBothProfileAndSession(t *testing.T) {
	svc := newTestService(t, &stubExecutor{}, &stubSessionsRepo{}, nil, nil, nil)

	got, err := svc.Call(callerAgentContext(), "sess-1", profile.ID("sub-agent"), "please do", nil)
	if !errors.Is(err, subagent.ErrProfileSpecified) {
		t.Fatalf("Call() error = %v, want %v", err, subagent.ErrProfileSpecified)
	}
	if got != "" {
		t.Fatalf("Call() = %q, want empty result", got)
	}
}

func TestCall_NoParentSessionInContext(t *testing.T) {
	svc := newTestService(t, &stubExecutor{}, &stubSessionsRepo{}, nil, nil, nil)

	got, err := svc.Call(context.Background(), "", profile.ID("sub-agent"), "please do", nil)
	if !errors.Is(err, subagent.ErrNoParentSession) {
		t.Fatalf("Call() error = %v, want %v", err, subagent.ErrNoParentSession)
	}
	if got != "" {
		t.Fatalf("Call() = %q, want empty result", got)
	}
}

func TestCall_ResumeNotASubAgentSession(t *testing.T) {
	now := time.Now()
	repo := &stubSessionsRepo{
		headers: []session.Header{
			session.NewHeader("sess-existing", 0, 0, now, now, "sub-agent", nil),
		},
	}
	chatExec := &stubExecutor{}

	svc := newTestService(t, chatExec, repo, nil, nil, nil)

	got, err := svc.Call(callerAgentContext(), "sess-existing", "", "continue", nil)
	if !errors.Is(err, subagent.ErrNotASubAgentSession) {
		t.Fatalf("Call() error = %v, want %v", err, subagent.ErrNotASubAgentSession)
	}
	if got != "" {
		t.Fatalf("Call() = %q, want empty result", got)
	}
	if len(chatExec.requests) != 0 {
		t.Fatalf("expected no chat requests, got %d", len(chatExec.requests))
	}
}

func TestCall_ResumeNotAllowedSession(t *testing.T) {
	tests := []struct {
		name   string
		extras map[string]any
	}{
		{
			name:   "parent session id stored as non string",
			extras: map[string]any{subagent.ExtrasParentSessionIDKey: 42},
		},
		{
			name:   "parent session belongs to another caller",
			extras: map[string]any{subagent.ExtrasParentSessionIDKey: "other-session"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			repo := &stubSessionsRepo{
				headers: []session.Header{
					session.NewHeader("sess-existing", 0, 0, now, now, "sub-agent", tc.extras),
				},
			}
			chatExec := &stubExecutor{}

			svc := newTestService(t, chatExec, repo, nil, nil, nil)

			got, err := svc.Call(callerAgentContext(), "sess-existing", "", "continue", nil)
			if !errors.Is(err, subagent.ErrNotAllowedSession) {
				t.Fatalf("Call() error = %v, want %v", err, subagent.ErrNotAllowedSession)
			}
			if got != "" {
				t.Fatalf("Call() = %q, want empty result", got)
			}
		})
	}
}

func TestCall_LoopExitError(t *testing.T) {
	chatExec := &stubExecutor{
		events: []agent.Event{
			agent.NewCompleteEvent(&agent.Completion{Content: "partial", Done: true}),
			agent.NewLoopExitEvent(errors.New("loop broke")),
		},
	}

	svc := newTestService(t, chatExec, &stubSessionsRepo{}, nil, nil, nil)

	got, err := svc.Call(callerAgentContext(), "", profile.ID("sub-agent"), "please do", nil)
	if err != nil {
		t.Fatalf("Call() error = %v", err)
	}

	if !strings.Contains(got, "partial") {
		t.Fatalf("Call() = %q, want response containing %q", got, "partial")
	}
	if !strings.Contains(got, "loop broke") {
		t.Fatalf("Call() = %q, want response containing %q", got, "loop broke")
	}
}

func TestCall_ChatError(t *testing.T) {
	sentinel := errors.New("chat is broken")
	chatExec := &stubExecutor{chatErr: sentinel}

	svc := newTestService(t, chatExec, &stubSessionsRepo{}, nil, nil, nil)

	got, err := svc.Call(callerAgentContext(), "", profile.ID("sub-agent"), "please do", nil)
	if !errors.Is(err, sentinel) {
		t.Fatalf("Call() error = %v, want %v", err, sentinel)
	}
	if got != "" {
		t.Fatalf("Call() = %q, want empty result", got)
	}
}
