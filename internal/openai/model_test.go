package openai_test

import (
	"ard/internal/agent"
	"ard/internal/openai"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	sdk "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared/constant"
)

const (
	statusConnectionTimedOut = 522
	statusTimeoutOccurred    = 524
)

func newTestModel(t *testing.T, baseURL string) *openai.ChatCompletionModel {
	t.Helper()

	client := sdk.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey("test-key"),
		option.WithMaxRetries(0),
	)

	settings, err := openai.NewChatCompletionModelSettings(agent.ModelSettings{"model": "gpt-test"})
	if err != nil {
		t.Fatalf("NewChatCompletionModelSettings() error = %v", err)
	}

	return openai.NewChatCompletionModel(&client, settings)
}

func TestChatCompletionModel_Complete_WrapsRetryableStatusCodes(t *testing.T) {
	tests := []struct {
		statusCode    int
		name          string
		wantRetryable bool
	}{
		{http.StatusRequestTimeout, "request timeout", true},
		{http.StatusTooEarly, "too early", true},
		{http.StatusInternalServerError, "internal server error", true},
		{http.StatusBadGateway, "bad gateway", true},
		{http.StatusServiceUnavailable, "service unavailable", true},
		{http.StatusGatewayTimeout, "gateway timeout", true},
		{http.StatusInsufficientStorage, "insufficient storage", true},
		{http.StatusTooManyRequests, "too many requests", true},
		{statusConnectionTimedOut, "connection timed out", true},
		{statusTimeoutOccurred, "a timeout occurred", true},
		{http.StatusBadRequest, "bad request", false},
		{http.StatusUnauthorized, "unauthorized", false},
		{http.StatusNotFound, "not found", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.statusCode)
				fmt.Fprintf(w, `{"error":{"message":"%s","type":"server_error","param":null,"code":null}}`, tc.name)
			}))
			defer server.Close()

			m := newTestModel(t, server.URL)

			_, err := m.Complete(context.Background(), nil, []agent.Message{agent.NewUserMessage("hello")})
			if err == nil {
				t.Fatal("Complete() error = nil, want an error")
			}

			var retryable *openai.RetryableError
			if tc.wantRetryable {
				if !errors.As(err, &retryable) {
					t.Fatalf("Complete() error = %v, want *openai.RetryableError", err)
				}
				if !strings.Contains(retryable.Message(), tc.name) {
					t.Fatalf("RetryableError.Message() = %q, want it to contain %q", retryable.Message(), tc.name)
				}
			} else {
				if errors.As(err, &retryable) {
					t.Fatalf("Complete() error = %v, want a non-retryable error", err)
				}
			}
		})
	}
}

const (
	fixtureResponseText = "fixture completion text"
	fixtureToolCallID   = "call_fixture_0001"
	fixtureToolCallName = "fixture_tool"
	fixtureToolCallArgs = `{"query":"fixture"}`
	fixtureFinishReason = "stop"
	fixtureModelName    = "gpt-fixture"
)

func fixtureChatCompletion() sdk.ChatCompletion {
	return sdk.ChatCompletion{
		ID:      "chatcmpl-fixture",
		Object:  constant.ChatCompletion("").Default(),
		Created: 1700000000,
		Model:   fixtureModelName,
		Choices: []sdk.ChatCompletionChoice{
			{
				Index:        0,
				FinishReason: fixtureFinishReason,
				Message: sdk.ChatCompletionMessage{
					Role:    constant.Assistant("").Default(),
					Content: fixtureResponseText,
					ToolCalls: []sdk.ChatCompletionMessageToolCallUnion{
						{
							ID:   fixtureToolCallID,
							Type: "function",
							Function: sdk.ChatCompletionMessageFunctionToolCallFunction{
								Name:      fixtureToolCallName,
								Arguments: fixtureToolCallArgs,
							},
						},
					},
				},
			},
		},
		Usage: sdk.CompletionUsage{
			PromptTokens:     11,
			CompletionTokens: 22,
			TotalTokens:      33,
		},
	}
}

