package tools

import (
	"ard/internal/agent"
	"ard/internal/todo"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

const TODOToolServerName = "todo"

type TodoToolServer struct {
	*BuildInToolServer
}

func NewTodoToolServer(todoSvc *todo.Service, logger *slog.Logger) *TodoToolServer {
	return &TodoToolServer{
		BuildInToolServer: NewBuildInToolServer(
			NewCreateTodoTool(todoSvc, logger),
			NewListTodoTool(todoSvc, logger),
			NewUpdateTodoTool(todoSvc, logger),
		),
	}
}

func (t *TodoToolServer) Instruction() string {
	return `## Todo management:
When your task is too complex create a plan with todo list and follow it step by step
Use create_todo to plan steps before starting a multistep task.
Keep titles short and action-oriented.`
}

var _ rawTool[CreateTodoToolArgs] = (*CreateTodoTool)(nil)

type CreateTodoTool struct{ todoSvc *todo.Service }

func NewCreateTodoTool(todoSvc *todo.Service, logger *slog.Logger) *typedTool[CreateTodoToolArgs] {
	return NewTypedTool(&CreateTodoTool{todoSvc: todoSvc}, logger)
}

func (t *CreateTodoTool) Name() agent.ToolName { return "todo_create" }
func (t *CreateTodoTool) Description() string  { return "Create one or more todos" }

type CreateTodoToolArgs struct {
	Titles []string `json:"titles" jsonschema:"Todo titles to create"`
}

func (t *CreateTodoTool) CallWith(ctx context.Context, args CreateTodoToolArgs) ([]agent.ContentPart, error) {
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

	msg := "Todos created:\n" + todo.RepresentItemsList(todoItems)

	return Result(msg), nil
}

var _ rawTool[UpdateTodoToolArgs] = (*UpdateTodoTool)(nil)

type UpdateTodoTool struct {
	todoSvc     *todo.Service
	statusEnum  []string
	typeSchemas map[reflect.Type]*jsonschema.Schema
}

func NewUpdateTodoTool(todoSvc *todo.Service, logger *slog.Logger) *typedTool[UpdateTodoToolArgs] {
	statusEnum := []string{
		string(todo.Pending),
		string(todo.InProgress),
		string(todo.Done),
		string(todo.Declined),
	}

	statuses := make([]any, 0, len(statusEnum))
	for _, status := range statusEnum {
		statuses = append(statuses, status)
	}

	return NewTypedTool(&UpdateTodoTool{
		todoSvc:    todoSvc,
		statusEnum: statusEnum,
		typeSchemas: map[reflect.Type]*jsonschema.Schema{
			reflect.TypeFor[todo.Status](): {
				Type: "string",
				Enum: statuses,
			},
		},
	}, logger)
}

func (t *UpdateTodoTool) Name() agent.ToolName { return "todo_update" }
func (t *UpdateTodoTool) Description() string  { return "Update a todo's status by ID" }

func (t *UpdateTodoTool) TypesSchemas() map[reflect.Type]*jsonschema.Schema {
	return t.typeSchemas
}

type UpdateTodoToolArgs struct {
	IDs    []int       `json:"ids"    jsonschema:"Selected todos"`
	Status todo.Status `json:"status" jsonschema:"New status value for selected todos"`
}

func (t *UpdateTodoTool) CallWith(ctx context.Context, args UpdateTodoToolArgs) ([]agent.ContentPart, error) {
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

	fmt.Fprintf(&sb, "Todo list now:\n%s", todo.RepresentItemsList(todos))
	return Result(sb.String()), nil
}

var _ rawTool[ListTodoToolArgs] = (*ListTodoTool)(nil)

type ListTodoTool struct{ todoSvc *todo.Service }

func NewListTodoTool(todoSvc *todo.Service, logger *slog.Logger) *typedTool[ListTodoToolArgs] {
	return NewTypedTool(&ListTodoTool{todoSvc: todoSvc}, logger)
}

func (t *ListTodoTool) Name() agent.ToolName { return "todo_list" }
func (t *ListTodoTool) Description() string {
	return "List all todos in the current session"
}

type ListTodoToolArgs struct{}

func (t *ListTodoTool) CallWith(ctx context.Context, _ ListTodoToolArgs) ([]agent.ContentPart, error) {
	sessionID := MustSessionID(ctx)

	items, err := t.todoSvc.List(sessionID)
	if err != nil {
		return nil, err
	}
	reprItems := todo.RepresentItemsList(items)
	msg := "Todo list:\n" + reprItems
	return Result(msg), nil
}
