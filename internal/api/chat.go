package api

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/runtime"
	"ard/internal/session"
	"context"
	"errors"
	"log/slog"
	"net/http"
)

// buffer of events emitted by a running agent loop.
const runtimeEventBuffer = 16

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

func (h *chatHandler) Interrupt(w http.ResponseWriter, r *http.Request) Response {
	sessionID := session.ID(r.PathValue("session"))
	h.chatDispatcher.Interrupt(sessionID)
	w.WriteHeader(http.StatusAccepted)
	return NewResponse(http.StatusOK)
}

// POST /chat/{session}.
func (h *chatHandler) Chat(w http.ResponseWriter, r *http.Request) Response {
	sessionID := session.ID(r.PathValue("session"))

	stream := newStream(w)
	defer stream.close()

	// should send error to stream to avoid superflous
	chatReqDTO, err := decode[ChatRequestDTO](r)
	if err != nil {
		stream.sendError(http.StatusBadRequest, err)
		h.logger.ErrorContext(r.Context(), "bad request",
			"session", sessionID,
			"error", err,
		)
		return nil
	}

	providedToolServers, releaseProvidedTools := registerProvidedToolServers(
		h.provToolRegister,
		stream,
		chatReqDTO.ProvidedToolServers,
	)
	defer releaseProvidedTools()

	err = h.chatDispatcher.Chat(r.Context(), chat.Request{
		SessionID:           sessionID,
		UserMessage:         agent.NewUserMessage(chatReqDTO.UserRequest),
		Logging:             chatReqDTO.Logging,
		ProvidedToolServers: providedToolServers,
		Handler:             &streamEventHandler{stream: stream},
	})
	if err != nil {
		stream.sendError(http.StatusBadRequest, err)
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

func (h *streamEventHandler) HandleCompletionMistakeEvent(_ context.Context, ev *runtime.CompletionMistakeEvent) error {
	h.stream.send(CompletionMistakeDTO{
		Type:  CompleteMistake,
		Cause: ev.Err().Error(),
	})
	return nil
}

func (h *streamEventHandler) HandleCompactionEvent(_ context.Context, ev *runtime.CompactionEvent) error {
	h.stream.send(CompactionDTO{
		Type: Compaction,
		// TODO: eliminate this shit
		Message: "compaction has been proceed",
		Result:  ev.Summary(),
	})
	return nil
}

func (h *streamEventHandler) HandleCompleteEvent(_ context.Context, ev *runtime.CompleteEvent) error {
	c := ev.Complete()
	h.stream.send(CompletionDTO{
		Type:      Complete,
		Done:      c.Done,
		Content:   c.Content,
		ToolCalls: toolCallsToDTO(c.ToolCalls),
	})
	return nil
}

func (h *streamEventHandler) HandleLoopExitEvent(_ context.Context, ev *runtime.LoopExitEvent) error {
	cause := ""
	// eliminate cancellation error
	if errors.Is(ev.Err(), context.Canceled) {
		ev = runtime.NewLoopExitEvent(nil)
	}
	if err := ev.Err(); err != nil {
		cause = err.Error()
	}
	h.stream.send(LoopExitDTO{
		Type:  LoopExit,
		Cause: cause,
	})
	return nil
}

func (h *streamEventHandler) HandleToolCallErrEvent(_ context.Context, ev *runtime.ToolCallErrEvent) error {
	h.stream.send(ToolErrorDTO{
		Type:     ToolError,
		Cause:    ev.Err().Error(),
		ToolName: ev.ToolName(),
		Args:     ev.ToolArgs(),
	})
	return nil
}

func (h *streamEventHandler) HandleToolResultEvent(_ context.Context, ev *runtime.ToolResultEvent) error {
	tr := ev.Result()
	h.stream.send(ToolResultDTO{
		Type:   ToolResult,
		ID:     tr.ID,
		Result: tr.Result,
	})
	return nil
}
