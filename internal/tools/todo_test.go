package tools_test

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/session"
	"ard/internal/todo"
	"ard/internal/tools"
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
)

func todoTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func todoTestService() *todo.Service {
	return todo.NewService(todo.NewInMemoryStore())
}

func todoTestCtx(sessID session.ID) context.Context {
	return chat.WithSessionID(context.Background(), sessID)
}

func assertMistake(t *testing.T, err error) {
	t.Helper()

	if _, ok := errors.AsType[*agent.AgentMistakeError](err); !ok {
		t.Fatalf("expected *agent.AgentMistakeError, got %T: %v", err, err)
	}
}

func todoItem(t *testing.T, svc *todo.Service, sessID session.ID, id int) todo.Item {
	t.Helper()

	items, err := svc.List(sessID)
	if err != nil {
		t.Fatalf("list todos: %v", err)
	}
	for _, item := range items {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("todo %d not found", id)
	return todo.Item{}
}

func assertSessionTodos(t *testing.T, svc *todo.Service, sessID session.ID, wantTitles ...string) {
	t.Helper()

	items, err := svc.List(sessID)
	if err != nil {
		t.Fatalf("list todos: %v", err)
	}
	if len(items) != len(wantTitles) {
		t.Fatalf("session %s: want %d todos, got %d", sessID, len(wantTitles), len(items))
	}
	for i, item := range items {
		if item.Title != wantTitles[i] {
			t.Errorf("session %s todo %d: want title %q, got %q", sessID, i, wantTitles[i], item.Title)
		}
	}
}

func TestCreateTodoTool_EmptyTitles(t *testing.T) {
	svc := todoTestService()
	tool := tools.NewCreateTodoTool(svc, todoTestLogger())

	_, err := tool.CallWith(todoTestCtx(session.ID("sess-create-empty")), tools.CreateTodoToolArgs{
		Titles: []string{},
	})

	assertMistake(t, err)
}

func TestCreateTodoTool_CreatesTodos(t *testing.T) {
	svc := todoTestService()
	tool := tools.NewCreateTodoTool(svc, todoTestLogger())
	sessID := session.ID("sess-create")

	_, err := tool.CallWith(todoTestCtx(sessID), tools.CreateTodoToolArgs{
		Titles: []string{"buy milk", "walk dog"},
	})
	if err != nil {
		t.Fatalf("create todos: %v", err)
	}

	items, err := svc.List(sessID)
	if err != nil {
		t.Fatalf("list todos: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("want 2 items, got %d", len(items))
	}
}

func TestUpdateTodoTool_EmptyIDs(t *testing.T) {
	svc := todoTestService()
	tool := tools.NewUpdateTodoTool(svc, todoTestLogger())

	_, err := tool.CallWith(todoTestCtx(session.ID("sess-update-empty")), tools.UpdateTodoToolArgs{
		IDs:    []int{},
		Status: todo.Done,
	})

	assertMistake(t, err)
}

func TestUpdateTodoTool_ContinuesAfterNonexistentID(t *testing.T) {
	svc := todoTestService()
	create := tools.NewCreateTodoTool(svc, todoTestLogger())
	update := tools.NewUpdateTodoTool(svc, todoTestLogger())
	sessID := session.ID("sess-update-continue")

	_, err := create.CallWith(todoTestCtx(sessID), tools.CreateTodoToolArgs{
		Titles: []string{"first", "second"},
	})
	if err != nil {
		t.Fatalf("create todos: %v", err)
	}

	_, err = update.CallWith(todoTestCtx(sessID), tools.UpdateTodoToolArgs{
		IDs:    []int{99, 0},
		Status: todo.Done,
	})
	if err != nil {
		t.Fatalf("update must continue past nonexistent id, got error: %v", err)
	}

	if item := todoItem(t, svc, sessID, 0); item.Status != todo.Done {
		t.Errorf("todo 0 not updated, got status %q", item.Status)
	}
	if item := todoItem(t, svc, sessID, 1); item.Status != todo.Pending {
		t.Errorf("todo 1 changed unexpectedly, got status %q", item.Status)
	}
}

func TestUpdateTodoTool_UnknownStatus(t *testing.T) {
	svc := todoTestService()
	create := tools.NewCreateTodoTool(svc, todoTestLogger())
	update := tools.NewUpdateTodoTool(svc, todoTestLogger())
	sessID := session.ID("sess-update-bad-status")

	_, err := create.CallWith(todoTestCtx(sessID), tools.CreateTodoToolArgs{
		Titles: []string{"only"},
	})
	if err != nil {
		t.Fatalf("create todos: %v", err)
	}

	_, err = update.CallWith(todoTestCtx(sessID), tools.UpdateTodoToolArgs{
		IDs:    []int{0},
		Status: todo.Status("bogus"),
	})

	assertMistake(t, err)

	if item := todoItem(t, svc, sessID, 0); item.Status != todo.Pending {
		t.Errorf("todo status changed on unknown status error, got %q", item.Status)
	}
}

func TestUpdateTodoTool_SuccessUpdatesStatus(t *testing.T) {
	svc := todoTestService()
	create := tools.NewCreateTodoTool(svc, todoTestLogger())
	update := tools.NewUpdateTodoTool(svc, todoTestLogger())
	sessID := session.ID("sess-update-success")

	_, err := create.CallWith(todoTestCtx(sessID), tools.CreateTodoToolArgs{
		Titles: []string{"first", "second"},
	})
	if err != nil {
		t.Fatalf("create todos: %v", err)
	}

	_, err = update.CallWith(todoTestCtx(sessID), tools.UpdateTodoToolArgs{
		IDs:    []int{0},
		Status: todo.InProgress,
	})
	if err != nil {
		t.Fatalf("update todo: %v", err)
	}

	if item := todoItem(t, svc, sessID, 0); item.Status != todo.InProgress {
		t.Errorf("todo 0 not updated, got status %q", item.Status)
	}
	if item := todoItem(t, svc, sessID, 1); item.Status != todo.Pending {
		t.Errorf("todo 1 changed unexpectedly, got status %q", item.Status)
	}
}

func TestListTodoTool_ScopedToSession(t *testing.T) {
	svc := todoTestService()
	create := tools.NewCreateTodoTool(svc, todoTestLogger())
	list := tools.NewListTodoTool(svc, todoTestLogger())
	sessA := session.ID("sess-A")
	sessB := session.ID("sess-B")

	if _, err := create.CallWith(todoTestCtx(sessA), tools.CreateTodoToolArgs{
		Titles: []string{"task from A"},
	}); err != nil {
		t.Fatalf("create todos in session A: %v", err)
	}
	if _, err := list.CallWith(todoTestCtx(sessB), tools.ListTodoToolArgs{}); err != nil {
		t.Fatalf("list session B: %v", err)
	}

	assertSessionTodos(t, svc, sessA, "task from A")
	assertSessionTodos(t, svc, sessB)

	if _, err := create.CallWith(todoTestCtx(sessB), tools.CreateTodoToolArgs{
		Titles: []string{"task from B"},
	}); err != nil {
		t.Fatalf("create todos in session B: %v", err)
	}
	if _, err := list.CallWith(todoTestCtx(sessB), tools.ListTodoToolArgs{}); err != nil {
		t.Fatalf("list session B again: %v", err)
	}

	assertSessionTodos(t, svc, sessB, "task from B")
	assertSessionTodos(t, svc, sessA, "task from A")
}
