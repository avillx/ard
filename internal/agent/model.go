package agent

import (
	"context"
	"time"
)

const (
	ContextLimitKey          = "context_limit"
	MaxTurnsKey              = "max_turns"
	DefaultModelContextLimit = 100_000
	DefaultModelTurnsLimit   = 100
)

type ModelSettings map[string]any

func (s ModelSettings) MaxTurns() int {
	if len(s) == 0 {
		return DefaultModelTurnsLimit
	}

	v, ok := s[MaxTurnsKey]
	if !ok {
		return DefaultModelTurnsLimit
	}

	maxTurns, ok := v.(int)
	if !ok {
		return DefaultModelTurnsLimit
	}

	if maxTurns <= 0 {
		return DefaultModelTurnsLimit
	}

	return maxTurns
}

func (s ModelSettings) ContextLimit() int64 {
	if len(s) == 0 {
		return DefaultModelContextLimit
	}

	contextLimitRaw, ok := s[ContextLimitKey]
	if !ok {
		return DefaultModelContextLimit
	}

	contextLimitInt64, ok := contextLimitRaw.(int64)
	if !ok {
		return DefaultModelContextLimit
	}

	if contextLimitInt64 <= 0 {
		return DefaultModelContextLimit
	}

	return contextLimitInt64
}

type Modality string

const (
	TextModality  Modality = "text"
	ImageModality Modality = "image"
)

type RetryableModelError interface {
	error

	Retention() time.Duration
	Message() string
}

type Model interface {
	Settings() ModelSettings
	Complete(context.Context, []Tool, []Message) (*Completion, error)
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
