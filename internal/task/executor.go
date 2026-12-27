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

const ExtrasTaskAutonomusKey = "autonomus"

var _ Executor = (*executor)(nil)

type executor struct {
	sessionSvc   *session.Service
	chatExecutor chat.Executor
	logger       *slog.Logger
}

func NewExecutor(
	sessionSvc *session.Service,
	chatExecutor chat.Executor,
	logger *slog.Logger,
) *executor {
	return &executor{
		sessionSvc:   sessionSvc,
		chatExecutor: chatExecutor,
		logger:       logger,
	}
}

func (s *executor) Execute(ctx context.Context, t Config) {
	logger := s.logger.With("task", t.Name)

	for _, r := range t.Recipients {
		logger = logger.With("agent", r)

		logger.InfoContext(ctx, "processing started")
		if err := s.processRecipientTask(ctx, r, t.Request); err != nil {
			logger.ErrorContext(ctx, "processing", "error", err)
		}
	}
}

func (s *executor) processRecipientTask(ctx context.Context, profileID profile.ID, request string) error {
	extras := map[string]any{
		ExtrasTaskAutonomusKey: true,
	}

	sessID, err := s.sessionSvc.Create(profileID, extras)
	if err != nil {
		return err
	}

	msg := strings.Join([]string{prompt.GetAutonomusGuidance(), request}, "\n\n")

	return s.chatExecutor.Chat(
		ctx,
		chat.Request{
			SessionID:             sessID,
			UserMessage:           agent.NewUserMessage(msg),
			Logging:               true,
			AdditionalToolServers: []agent.ToolServer{},
			Handler:               &dropEventHandler{},
		},
	)
}

var _ chat.EventHandler = (*dropEventHandler)(nil)

type dropEventHandler struct{}

func (*dropEventHandler) HandleCompletionMistakeEvent(context.Context, *agent.CompletionMistakeEvent) error {
	return nil
}

func (*dropEventHandler) HandleCompactionEvent(context.Context, *agent.CompactionEvent) error {
	return nil
}

func (*dropEventHandler) HandleCompleteEvent(context.Context, *agent.CompleteEvent) error {
	return nil
}

func (*dropEventHandler) HandleLoopExitEvent(context.Context, *agent.LoopExitEvent) error {
	return nil
}

func (*dropEventHandler) HandleToolCallErrEvent(context.Context, *agent.ToolCallErrEvent) error {
	return nil
}

func (*dropEventHandler) HandleToolResultEvent(context.Context, *agent.ToolResultEvent) error {
	return nil
}