func TestChatCompletionModel_Complete_ReturnsFixtureCompletion(t *testing.T) {
	body, err := json.Marshal(fixtureChatCompletion())
	if err != nil {
		t.Fatalf("marshal fixture completion: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write(body); err != nil {
			return
		}
	}))
	defer server.Close()

	m := newTestModel(t, server.URL)

	completion, err := m.Complete(context.Background(), nil, []agent.Message{agent.NewUserMessage("hello")})
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}

	if completion.Content != fixtureResponseText {
		t.Fatalf("Completion.Content = %q, want %q", completion.Content, fixtureResponseText)
	}

	if len(completion.ToolCalls) != 1 {
		t.Fatalf("len(Completion.ToolCalls) = %d, want 1", len(completion.ToolCalls))
	}

	toolCall := completion.ToolCalls[0]
	if toolCall.ID != fixtureToolCallID {
		t.Fatalf("ToolCall.ID = %q, want %q", toolCall.ID, fixtureToolCallID)
	}
	if toolCall.ToolName != agent.ToolName(fixtureToolCallName) {
		t.Fatalf("ToolCall.ToolName = %q, want %q", toolCall.ToolName, fixtureToolCallName)
	}
	if string(toolCall.Arguments) != fixtureToolCallArgs {
		t.Fatalf("ToolCall.Arguments = %q, want %q", string(toolCall.Arguments), fixtureToolCallArgs)
	}
}

func TestExcludeUnsupportedModalities_IsIdempotent(t *testing.T) {
	const unsupportedLabel = " image modality unsupported by model"

	tests := []struct {
		name       string
		modalities []agent.Modality
		content    []agent.ContentPart
		want       []agent.ContentPart
	}{
		{
			name:       "image part is stripped and labeled",
			modalities: []agent.Modality{agent.TextModality},
			content:    []agent.ContentPart{{Text: "look at this", ImageURL: "data:image/png;base64,AAA"}},
			want:       []agent.ContentPart{{Text: "look at this" + unsupportedLabel}},
		},
		{
			name:       "image without text keeps only the label",
			modalities: []agent.Modality{agent.TextModality},
			content:    []agent.ContentPart{{ImageURL: "data:image/png;base64,BBB"}},
			want:       []agent.ContentPart{{Text: unsupportedLabel}},
		},
		{
			name:       "text only message is untouched",
			modalities: []agent.Modality{agent.TextModality},
			content:    []agent.ContentPart{{Text: "plain text"}},
			want:       []agent.ContentPart{{Text: "plain text"}},
		},
		{
			name:       "mixed parts strip only the image",
			modalities: []agent.Modality{agent.TextModality},
			content: []agent.ContentPart{
				{Text: "first"},
				{Text: "second", ImageURL: "data:image/jpeg;base64,CCC"},
			},
			want: []agent.ContentPart{
				{Text: "first"},
				{Text: "second" + unsupportedLabel},
			},
		},
		{
			name:       "supported image modality is kept",
			modalities: []agent.Modality{agent.TextModality, agent.ImageModality},
			content:    []agent.ContentPart{{Text: "keep me", ImageURL: "data:image/webp;base64,DDD"}},
			want:       []agent.ContentPart{{Text: "keep me", ImageURL: "data:image/webp;base64,DDD"}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			msgs := []agent.Message{agent.NewUserMessage(tc.content)}

			firstRun := openai.ExcludeUnsupportedModalities(msgs, tc.modalities)
			partsAfterFirst := firstRun[0].Content()

			if !reflect.DeepEqual(partsAfterFirst, tc.want) {
				t.Fatalf("parts after first run = %#v, want %#v", partsAfterFirst, tc.want)
			}

			secondRun := openai.ExcludeUnsupportedModalities(firstRun, tc.modalities)
			partsAfterSecond := secondRun[0].Content()

			if !reflect.DeepEqual(partsAfterSecond, partsAfterFirst) {
				t.Fatalf(
					"parts after second run = %#v, want the same as after the first run %#v",
					partsAfterSecond,
					partsAfterFirst,
				)
			}

			for i, part := range partsAfterFirst {
				if (part.ImageURL == "") != (tc.want[i].ImageURL == "") {
					t.Fatalf("part %d ImageURL = %q, want emptiness matching %q", i, part.ImageURL, tc.want[i].ImageURL)
				}
				if !strings.Contains(part.Text, tc.content[i].Text) {
					t.Fatalf(
						"part %d Text = %q, want it to contain the original message %q",
						i,
						part.Text,
						tc.content[i].Text,
					)
				}
			}
		})
	}
}
