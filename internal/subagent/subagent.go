package subagent

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/profile"
	"ard/internal/prompt"
	"ard/internal/runtime"
	"ard/internal/session"
	"context"
	"errors"
	"fmt"
	"log/slog"
)

var ErrCallStackOverflow = errors.New("sub agent call is overflow")

const maxSubAgentDepth = 3

type Service struct {
	chatExecutor chat.Executor
	sessService  *session.Service
	logger       *slog.Logger
}

func NewService(
	chatExecutor chat.Executor,
	sessService *session.Service,
	logger *slog.Logger,
) *Service {
	return &Service{
		chatExecutor: chatExecutor,
		sessService:  sessService,
		logger:       logger.WithGroup("sub_agent"),
	}
}

func (s *Service) Call(
	ctx context.Context,
	profileID profile.ID,
	request string,
) (string, error) {
	// prevent sub agent loop
	ctx, isOverflow := subAgentCallStack(ctx, subAgentCall{subagentProfile: profileID})
	if isOverflow {
		return "", ErrCallStackOverflow
	}

	// create session
	sessID, err := s.sessService.Create(profileID, prompt.SubAgentGuidance())
	if err != nil {
		return "", err
	}

	logger := s.logger.With("profile", profileID, "session", sessID)
	logger.InfoContext(ctx, "running")

	evHandler := &subAgentEventHandler{}
	err = s.chatExecutor.Chat(
		ctx,
		chat.Request{
			SessionID:   sessID,
			UserMessage: agent.NewUserMessage(request),
			Logging:     false,
			Handler:     evHandler,
		},
	)
	if err != nil {
		logger.ErrorContext(ctx, "agent has problems with sub agent",
			"error", err,
		)
		return "", err
	}

	lastAgentMessageContent := evHandler.lastContent
	if evHandler.loopExitErr != nil {
		logger.ErrorContext(ctx,
			"fall with error",
			"error", evHandler.loopExitErr,
		)

		message := fmt.Sprintf("sub agent: profile %s: fall with error", profileID)
		lastAgentMessageContent += message
	}

	return lastAgentMessageContent, nil
}

type ctxKey struct{}

type subAgentCall struct {
	subagentProfile profile.ID
}

func subAgentCallStack(ctx context.Context, s subAgentCall) (context.Context, bool) {
	callStack, _ := ctx.Value(ctxKey{}).([]subAgentCall)
	if len(callStack) >= maxSubAgentDepth {
		return ctx, true
	}
	newStack := append([]subAgentCall{s}, callStack...)
	return context.WithValue(ctx, ctxKey{}, newStack), false
}

var _ chat.EventHandler = (*subAgentEventHandler)(nil)

type subAgentEventHandler struct {
	lastContent string
	loopExitErr error
}

func (h *subAgentEventHandler) HandleCompleteEvent(_ context.Context, ev *runtime.CompleteEvent) error {
	h.lastContent = ev.Complete().Content
	return nil
}

func (h *subAgentEventHandler) HandleLoopExitEvent(_ context.Context, ev *runtime.LoopExitEvent) error {
	h.loopExitErr = ev.Err()
	return nil
}

func (*subAgentEventHandler) HandleCompletionMistakeEvent(context.Context, *runtime.CompletionMistakeEvent) error {
	return nil
}

func (*subAgentEventHandler) HandleCompactionEvent(context.Context, *runtime.CompactionEvent) error {
	return nil
}

func (*subAgentEventHandler) HandleToolCallErrEvent(context.Context, *runtime.ToolCallErrEvent) error {
	return nil
}

func (*subAgentEventHandler) HandleToolResultEvent(context.Context, *runtime.ToolResultEvent) error {
	return nil
}
