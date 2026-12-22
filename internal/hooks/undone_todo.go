package hooks

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/profile"
	"ard/internal/prompt"
	"ard/internal/runtime"
	"ard/internal/session"
	"ard/internal/todo"
	"ard/internal/tools"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

var ErrNoTODOTools = errors.New("agent has unsoloved todos, but has no tools to solove it")

type todoSoloveChecker interface {
	UnsolovedTODOsList(sessID session.ID) ([]todo.Item, error)
}

type profileStorage interface {
	Get(profile.ID) (profile.Profile, error)
}

var _ runtime.CompletionHook = (*UndoneTodoHook)(nil)

type UndoneTodoHook struct {
	todoChecker todoSoloveChecker
	ps          profileStorage
}

func NewUndoneTodoHook(todoChecker todoSoloveChecker, ps profileStorage) *UndoneTodoHook {
	return &UndoneTodoHook{
		todoChecker: todoChecker,
		ps:          ps,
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

	todos, err := h.todoChecker.UnsolovedTODOsList(sessID)
	if err != nil {
		return nil, err
	}

	if len(todos) == 0 {
		return c, nil
	}

	profileID, ok := chat.ProfileIDFromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("todo hook: has no profile ID")
	}

	profile, err := h.ps.Get(profileID)
	if err != nil {
		return nil, fmt.Errorf("todo hook: %w", err)
	}

	if !slices.Contains(profile.ToolServers(), tools.TODOToolServerName) {
		return nil, fmt.Errorf("todo hook: %w", ErrNoTODOTools)
	}

	c.Done = false
	caution := prompt.UndoneTodosCaution(todoToList(todos))
	return c, agent.NewAgentMistakeError(caution)
}

func todoToList(todoItems []todo.Item) string {
	var b strings.Builder
	for _, t := range todoItems {
		fmt.Fprintf(&b, "%d. %s\n", t.ID, t.Title)
	}
	return b.String()
}
