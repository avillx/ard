package subagent

import (
	"ard/internal/chat"
	"ard/internal/profile"
	"ard/internal/runtime"
	"ard/internal/session"
	"ard/internal/todo"
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"
)

var _ chat.EventHandler = (*subAgentEventHandler)(nil)

type subAgentEventHandler struct {
	sessID    session.ID
	profileID profile.ID
	todosSvc  todoService

	createdAt time.Time

	logger *slog.Logger

	// This var sets in agent run time
	lastContent      string
	loopExitErr      error
	mistakes         []error
	toolErrs         []error
	compactionsCount int
	stopedAt         time.Time
}

func NewEventHandler(
	sessID session.ID,
	profileID profile.ID,
	todosSvc todoService,
	logger *slog.Logger,
) *subAgentEventHandler {
	return &subAgentEventHandler{
		sessID:      sessID,
		profileID:   profileID,
		lastContent: "No response from sub agent",
		mistakes:    []error{},
		toolErrs:    []error{},
		createdAt:   time.Now(),
		todosSvc:    todosSvc,
		logger:      logger,
	}
}

func (h *subAgentEventHandler) HandleCompleteEvent(_ context.Context, ev *runtime.CompleteEvent) error {
	respond := ev.Complete().Content
	if respond != "" {
		h.lastContent = ev.Complete().Content
	}
	return nil
}

func (h *subAgentEventHandler) HandleLoopExitEvent(_ context.Context, ev *runtime.LoopExitEvent) error {
	h.loopExitErr = ev.Err()
	h.stopedAt = time.Now()
	return nil
}

func (h *subAgentEventHandler) HandleCompletionMistakeEvent(
	_ context.Context,
	ev *runtime.CompletionMistakeEvent,
) error {
	h.mistakes = append(h.mistakes, ev.Err())
	return nil
}

func (h *subAgentEventHandler) HandleCompactionEvent(context.Context, *runtime.CompactionEvent) error {
	h.compactionsCount++
	return nil
}

func (h *subAgentEventHandler) HandleToolCallErrEvent(_ context.Context, ev *runtime.ToolCallErrEvent) error {
	h.toolErrs = append(h.toolErrs, fmt.Errorf("tool %s: %w", ev.ToolName(), ev.Err()))
	return nil
}

func (*subAgentEventHandler) HandleToolResultEvent(context.Context, *runtime.ToolResultEvent) error {
	return nil
}

func (h *subAgentEventHandler) representResponse() string {
	var sb strings.Builder

	// Represent sub agent response
	fmt.Fprintf(&sb, "# Agent respond:\n\n%s", h.lastContent)

	// Represent metadata of request
	fmt.Fprintf(&sb, "\n\n\n---\n\n")
	fmt.Fprintf(&sb, "\n\n\n# Reponse meta info:\n\n")
	fmt.Fprintf(&sb, "Sub agent profile ID: %s\n", h.profileID)
	fmt.Fprintf(&sb, "Sub agent session ID: %s\n", h.sessID)
	fmt.Fprintf(&sb, "Time to request: %s\n", h.stopedAt.Sub(h.createdAt).String())

	// Represent problems
	reprCompactions(&sb, h.compactionsCount)
	reprToolErrs(&sb, h.toolErrs)
	reprMistakes(&sb, h.mistakes)
	reprLoopErr(&sb, h.loopExitErr)

	// Represent todo's
	todos, err := h.todosSvc.List(h.sessID)
	if err != nil {
		h.logger.Error("represent todos in sub agent respond", "error", err)
	}
	if len(todos) > 0 {
		reprTODOs(&sb, todos)
	}

	return sb.String()
}

func reprCompactions(w io.Writer, compactionsCount int) {
	if compactionsCount > 0 {
		fmt.Fprintf(w, "\n\n\n## Context Compactions\n\n")
		fmt.Fprintf(
			w, "This session reaches lenght limit %d times.\n", compactionsCount,
		)
		fmt.Fprintf(w, "Is not an error but this means tasks it is very complex\n")
	}
}

func reprToolErrs(w io.Writer, errs []error) {
	if len(errs) > 0 {
		fmt.Fprintf(w, "\n\n\n## Tool Errors\n\n")
		fmt.Fprintf(w, "While agent process your request agent recive tool errors: \n")
		for i, te := range errs {
			fmt.Fprintf(w, "%d. %v\n", i+1, te)
		}
	}
}

func reprMistakes(w io.Writer, errs []error) {
	if len(errs) > 0 {
		fmt.Fprintf(w, "\n\n## Respond errors\n\n")
		fmt.Fprintf(w, "While agent try to respond and stop acting, it makes mistakes:\n")
		for i, err := range errs {
			fmt.Fprintf(w, "%d. %v\n", i+1, err)
		}
	}
}

func reprLoopErr(w io.Writer, err error) {
	if err != nil {
		fmt.Fprintf(w, "\n\n## Loop Error\n\n")
		fmt.Fprintf(w, "Sub agent fall with error: %v\n", err)
	}
}

func reprTODOs(w io.Writer, todos []todo.Item) {
	fmt.Fprintf(w, "\n\n## TODO's\n\n")
	fmt.Fprintf(w, "While process request sub agent follow todos:\n%s\n\n", todo.RepresentItemsList(todos))

	declinedTodosCount := 0
	pending := 0
	inProgress := 0
	for _, t := range todos {
		if t.Status == todo.Declined {
			declinedTodosCount++
		}
		if t.Status == todo.Pending {
			pending++
		}
		if t.Status == todo.InProgress {
			inProgress++
		}
	}

	if declinedTodosCount > 0 {
		fmt.Fprintf(w, "Sub agent decline %d tasks.\n", declinedTodosCount)
	}
	if pending > 0 || inProgress > 0 {
		fmt.Fprintf(
			w, "Sub agent has %d pending and %d in progress todo's\n", pending, inProgress,
		)
		fmt.Fprintf(
			w, "It will never done if you not recall this sub agent with this session\n",
		)
	}
}
