package hooks

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/prompt"
	"ard/internal/runtime"
	"ard/internal/session"
	"ard/internal/tools"
	"context"
	"fmt"
	"strings"
	"sync"
)

type todoStorage interface {
	List(session.ID) []tools.TodoItem
}

const maxIncomplitedTodoAttempts = 3

// TODO: now agent runtime is control mistakes in compltions and drop loop agter
// several bad attempts to stop without result. attemt counter is not actual anymore.
var _ runtime.CompletionHook = (*UndoneTodoHook)(nil)

type UndoneTodoHook struct {
	storage todoStorage

	attemptCounter map[session.ID]int
	mu             sync.Mutex
}

func NewUndoneTodoHook(storage todoStorage) *UndoneTodoHook {
	return &UndoneTodoHook{
		storage:        storage,
		attemptCounter: map[session.ID]int{},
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

	undoneTodos := h.extractUndoneTodos(sessID)

	if len(undoneTodos) > 0 {
		taskList := todoToList(undoneTodos)

		if h.isAgentCantHandle(sessID) {
			h.dropAttempts(sessID)
			return c, fmt.Errorf("agent can't handle with undone tasks")
		}

		h.increaseAttempts(sessID)

		c.Done = false

		caution := prompt.UndoneTodosCaution(taskList)
		return c, agent.NewAgentMistakeError(caution)
	}

	h.dropAttempts(sessID)

	return c, nil
}

func (h *UndoneTodoHook) extractUndoneTodos(sessID session.ID) []tools.TodoItem {
	var undoneTodos []tools.TodoItem
	for _, item := range h.storage.List(sessID) {
		if item.Status != tools.Done && item.Status != tools.Declined {
			undoneTodos = append(undoneTodos, item)
		}
	}
	return undoneTodos
}

func (h *UndoneTodoHook) increaseAttempts(sessID session.ID) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.attemptCounter[sessID]++
}

func (h *UndoneTodoHook) dropAttempts(sessID session.ID) {
	h.mu.Lock()
	defer h.mu.Unlock()

	delete(h.attemptCounter, sessID)
}

func (h *UndoneTodoHook) isAgentCantHandle(sessID session.ID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.attemptCounter[sessID] >= maxIncomplitedTodoAttempts
}

func todoToList(todoItems []tools.TodoItem) string {
	var b strings.Builder
	for _, t := range todoItems {
		fmt.Fprintf(&b, "%s\n", t.String())
	}
	return b.String()
}
