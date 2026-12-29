package api

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/model"
	"ard/internal/profile"
	"ard/internal/session"
	"context"
	"errors"
	"log/slog"
	"net/http"
)

type chatHandler struct {
	chatDispatcher   *chat.Dispatcher
	provToolRegister providedToolRegister
	logger           *slog.Logger
}

func NewChatHandler(
	chatDispatcher *chat.Dispatcher,
	provToolRegister providedToolRegister,
	logger *slog.Logger,
) *chatHandler {
	return &chatHandler{
		provToolRegister: provToolRegister,
		chatDispatcher:   chatDispatcher,
		logger:           logger.WithGroup("chat"),
	}
}

func (h *chatHandler) interrupt(_ http.ResponseWriter, r *http.Request) Response {
	sessionID := session.ID(r.PathValue("session"))
	h.chatDispatcher.Interrupt(sessionID)
	return NewResponse(http.StatusAccepted)
}

func (h *chatHandler) chat(w http.ResponseWriter, r *http.Request) Response {
	sessionID := session.ID(r.PathValue("session"))

	stream := newStream(w)
	defer stream.close()

	// should send error to stream to avoid superflous
	chatReq, err := decodeValid[ChatRequest](r)
	if err != nil {
		stream.sendError(http.StatusBadRequest, err)
		h.logger.ErrorContext(r.Context(), "bad request",
			"session", sessionID,
			"error", err,
		)
		return nil
	}

	providedToolServers, releaseProvidedTools := resolveProvidedToolServers(
		h.provToolRegister,
		stream,
		chatReq.ProvidedToolServers,
	)
	defer releaseProvidedTools()

	err = h.chatDispatcher.Chat(r.Context(), chatReq.toRequest(
		sessionID,
		providedToolServers,
		&streamEventHandler{stream: stream},
	))
	if err != nil {
		if errors.Is(err, session.ErrSessionNotExist) ||
			errors.Is(err, profile.ErrProfileIsNotExist) ||
			errors.Is(err, model.ErrModelNotExist) ||
			errors.Is(err, chat.ErrEmptyValue) {
			stream.sendError(http.StatusBadRequest, err)
		} else {
			stream.sendError(http.StatusInternalServerError, err)
		}

		h.logger.ErrorContext(r.Context(), "chat error",
			"session", sessionID,
			"error", err,
		)
	}

	return nil
}

var _ chat.EventHandler = (*streamEventHandler)(nil)

type streamEventHandler struct {
	stream *Stream
}

func (h *streamEventHandler) HandleCompletionMistakeEvent(_ context.Context, ev *agent.CompletionMistakeEvent) error {
	h.stream.send(CompletionMistakeResponse{
		Type:  CompleteMistake,
		Cause: ev.Err().Error(),
	})
	return nil
}

func (h *streamEventHandler) HandleCompactionEvent(_ context.Context, ev *agent.CompactionEvent) error {
	h.stream.send(CompactionResponse{
		Type: Compaction,
		// TODO: eliminate this shit
		Message: "compaction has been proceed",
		Result:  ev.Summary(),
	})
	return nil
}

func (h *streamEventHandler) HandleCompleteEvent(_ context.Context, ev *agent.CompleteEvent) error {
	c := ev.Complete()
	h.stream.send(CompletionResponse{
		Type:      Complete,
		Done:      c.Done,
		Content:   c.Content,
		ToolCalls: toolCallsToResponses(c.ToolCalls),
	})
	return nil
}

func (h *streamEventHandler) HandleLoopExitEvent(_ context.Context, ev *agent.LoopExitEvent) error {
	cause := ""
	// eliminate cancellation error
	if errors.Is(ev.Err(), context.Canceled) {
		ev = agent.NewLoopExitEvent(nil)
	}
	if err := ev.Err(); err != nil {
		cause = err.Error()
	}
	h.stream.send(LoopExitResponse{
		Type:  LoopExit,
		Cause: cause,
	})
	return nil
}

func (h *streamEventHandler) HandleToolCallErrEvent(_ context.Context, ev *agent.ToolCallErrEvent) error {
	h.stream.send(ToolErrorResponse{
		Type:     ToolError,
		Cause:    ev.Err().Error(),
		ToolName: ev.ToolName(),
		Args:     ev.ToolArgs(),
	})
	return nil
}

func (h *streamEventHandler) HandleToolResultEvent(_ context.Context, ev *agent.ToolResultEvent) error {
	tr := ev.Result()
	h.stream.send(ToolResultResponse{
		Type:   ToolResult,
		ID:     tr.ID,
		Result: tr.Result,
	})
	return nil
}
