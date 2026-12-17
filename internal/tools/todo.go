package tools

import (
	"ard/internal/agent"
	"context"
	"fmt"
	"strings"
)

type TodoToolServer struct {
	*BuildInToolServer
}

func NewTodoToolServer(todoStorage TodoStore) *TodoToolServer {
	return &TodoToolServer{
		BuildInToolServer: NewBuildInToolServer(
			&CreateTodoTool{Store: todoStorage},
			&ListTodoTool{Store: todoStorage},
			&UpdateTodoTool{Store: todoStorage},
		),
	}
}

func (t *TodoToolServer) Instruction() string {
	return `## Todo managment:
When your task is too complex create a plan with todo list and follow it step by step
Use create_todo to plan steps before starting a multistep task.
Keep titles short and action-oriented.`
}

type Status string

const (
	Pending    Status = "pending"
	InProgress Status = "in_progress"
	Done       Status = "done"
	Declined   Status = "declined"
)

var statusBadge = map[Status]string{ //nolint: gochecknoglobals // no need to create map via factory so it var
	Pending:    "[ ]",
	InProgress: "[>]",
	Done:       "[x]",
	Declined:   "[-]",
}

func renderList(items []TodoItem) string {
	if len(items) == 0 {
		return "_No todos yet._"
	}
	var sb strings.Builder
	for _, item := range items {
		fmt.Fprintf(&sb, "%s\n", item.String())
	}
	return sb.String()
}

type CreateTodoTool struct{ Store TodoStore }

func (t *CreateTodoTool) Name() agent.ToolName { return "create_todo" }
func (t *CreateTodoTool) Description() string  { return "Create one or more todos" }

func (t *CreateTodoTool) Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"titles": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "string",
				},
				"description": "Todo titles to create",
			},
		},
		"required": []string{"titles"},
	}
}

func (t *CreateTodoTool) Call(ctx context.Context, rawArgs agent.ToolArguments) ([]agent.ContentPart, error) {
	args, err := UnwrapArgs[struct {
		Titles []string `json:"titles"`
	}](rawArgs)
	if err != nil {
		return nil, err
	}

	sessionID := MustSessionID(ctx)

	items := make([]TodoItem, len(args.Titles))
	for i, title := range args.Titles {
		items[i] = TodoItem{Title: title}
	}
	t.Store.Add(sessionID, items)

	all := t.Store.List(sessionID)
	return Result("Todos created:\n" + renderList(all)), nil
}

type UpdateTodoTool struct{ Store TodoStore }

func (t *UpdateTodoTool) Name() agent.ToolName { return "update_todo" }
func (t *UpdateTodoTool) Description() string  { return "Update a todo's status by ID" }

func (t *UpdateTodoTool) Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"id": map[string]any{
				"type":        "number",
				"description": "Todo ID",
			},
			"status": map[string]any{
				"type":        "string",
				"description": "New status value",
				"enum":        []string{"pending", "in_progress", "done", "declined"},
			},
		},
		"required": []string{"id", "status"},
	}
}

func (t *UpdateTodoTool) Call(ctx context.Context, rawArgs agent.ToolArguments) ([]agent.ContentPart, error) {
	args, err := UnwrapArgs[struct {
		ID     int    `json:"id"`
		Status Status `json:"status"`
	}](rawArgs)
	if err != nil {
		return nil, err
	}

	sessionID := MustSessionID(ctx)

	if err := t.Store.Update(sessionID, args.ID, args.Status); err != nil {
		return nil, err
	}

	all := t.Store.List(sessionID)

	resulMessage := fmt.Sprintf("Todo #%d updated to **%s**:\n%s", args.ID, args.Status, renderList(all))
	return Result(resulMessage), nil
}

type ListTodoTool struct{ Store TodoStore }

func (t *ListTodoTool) Name() agent.ToolName { return "list_todo" }
func (t *ListTodoTool) Description() string {
	return "List all todos in the current session"
}

func (t *ListTodoTool) Schema() map[string]any {
	return map[string]any{
		"type":       "object",
		"properties": map[string]any{},
	}
}

func (t *ListTodoTool) Call(ctx context.Context, _ agent.ToolArguments) ([]agent.ContentPart, error) {
	sessionID := MustSessionID(ctx)

	items := t.Store.List(sessionID)
	return Result("**Todo list:**\n" + renderList(items)), nil
}
