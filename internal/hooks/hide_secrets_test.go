package hooks_test

import (
	"ard/internal/agent"
	"ard/internal/hooks"
	"context"
	"strings"
	"testing"
)

type mockReplacer struct {
	secret string
}

func (m *mockReplacer) Replace(text string) string {
	return strings.ReplaceAll(text, m.secret, "[REDACTED]")
}

func TestNeverReadSecretsHook_HidesSecretFromToolResult(t *testing.T) {
	const secret = "read-tool-result-secret"
	hook := hooks.NewNeverReadSecretsHook(&mockReplacer{secret: secret})

	postCall := &agent.PostToolCall{
		ToolResult: agent.NewToolResult("call-1", "file contains "+secret),
	}

	result, err := hook.Apply(context.Background(), postCall)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, part := range result.Result {
		if strings.Contains(part.Text, secret) {
			t.Fatalf("tool result still contains secret: %q", part.Text)
		}
	}
}

func TestNeverToolCallSecretsHook_HidesSecretFromArguments(t *testing.T) {
	const secret = "tool-call-arguments-secret"
	hook := hooks.NewNeverToolCallSecretsHook(&mockReplacer{secret: secret})

	preCall := &agent.PreToolCall{
		ToolName:  "shell",
		Arguments: agent.ToolArguments("run --token=" + secret),
	}

	result, err := hook.Apply(context.Background(), preCall)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Contains(string(result.Arguments), secret) {
		t.Fatalf("tool call arguments still contain secret: %q", string(result.Arguments))
	}
}

func TestNeverTypeSecretsHook_HidesSecretFromCompletionContent(t *testing.T) {
	const secret = "typed-completion-secret"
	hook := hooks.NewNeverTypeSecretsHook(&mockReplacer{secret: secret})

	completion := &agent.Completion{Content: "the key is " + secret}

	result, err := hook.Apply(context.Background(), completion)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Contains(result.Content, secret) {
		t.Fatalf("completion content still contains secret: %q", result.Content)
	}
}
