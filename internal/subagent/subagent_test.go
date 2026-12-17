package subagent

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/profile"
	"ard/internal/runtime"
	"ard/internal/session"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
)

type stubExecutor struct {
	events  []runtime.Event
	chatErr error
}

func (e *stubExecutor) Chat(ctx context.Context, r chat.Request) error {
	for _, ev := range e.events {
		if err := dispatchEvent(ctx, r.Handler, ev); err != nil {
			return err
		}
	}

	return e.chatErr
}

func dispatchEvent(ctx context.Context, h chat.EventHandler, ev runtime.Event) error {
	switch ev := ev.(type) {
	case *runtime.CompleteEvent:
		return h.HandleCompleteEvent(ctx, ev)
	case *runtime.LoopExitEvent:
		return h.HandleLoopExitEvent(ctx, ev)
	case *runtime.CompactionEvent:
		return h.HandleCompactionEvent(ctx, ev)
	case *runtime.CompletionMistakeEvent:
		return h.HandleCompletionMistakeEvent(ctx, ev)
	case *runtime.ToolCallErrEvent:
		return h.HandleToolCallErrEvent(ctx, ev)
	case *runtime.ToolResultEvent:
		return h.HandleToolResultEvent(ctx, ev)
	default:
		return fmt.Errorf("unexpected event type %T", ev)
	}
}

type stubSessionsRepo struct{}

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
	return nil, nil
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

func (c stubProfileChecker) IsExist(profile.ID) (bool, error) {
	return c.exists, c.err
}

func newTestService(t *testing.T, chatExec chat.Executor, repo session.SessionsRepo) *Service {
	t.Helper()

	sessService := session.NewService(
		repo,
		stubUUID{id: "session-1"},
		stubProfileChecker{exists: true},
		slog.New(slog.DiscardHandler),
	)

	return NewService(
		chatExec,
		sessService,
		slog.New(slog.DiscardHandler),
	)
}

func TestCall_HappyPath(t *testing.T) {
	repo := &stubSessionsRepo{}
	chatExec := &stubExecutor{
		events: []runtime.Event{
			runtime.NewCompleteEvent(&agent.Completion{Content: "done", Done: true}),
			runtime.NewLoopExitEvent(nil),
		},
	}

	svc := newTestService(t, chatExec, repo)

	got, err := svc.Call(context.Background(), profile.ID("sub-agent"), "please do")
	if err != nil {
		t.Fatalf("Call() error = %v", err)
	}
	if got != "done" {
		t.Fatalf("Call() = %q, want %q", got, "done")
	}
}

func TestCall_CallStackOverflow(t *testing.T) {
	repo := &stubSessionsRepo{}
	svc := newTestService(t, &stubExecutor{}, repo)

	ctx := context.Background()
	for range maxSubAgentDepth {
		ctx, _ = subAgentCallStack(ctx, subAgentCall{subagentProfile: profile.ID("nested")})
	}

	got, err := svc.Call(ctx, profile.ID("sub-agent"), "please do")
	if !errors.Is(err, ErrCallStackOverflow) {
		t.Fatalf("Call() error = %v, want ErrCallStackOverflow", err)
	}
	if got != "" {
		t.Fatalf("Call() = %q, want empty result", got)
	}
}

func TestCall_LoopExitError(t *testing.T) {
	chatExec := &stubExecutor{
		events: []runtime.Event{
			runtime.NewCompleteEvent(&agent.Completion{Content: "partial", Done: true}),
			runtime.NewLoopExitEvent(errors.New("loop broke")),
		},
	}

	svc := newTestService(t, chatExec, &stubSessionsRepo{})

	got, err := svc.Call(context.Background(), profile.ID("sub-agent"), "please do")
	if err != nil {
		t.Fatalf("Call() error = %v", err)
	}

	want := "partialsub agent: profile sub-agent: fall with error"
	if got != want {
		t.Fatalf("Call() = %q, want %q", got, want)
	}
}

func TestCall_ChatError(t *testing.T) {
	sentinel := errors.New("chat is broken")
	chatExec := &stubExecutor{chatErr: sentinel}

	svc := newTestService(t, chatExec, &stubSessionsRepo{})

	got, err := svc.Call(context.Background(), profile.ID("sub-agent"), "please do")
	if !errors.Is(err, sentinel) {
		t.Fatalf("Call() error = %v, want %v", err, sentinel)
	}
	if got != "" {
		t.Fatalf("Call() = %q, want empty result", got)
	}
}
