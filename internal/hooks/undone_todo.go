package hooks

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/prompt"
	"ard/internal/runtime"
	"ard/internal/session"
	"ard/internal/todo"
	"context"
	"fmt"
	"strings"
	"sync"
)

type todoStorage interface {
	Get(session.ID) ([]todo.Item, error)
}

var _ runtime.CompletionHook = (*UndoneTodoHook)(nil)

type UndoneTodoHook struct {
	storage todoStorage
	mu      sync.Mutex
}

func NewUndoneTodoHook(storage todoStorage) *UndoneTodoHook {
	return &UndoneTodoHook{
		storage: storage,
	}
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

	undoneTodos, err := h.extractUndoneTodos(sessID)
	if err != nil {
		return c, err
	}
	c.Done = false
	caution := prompt.UndoneTodosCaution(todoToList(undoneTodos))
	return c, agent.NewAgentMistakeError(caution)
}

func (h *UndoneTodoHook) extractUndoneTodos(sessID session.ID) ([]todo.Item, error) {
	var undoneTodos []todo.Item

	todos, err := h.storage.Get(sessID)
	if err != nil {
		return nil, err
	}

	for _, item := range todos {
		if item.Status != todo.Done && item.Status != todo.Declined {
			undoneTodos = append(undoneTodos, item)
		}
	}
	return undoneTodos, nil
}

func todoToList(todoItems []todo.Item) string {
	var b strings.Builder
	for _, t := range todoItems {
		fmt.Fprintf(&b, "%d. %s\n", t.ID, t.Title)
	}
	return b.String()
}
