package mcp

import (
	"ard/internal/agent"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type mockFileSink struct{}

func (mockFileSink) SaveFile(name string, data []byte) (string, error) {
	return "tmp/" + name, nil
}

func connectTestSession(t *testing.T, name string, handler mcpsdk.ToolHandler) *mcpsdk.ClientSession {
	t.Helper()

	ctx := context.Background()
	serverTransport, clientTransport := mcpsdk.NewInMemoryTransports()

	server := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "test-server", Version: "1.0.0"}, nil)
	server.AddTool(&mcpsdk.Tool{
		Name:        name,
		InputSchema: map[string]any{"type": "object"},
	}, handler)

	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("connect server: %v", err)
	}
	t.Cleanup(func() { serverSession.Close() })

	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("connect client: %v", err)
	}
	t.Cleanup(func() { clientSession.Close() })

	return clientSession
}

func newResultHandler(result *mcpsdk.CallToolResult) mcpsdk.ToolHandler {
	return func(context.Context, *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
		return result, nil
	}
}

func callTestTool(t *testing.T, session *mcpsdk.ClientSession, name string) []agent.ContentPart {
	t.Helper()

	tool := NewMCPTool(mockFileSink{}, &mcpsdk.Tool{Name: name}, session)
	content, err := tool.Call(context.Background(), agent.ToolArguments(`{}`))
	if err != nil {
		t.Fatalf("Call() error = %v", err)
	}
	return content
}

func TestMCPToolCallContent(t *testing.T) {
	errorResult := &mcpsdk.CallToolResult{
		Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "boom"}},
	}
	errorResult.SetError(errors.New("tool failed"))

	tests := []struct {
		name   string
		result *mcpsdk.CallToolResult
		want   []agent.ContentPart
	}{
		{
			name:   "empty",
			result: &mcpsdk.CallToolResult{},
			want:   []agent.ContentPart{},
		},
		{
			name: "text",
			result: &mcpsdk.CallToolResult{
				Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "hello"}},
			},
			want: []agent.ContentPart{{Text: "hello"}},
		},
		{
			name: "multiple text",
			result: &mcpsdk.CallToolResult{
				Content: []mcpsdk.Content{
					&mcpsdk.TextContent{Text: "first"},
					&mcpsdk.TextContent{Text: "second"},
				},
			},
			want: []agent.ContentPart{{Text: "first"}, {Text: "second"}},
		},
		{
			name:   "error result",
			result: errorResult,
			want:   []agent.ContentPart{{Text: "boom"}},
		},
		{
			name: "null embedded resource",
			result: &mcpsdk.CallToolResult{
				Content: []mcpsdk.Content{&mcpsdk.EmbeddedResource{}},
			},
			want: []agent.ContentPart{{Text: NullResource}},
		},
		{
			name: "embedded resource text",
			result: &mcpsdk.CallToolResult{
				Content: []mcpsdk.Content{&mcpsdk.EmbeddedResource{Resource: &mcpsdk.ResourceContents{
					URI:  FileURIPrefix + "report.txt",
					Text: "report body",
				}}},
			},
			want: []agent.ContentPart{{Text: "report body"}},
		},
		{
			name: "embedded resource blob",
			result: &mcpsdk.CallToolResult{
				Content: []mcpsdk.Content{&mcpsdk.EmbeddedResource{Resource: &mcpsdk.ResourceContents{
					URI:  FileURIPrefix + "data.bin",
					Text: "data body",
					Blob: []byte("blob"),
				}}},
			},
			want: []agent.ContentPart{{Text: "data body"}, {Text: "File saved to: tmp/data.bin"}},
		},
		{
			name: "audio",
			result: &mcpsdk.CallToolResult{
				Content: []mcpsdk.Content{&mcpsdk.AudioContent{
					Data:     []byte("audio"),
					MIMEType: "audio/wav",
				}},
			},
			want: []agent.ContentPart{{Text: AudioIsNotSupported}},
		},
		{
			name: "unsupported image",
			result: &mcpsdk.CallToolResult{
				Content: []mcpsdk.Content{&mcpsdk.ImageContent{
					Data:     []byte("x"),
					MIMEType: "application/octet-stream",
				}},
			},
			want: []agent.ContentPart{
				{Text: fmt.Sprintf("bad content: application/octet-stream: %v", agent.ErrBadMIMEType)},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			session := connectTestSession(t, "tool", newResultHandler(tt.result))

			got := callTestTool(t, session, "tool")

			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Call() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMCPToolCallImage(t *testing.T) {
	session := connectTestSession(t, "tool", newResultHandler(&mcpsdk.CallToolResult{
		Content: []mcpsdk.Content{&mcpsdk.ImageContent{
			Data:     []byte("png-data"),
			MIMEType: string(agent.Png),
		}},
	}))

	got := callTestTool(t, session, "tool")

	if len(got) != 1 {
		t.Fatalf("expected 1 content part, got %d", len(got))
	}
	if got[0].Text != "" {
		t.Fatalf("expected empty text, got %q", got[0].Text)
	}
	if got[0].ImageURL == "" {
		t.Fatal("expected non-empty image url")
	}
}

func TestMCPToolCallResourceLink(t *testing.T) {
	session := connectTestSession(t, "tool", newResultHandler(&mcpsdk.CallToolResult{
		Content: []mcpsdk.Content{&mcpsdk.ResourceLink{
			URI:  "file:///link.txt",
			Name: "link.txt",
		}},
	}))

	got := callTestTool(t, session, "tool")

	if len(got) != 1 {
		t.Fatalf("expected 1 content part, got %d", len(got))
	}
	if !strings.Contains(got[0].Text, "file:///link.txt") {
		t.Fatalf("expected link uri in text, got %q", got[0].Text)
	}
	if !strings.Contains(got[0].Text, "link.txt") {
		t.Fatalf("expected link name in text, got %q", got[0].Text)
	}
}

func TestMCPToolCallServerError(t *testing.T) {
	session := connectTestSession(
		t,
		"tool",
		func(context.Context, *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
			return nil, errors.New("tool failed")
		},
	)

	tool := NewMCPTool(mockFileSink{}, &mcpsdk.Tool{Name: "tool"}, session)
	_, err := tool.Call(context.Background(), agent.ToolArguments(`{}`))
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "tool failed") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMCPToolCallBadArguments(t *testing.T) {
	session := connectTestSession(t, "tool", newResultHandler(&mcpsdk.CallToolResult{}))

	tool := NewMCPTool(mockFileSink{}, &mcpsdk.Tool{Name: "tool"}, session)
	_, err := tool.Call(context.Background(), agent.ToolArguments(`not json`))
	if err == nil {
		t.Fatal("expected error")
	}
}
