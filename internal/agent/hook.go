package agent

import (
	"context"
)

type (
	CompletionHook Hook[*Completion]
	ToolCallHook   Hook[*PreToolCall]
	ToolResultHook Hook[*PostToolCall]
)

type Hook[T any] interface {
	Apply(context.Context, T) (T, error)
}

type PreToolCall struct {
	ToolName  ToolName
	Arguments ToolArguments
}

type PostToolCall struct {
	*ToolCall
	*ToolResult
}

func ApplyHooks[T any](ctx context.Context, hooks []any, event T) (T, error) {
	for _, h := range hooks {
		typedHook, ok := h.(Hook[T])
		if !ok {
			continue
		}

		newEvent, err := typedHook.Apply(ctx, event)
		if err != nil {
			return newEvent, err
		}
		event = newEvent
	}

	return event, nil
}
