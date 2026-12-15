package api

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/runtime"
	"ard/internal/session"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

type EventType string

const (
	Complete        EventType = "complete"
	CompleteMistake EventType = "complete_mistake"
	ToolResult      EventType = "tool_result"
	ToolError       EventType = "tool_error"
	Compaction      EventType = "compaction"
	ProvidedCall    EventType = "provided_toolcall"
	LoopExit        EventType = "loop_exit"
)

// buffer of events emitted by a running agent loop.
const runtimeEventBuffer = 16

type EventTypeDTO struct {
	Type EventType `json:"type"`
}

type CompletionDTO struct {
	EventTypeDTO

	Done      bool          `json:"done"`
	Content   string        `json:"completion"`
	ToolCalls []ToolCallDTO `json:"tool_calls"`
}

type CompletionMistakeDTO struct {
	EventTypeDTO

	Cause string `json:"error"`
}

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

	type RequestDTO struct {
		UserRequest         []agent.ContentPart     `json:"user_request"`
		Logging             bool                    `json:"logging,omitempty"`
		AdditionalPrompt    string                  `json:"additional_prompt,omitempty"`
		ProvidedToolServers []ProvidedToolServerDTO `json:"tool_servers,omitempty"`
	}

	stream := newStream(w)
	defer stream.close()

	// should send error to stream to avoid superflous
	chatReqDTO, err := decode[RequestDTO](r)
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

type ToolErrorDTO struct {
	EventTypeDTO

	Cause    string              `json:"cause"`
	ToolName agent.ToolName      `json:"tool_name"`
	Args     agent.ToolArguments `json:"args"`
}

type CompactionDTO struct {
	EventTypeDTO

	Message string `json:"message"`
	Result  string `json:"result"`
}

type ToolResultDTO struct {
	EventTypeDTO

	ID     string              `json:"id"`
	Result []agent.ContentPart `json:"result"`
}

type ToolCallDTO struct {
	ID   string         `json:"id"`
	Name agent.ToolName `json:"tool"`
	Args map[string]any `json:"args"`
}

func toolCallsToDTO(calls []*agent.ToolCall) []ToolCallDTO {
	dtos := []ToolCallDTO{}

	for _, c := range calls {
		var args map[string]any
		if err := json.Unmarshal(c.Arguments, &args); err != nil {
			args = map[string]any{"inavlid_args": string(c.Arguments)}
		}
		dtos = append(dtos, ToolCallDTO{
			ID:   c.ID,
			Name: c.ToolName,
			Args: args,
		})
	}

	return dtos
}

type LoopExitDTO struct {
	EventTypeDTO

	Cause string `json:"cause,omitempty"`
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
