package tools

import (
	"ard/internal/agent"
	"ard/internal/todo"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const TODOToolServerName = "todo"

type TodoToolServer struct {
	*BuildInToolServer
}

func NewTodoToolServer(todoSvc *todo.Service) *TodoToolServer {
	return &TodoToolServer{
		BuildInToolServer: NewBuildInToolServer(
			&CreateTodoTool{todoSvc: todoSvc},
			&ListTodoTool{todoSvc: todoSvc},
			&UpdateTodoTool{todoSvc: todoSvc},
		),
	}
}

func (t *TodoToolServer) Instruction() string {
	return `## Todo managment:
When your task is too complex create a plan with todo list and follow it step by step
Use create_todo to plan steps before starting a multistep task.
Keep titles short and action-oriented.`
}

type CreateTodoTool struct{ todoSvc *todo.Service }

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

	if len(args.Titles) == 0 {
		return nil, agent.NewAgentMistakeError("Nothing to create. At least one title required")
	}

	if err := t.todoSvc.Add(sessionID, args.Titles...); err != nil {
		return nil, err
	}

	todoItems, err := t.todoSvc.List(sessionID)
	if err != nil {
		return nil, err
	}

	msg := "Todos created:\n" + representItemsList(todoItems)

	return Result(msg), nil
}

type UpdateTodoTool struct {
	todoSvc    *todo.Service
	statusEnum []string
}

func NewUpdateTodoTool(todoSvc *todo.Service) *UpdateTodoTool {
	return &UpdateTodoTool{
		todoSvc: todoSvc,
		statusEnum: []string{
			string(todo.Pending),
			string(todo.InProgress),
			string(todo.Done),
			string(todo.Declined),
		},
	}
}

func (t *UpdateTodoTool) Name() agent.ToolName { return "update_todo" }
func (t *UpdateTodoTool) Description() string  { return "Update a todo's status by ID" }

func (t *UpdateTodoTool) Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"ids": map[string]any{
				"type":        "array",
				"description": "Selected todos",
				"items":       map[string]any{"type": "integer"},
				"minItems":    1,
			},
			"status": map[string]any{
				"type":        "string",
				"description": "New status value for selected todos",
				"enum":        t.statusEnum,
			},
		},
		"required": []string{"ids", "status"},
	}
}

func (t *UpdateTodoTool) Call(ctx context.Context, rawArgs agent.ToolArguments) ([]agent.ContentPart, error) {
	args, err := UnwrapArgs[struct {
		IDs    []int       `json:"ids"`
		Status todo.Status `json:"status"`
	}](rawArgs)
	if err != nil {
		return nil, err
	}

	sessionID := MustSessionID(ctx)

	if len(args.IDs) == 0 {
		return nil, agent.NewAgentMistakeError("Nothing to change, at least one id required")
	}

	var sb strings.Builder
	for _, id := range args.IDs {
		if err := t.todoSvc.Update(sessionID, id, args.Status); err != nil {
			switch {
			case errors.Is(err, todo.ErrTodoItemNotExist):
				fmt.Fprintf(&sb, "Error on %d: %s\n", id, err.Error())
				continue
			case errors.Is(err, todo.ErrUnknownStatus):
				allowedStatuses := strings.Join(t.statusEnum, ", ")
				msg := fmt.Sprintf("Error: %s. Status must be one of %s\n", err.Error(), allowedStatuses)
				return nil, agent.NewAgentMistakeError(msg)
			default:
				return nil, err
			}
		}
		fmt.Fprintf(&sb, "Todo item %d updated to %s\n", id, args.Status)
	}

	todos, err := t.todoSvc.List(sessionID)
	if err != nil {
		return nil, err
	}

	fmt.Fprintf(&sb, "Todo list now:\n%s", representItemsList(todos))
	return Result(sb.String()), nil
}

type ListTodoTool struct{ todoSvc *todo.Service }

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

	items, err := t.todoSvc.List(sessionID)
	if err != nil {
		return nil, err
	}
	reprItems := representItemsList(items)
	msg := "Todo list:\n" + reprItems
	return Result(msg), nil
}

func representItemsList(items []todo.Item) string {
	if len(items) == 0 {
		return "No todos yet"
	}

	remainingTodos := []string{}
	var sb strings.Builder
	for _, item := range items {
		if item.Status == todo.InProgress || item.Status == todo.Pending {
			remainingTodos = append(remainingTodos, strconv.Itoa(item.ID))
		}
		fmt.Fprintf(&sb, "%s\n", representItem(item))
	}

	if len(remainingTodos) == 0 {
		fmt.Fprintf(&sb, "All todos closed!")
	} else {
		fmt.Fprintf(&sb, "Todos remaining: %s", strings.Join(remainingTodos, ", "))
	}

	return sb.String()
}

var statusBadge = map[todo.Status]string{ //nolint: gochecknoglobals // no need to create map via factory so it var
	todo.Pending:    "[ ]",
	todo.InProgress: "[>]",
	todo.Done:       "[x]",
	todo.Declined:   "[-]",
}

func representItem(i todo.Item) string {
	return fmt.Sprintf("%d. %s %s", i.ID, statusBadge[i.Status], i.Title)
}
