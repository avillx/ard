package hooks_test

import (
	"ard/internal/agent"
	"ard/internal/hooks"
	"context"
	"strings"
	"testing"
)

func TestContentSizeLimitHook_ResultDoesNotExceedLimit(t *testing.T) {
	const limit = 16
	hook := hooks.NewContentSizeLimitHook(limit)

	oversized := strings.Repeat("x", limit*4)
	postCall := &agent.PostToolCall{
		ToolResult: agent.NewToolResult("call-1", oversized),
	}

	result, err := hook.Apply(context.Background(), postCall)
	if err == nil {
		t.Fatal("expected error for oversized result")
	}

	size := 0
	for _, part := range result.Result {
		size += len(part.Text)
	}
	if size > limit {
		t.Fatalf("result size %d exceeds limit %d", size, limit)
	}
}
