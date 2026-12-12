package agent

import (
	"context"
	"time"
)

type ModelSettings map[string]any

type Modality string

const (
	TextModality  Modality = "text"
	ImageModality Modality = "image"
)

var _ error = ErrRetryable(nil)

type ErrRetryable interface {
	Retention() time.Duration
	Message() string
	Error() string
}

type Model interface {
	Settings() ModelSettings
	Complete(context.Context, []Tool, []Message) (*Completion, error)
	ContextLimit() int64
	SupportedModalities() []Modality
}

type ModelRegistry interface {
	Get(string) (Model, error)
}

type Completion struct {
	ToolCalls        []*ToolCall
	Content          string
	Done             bool
	InputTokens      int64
	CompletionTokens int64
}
