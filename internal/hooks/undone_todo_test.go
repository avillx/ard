package hooks_test

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/hooks"
	"ard/internal/session"
	"ard/internal/todo"
	"context"
	"testing"
)

func TestUndoneTodoHook(t *testing.T) {
	sessID := session.ID("sess-1")
	ctx := chat.WithSessionID(context.Background(), sessID)

	tests := []struct {
		name      string
		todos     []todo.Item
		wantError bool
	}{
		{
			name:      "in progress todo causes error",
			todos:     []todo.Item{{ID: 0, Title: "buy milk", Status: todo.InProgress}},
			wantError: true,
		},
		{
			name:      "pending todo causes error",
			todos:     []todo.Item{{ID: 0, Title: "buy milk", Status: todo.Pending}},
			wantError: true,
		},
		{
			name: "all todos done causes no error",
			todos: []todo.Item{
				{ID: 0, Title: "buy milk", Status: todo.Done},
				{ID: 1, Title: "walk dog", Status: todo.Done},
			},
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := todo.NewInMemoryStore()
			if err := repo.Save(sessID, tt.todos); err != nil {
				t.Fatalf("save todos: %v", err)
			}

			hook := hooks.NewUndoneTodoHook(todo.NewService(repo))
			completion := &agent.Completion{Done: true}

			_, err := hook.Apply(ctx, completion)
			if tt.wantError && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tt.wantError && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
