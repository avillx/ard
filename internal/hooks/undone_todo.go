package hooks

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/prompt"
	"ard/internal/session"
	"ard/internal/todo"
	"context"
	"fmt"
)

type todoSolveChecker interface {
	UnresolvedTODOsList(sessID session.ID) ([]todo.Item, error)
}

var _ agent.CompletionHook = (*UndoneTodoHook)(nil)

type UndoneTodoHook struct {
	todoChecker todoSolveChecker
}

func NewUndoneTodoHook(todoChecker todoSolveChecker) *UndoneTodoHook {
	return &UndoneTodoHook{todoChecker: todoChecker}
}

func (h *UndoneTodoHook) Apply(
	ctx context.Context,
	c *agent.Completion,
) (*agent.Completion, error) {
	if !c.Done {
		return c, nil
	}

	sessID, ok := chat.SessionIDFromContext(ctx)
	if !ok {
		return c, fmt.Errorf("todo hook: has no session ID")
	}

	todos, err := h.todoChecker.UnresolvedTODOsList(sessID)
	if err != nil {
		return nil, err
	}

	if len(todos) == 0 {
		return c, nil
	}

	c.Done = false
	caution := prompt.UndoneTodosCaution(todo.RepresentItemsList(todos))
	return c, agent.NewAgentMistakeError(caution)
}
