package todo_test

import (
	"ard/internal/session"
	"ard/internal/todo"
	"errors"
	"testing"
)

func TestAdd(t *testing.T) {
	svc := todo.NewService(todo.NewInMemoryStore())
	sessID := session.ID("sess-1")

	err := svc.Add(sessID, "buy milk")
	if err != nil {
		t.Fatalf("add: %v", err)
	}

	items, err := svc.List(sessID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("want 1 item, got %d", len(items))
	}
	if items[0].Title != "buy milk" || items[0].Status != todo.Pending {
		t.Fatalf("unexpected item: %+v", items[0])
	}
}

func TestUpdate(t *testing.T) {
	svc := todo.NewService(todo.NewInMemoryStore())
	sessID := session.ID("sess-1")

	err := svc.Add(sessID, "buy milk")
	if err != nil {
		t.Fatalf("add: %v", err)
	}

	err = svc.Update(sessID, 0, todo.InProgress)
	if err != nil {
		t.Fatalf("update: %v", err)
	}

	items, err := svc.List(sessID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("want 1 item, got %d", len(items))
	}
	if items[0].Status != todo.InProgress {
		t.Fatalf("want status %q, got %q", todo.InProgress, items[0].Status)
	}
}

func TestUnresolvedTODOsList(t *testing.T) {
	svc := todo.NewService(todo.NewInMemoryStore())
	sessID := session.ID("sess-1")

	err := svc.Add(sessID, "one", "two", "three")
	if err != nil {
		t.Fatalf("add: %v", err)
	}

	if err := svc.Update(sessID, 0, todo.Done); err != nil {
		t.Fatalf("update done: %v", err)
	}
	if err := svc.Update(sessID, 1, todo.Declined); err != nil {
		t.Fatalf("update declined: %v", err)
	}

	unsolved, err := svc.UnresolvedTODOsList(sessID)
	if err != nil {
		t.Fatalf("unsolved list: %v", err)
	}
	if len(unsolved) != 1 {
		t.Fatalf("want 1 unsolved item, got %d", len(unsolved))
	}
	if unsolved[0].Title != "three" {
		t.Fatalf("unexpected item: %+v", unsolved[0])
	}
}

func TestUpdateUnknownStatus(t *testing.T) {
	svc := todo.NewService(todo.NewInMemoryStore())
	sessID := session.ID("sess-1")

	err := svc.Add(sessID, "buy milk")
	if err != nil {
		t.Fatalf("add: %v", err)
	}

	err = svc.Update(sessID, 0, todo.Status("unknown"))
	if !errors.Is(err, todo.ErrUnknownStatus) {
		t.Fatalf("want ErrUnknownStatus, got %v", err)
	}
}

func TestUpdateNotExist(t *testing.T) {
	svc := todo.NewService(todo.NewInMemoryStore())
	sessID := session.ID("sess-1")

	err := svc.Add(sessID, "buy milk")
	if err != nil {
		t.Fatalf("add: %v", err)
	}

	err = svc.Update(sessID, 42, todo.Done)
	if !errors.Is(err, todo.ErrTodoItemNotExist) {
		t.Fatalf("want ErrTodoItemNotExist, got %v", err)
	}
}
