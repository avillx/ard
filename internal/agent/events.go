package agent

import (
	"time"
)

type Event any

// base event.
type baseEvent struct {
	Timestamp time.Time `json:"timestamp"`
}

func newBaseEvent() baseEvent {
	return baseEvent{
		Timestamp: time.Now(),
	}
}

type CompactionEvent struct {
	baseEvent

	compactedContext []Message
	summary          string
}

func NewCompactionEvent(summary string, compactedContext []Message) *CompactionEvent {
	return &CompactionEvent{
		baseEvent:        newBaseEvent(),
		summary:          summary,
		compactedContext: compactedContext,
	}
}

func (ev *CompactionEvent) Summary() string {
	return ev.summary
}

func (ev *CompactionEvent) CompactedContext() []Message {
	return ev.compactedContext
}

type CompleteEvent struct {
	baseEvent

	completion *Completion
}

func NewCompleteEvent(completion *Completion) *CompleteEvent {
	return &CompleteEvent{
		baseEvent:  newBaseEvent(),
		completion: completion,
	}
}

func (e *CompleteEvent) Complete() *Completion {
	return e.completion
}

type ToolResultEvent struct {
	baseEvent

	call   *ToolCall
	result *ToolResult
}

func NewToolCallResultEvent(call *ToolCall, result *ToolResult) *ToolResultEvent {
	return &ToolResultEvent{
		baseEvent: newBaseEvent(),
		result:    result,
		call:      call,
	}
}

func (e *ToolResultEvent) Call() *ToolCall {
	return e.call
}

func (e *ToolResultEvent) Result() *ToolResult {
	return e.result
}

type ToolCallErrEvent struct {
	baseEvent

	toolName ToolName
	toolArgs ToolArguments
	err      error
}

func NewErrToolCallEvent(toolName ToolName, args ToolArguments, err error) *ToolCallErrEvent {
	return &ToolCallErrEvent{
		baseEvent: newBaseEvent(),
		toolName:  toolName,
		toolArgs:  args,
		err:       err,
	}
}

func (e *ToolCallErrEvent) ToolName() ToolName {
	return e.toolName
}

func (e *ToolCallErrEvent) ToolArgs() ToolArguments {
	return e.toolArgs
}

func (e *ToolCallErrEvent) Err() error {
	return e.err
}

type LoopExitEvent struct {
	baseEvent

	err error
}

func NewLoopExitEvent(err error) *LoopExitEvent {
	return &LoopExitEvent{
		baseEvent: newBaseEvent(),
		err:       err,
	}
}

func (e *LoopExitEvent) Err() error {
	return e.err
}

type CompletionMistakeEvent struct {
	baseEvent

	cause error
}

func NewCompletionMistakeEvent(cause error) *CompletionMistakeEvent {
	return &CompletionMistakeEvent{
		baseEvent: newBaseEvent(),
		cause:     cause,
	}
}

func (e *CompletionMistakeEvent) Err() error {
	return e.cause
}
