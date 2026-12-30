package task

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/profile"
	"ard/internal/prompt"
	"ard/internal/session"
	"context"
	"log/slog"
	"strings"
)

const ExtrasTaskAutonomousKey = "autonomus"

type SessionCreator interface {
	Create(profile.ID, map[string]any) (session.ID, error)
}

var _ Executor = (*executor)(nil)

type executor struct {
	sessionCreator SessionCreator
	chatExecutor   chat.Executor
	logger         *slog.Logger
}

func NewExecutor(
	sessionCreator SessionCreator,
	chatExecutor chat.Executor,
	logger *slog.Logger,
) *executor {
	return &executor{
		sessionCreator: sessionCreator,
		chatExecutor:   chatExecutor,
		logger:         logger,
	}
}

func (s *executor) Execute(ctx context.Context, t Config) {
	if err := s.processRecipientTask(ctx, t.Profile, t.Request); err != nil {
		s.logger.ErrorContext(ctx, "processing", "task", t.Name, "profile", t.Profile, "error", err)
	}
}

func (s *executor) processRecipientTask(ctx context.Context, profileID profile.ID, request string) error {
	extras := map[string]any{
		ExtrasTaskAutonomousKey: true,
	}

	sessID, err := s.sessionCreator.Create(profileID, extras)
	if err != nil {
		return err
	}

	msg := strings.Join([]string{prompt.GetAutonomousGuidance(), request}, "\n\n")

	return s.chatExecutor.Chat(
		ctx,
		chat.Request{
			SessionID:             sessID,
			UserMessage:           agent.NewUserMessage(msg),
			Logging:               true,
			AdditionalToolServers: []agent.ToolServer{},
			Handler:               &discardEventHandler{},
		},
	)
}

var _ chat.EventHandler = (*discardEventHandler)(nil)

type discardEventHandler struct{}

func (*discardEventHandler) HandleCompletionMistakeEvent(context.Context, *agent.CompletionMistakeEvent) error {
	return nil
}

func (*discardEventHandler) HandleCompactionEvent(context.Context, *agent.CompactionEvent) error {
	return nil
}

func (*discardEventHandler) HandleCompleteEvent(context.Context, *agent.CompleteEvent) error {
	return nil
}

func (*discardEventHandler) HandleLoopExitEvent(context.Context, *agent.LoopExitEvent) error {
	return nil
}

func (*discardEventHandler) HandleToolCallErrEvent(context.Context, *agent.ToolCallErrEvent) error {
	return nil
}

func (*discardEventHandler) HandleToolResultEvent(context.Context, *agent.ToolResultEvent) error {
	return nil
}
