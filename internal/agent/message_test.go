package agent_test

import (
	"ard/internal/agent"
	"encoding/base64"
	"errors"
	"fmt"
	"testing"
)

type unknownMessage struct{}

func (unknownMessage) Role() agent.Role               { return "unknown" }
func (unknownMessage) Content() []agent.ContentPart   { return nil }
func (unknownMessage) SetContent([]agent.ContentPart) {}
func (unknownMessage) String() string                 { return "unknown" }

func TestCollapseMatched(t *testing.T) {
	tests := []struct {
		name             string
		messages         []agent.Message
		wantLen          int
		wantContentParts int
	}{
		{
			name: "collapses consecutive user messages",
			messages: []agent.Message{
				agent.NewUserMessage("first"),
				agent.NewUserMessage("second"),
				agent.NewUserMessage("third"),
			},
			wantLen:          1,
			wantContentParts: 3,
		},
		{
			name: "keeps messages with different roles apart",
			messages: []agent.Message{
				agent.NewUserMessage("hello"),
				agent.NewAgentMessage("hi", nil),
			},
			wantLen:          2,
			wantContentParts: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := agent.CollapseMatched(tt.messages)

			if len(got) != tt.wantLen {
				t.Fatalf("expected %d messages, got %d", tt.wantLen, len(got))
			}
			if len(got[0].Content()) != tt.wantContentParts {
				t.Fatalf("expected %d content parts in first message, got %d",
					tt.wantContentParts, len(got[0].Content()))
			}
		})
	}
}

func TestMergeMatchedPair(t *testing.T) {
	toolResult := &agent.ToolResult{ID: "call-1", Result: agent.NewContent("done")}

	tests := []struct {
		name    string
		a       agent.Message
		b       agent.Message
		wantErr error
	}{
		{
			name: "merges content parts of same type",
			a:    agent.NewUserMessage("first"),
			b:    agent.NewUserMessage("second"),
		},
		{
			name:    "refuses to merge tool results",
			a:       agent.NewToolResultMessage(toolResult),
			b:       agent.NewToolResultMessage(toolResult),
			wantErr: agent.ErrCannotMergeToolResult,
		},
		{
			name:    "refuses to merge different types",
			a:       agent.NewUserMessage("first"),
			b:       agent.NewAgentMessage("second", nil),
			wantErr: agent.ErrDifferentTypes,
		},
		{
			name:    "refuses unknown message type",
			a:       unknownMessage{},
			b:       unknownMessage{},
			wantErr: agent.ErrUnknownMessageRole,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			merged, err := agent.MergeMatchedPair(tt.a, tt.b)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected error %v, got %v", tt.wantErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			wantParts := len(tt.a.Content()) + len(tt.b.Content())
			if len(merged.Content()) != wantParts {
				t.Fatalf("expected %d content parts, got %d", wantParts, len(merged.Content()))
			}
		})
	}
}

func TestRoleSafePushback(t *testing.T) {
	newHistory := func() []agent.Message {
		return []agent.Message{
			agent.NewUserMessage("first"),
			agent.NewAgentMessage("second", nil),
			agent.NewUserMessage("third"),
		}
	}

	tests := []struct {
		name             string
		newFirstMessage  agent.Message
		wantLen          int
		wantFirstContent int
	}{
		{
			name:             "prepends message with different role",
			newFirstMessage:  agent.NewSystemMessage("system"),
			wantLen:          4,
			wantFirstContent: 1,
		},
		{
			name:             "grows first message content on same role",
			newFirstMessage:  agent.NewUserMessage("new"),
			wantLen:          3,
			wantFirstContent: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := agent.RoleSafePushback(newHistory(), tt.newFirstMessage)

			if len(got) != tt.wantLen {
				t.Fatalf("expected %d messages, got %d", tt.wantLen, len(got))
			}
			if len(got[0].Content()) != tt.wantFirstContent {
				t.Fatalf("expected %d content parts in first message, got %d",
					tt.wantFirstContent, len(got[0].Content()))
			}
		})
	}
}

func TestNewImageContent(t *testing.T) {
	data := []byte{0x01, 0x02, 0x03}

	tests := []struct {
		name     string
		mimeType agent.AllowedMIME
		wantErr  error
	}{
		{
			name:     "builds data url for allowed mime",
			mimeType: agent.Png,
		},
		{
			name:     "rejects unsupported mime",
			mimeType: "image/gif",
			wantErr:  agent.ErrBadMIMEType,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			part, err := agent.NewImageContent(tt.mimeType, data)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected error %v, got %v", tt.wantErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			want := fmt.Sprintf("data:%s;base64,%s", tt.mimeType, base64.StdEncoding.EncodeToString(data))
			if part.ImageURL != want {
				t.Fatalf("expected image url %q, got %q", want, part.ImageURL)
			}
		})
	}
}
