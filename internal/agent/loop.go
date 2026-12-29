package agent

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	defaultToolCallTimeout   = 30 * time.Second
	completionMistakesBudget = 3
	completionModelErrBudget = 3
	compactionAttemptBudget  = 3
)

var (
	// ErrContextOverflow is returned when context size reaches model limit.
	ErrContextOverflow = errors.New("context overflowed")

	// ErrMaxTurnsExceeded is returned when agent loop reaches loop turns limit.
	ErrMaxTurnsExceeded = errors.New("max turns limit exceeded")

	// ErrTooManyMistakes is returned when completion mistake budget is exceeded.
	ErrTooManyMistakes = errors.New("agent makes too many mistakes")

	// ErrToolIsNotExist is returned when agent tries to get a nonexistent tool.
	ErrToolIsNotExist = errors.New("tool does not exist")

	// ErrAgentLoopModelRequired is returned when RunAgentLoop receives nil model.
	ErrAgentLoopModelRequired = errors.New("model is required for agent loop")

	// ErrAgentLoopNoMessages is returned when RunAgentLoop receives nil or empty messages.
	ErrAgentLoopNoMessages = errors.New("messages required for agent loop")
)

func RunAgentLoop(
	ctx context.Context,
	model Model,
	messages []Message,
	tools []Tool,
	evCh chan Event,
	hooks []any,
) {
	if model == nil {
		evCh <- NewLoopExitEvent(ErrAgentLoopModelRequired)
		return
	}

	if len(messages) == 0 {
		evCh <- NewLoopExitEvent(ErrAgentLoopNoMessages)
		return
	}

	for range model.Settings().MaxTurns() {
		if interrupted := ensureInterruption(ctx); interrupted {
			evCh <- NewLoopExitEvent(ctx.Err())
			return
		}

		var (
			err        error
			completion *Completion
		)

		messages, completion, err = resolveCompletionWithOverflowHandling(ctx, model, tools, messages, hooks, evCh)
		if err != nil {
			evCh <- NewLoopExitEvent(fmt.Errorf("completion: %w", err))
			return
		}

		if completion.Done {
			evCh <- NewLoopExitEvent(nil)
			return
		}
	}

	evCh <- NewLoopExitEvent(ErrMaxTurnsExceeded)
}

func resolveCompletionWithOverflowHandling(
	ctx context.Context,
	model Model,
	tools []Tool,
	messages []Message,
	hooks []any,
	evCh chan Event,
) ([]Message, *Completion, error) {
	var (
		err        error
		completion *Completion
	)
	for range compactionAttemptBudget {
		// this array is for case when overflow error received
		// cause messages will be overwritten by `messages, completion, err = nil,nil,err`
		// for process overflow messages will be copied in this stash
		stashMessages := slices.Clone(messages)

		messages, completion, err = resolveCompletionWithMistakeHandling(ctx, model, tools, messages, hooks, evCh)
		// success completion
		if err == nil {
			// try to compact if needed. To prevent overflow and make compaction
			// on settings defined limit
			messages, err = ensureCompaction(ctx, completion, model, messages, evCh)
			if err != nil {
				return nil, nil, fmt.Errorf("compaction: %w", err)
			}

			return messages, completion, nil
		}
		// unknown error
		if !errors.Is(err, ErrContextOverflow) {
			return nil, nil, err
		}
		// is overflow case
		messages, err = DoCompact(ctx, model, stashMessages, evCh)
		if err != nil {
			return nil, nil, fmt.Errorf("overflow handling: %w", err)
		}
	}
	return nil, nil, fmt.Errorf("compaction attempt budget expires")
}

// TODO: later it should be LoopExitMistake.
// And then completion will be 2 step nested:
//
//	resolveCompletionWithOverflowHandling + resolveCompletionWithModelErrHandling
func resolveCompletionWithMistakeHandling(
	ctx context.Context,
	model Model,
	tools []Tool,
	messages []Message,
	hooks []any,
	evCh chan Event,
) ([]Message, *Completion, error) {
	var (
		completion *Completion
		err        error
	)
	for range completionMistakesBudget {
		messages, completion, err = resolveCompletionWithModelErrHandling(ctx, model, tools, messages, hooks, evCh)
		// some unprocessed error
		if err != nil {
			return nil, nil, err
		}
		// has no error and has no hooks to apply
		if len(hooks) == 0 {
			return messages, completion, nil
		}
		completion, err = ApplyHooks(ctx, hooks, completion)
		// return on hooks applied successfully
		if err == nil {
			return messages, completion, nil
		}
		mistakeErr, ok := errors.AsType[*AgentMistakeError](err)
		// return on unknown error in hook
		if !ok {
			return nil, nil, err
		}
		// handle mistake
		evCh <- NewCompletionMistakeEvent(err)
		// TODO: must add tool calls and tool call result placeholders for safe completion as is
		// otherwise it broke cache
		cautionMsg := NewUserMessage(mistakeErr.Message())
		messages = append(messages, cautionMsg)
	}
	return nil, nil, ErrTooManyMistakes
}

func resolveCompletionWithModelErrHandling(
	ctx context.Context,
	model Model,
	tools []Tool,
	messages []Message,
	hooks []any,
	evCh chan Event,
) ([]Message, *Completion, error) {
	var err error
	for range completionModelErrBudget {
		completion, err := model.Complete(
			ctx,
			tools,
			messages,
		)
		// success completion
		if err == nil {
			messages = applyCompletionEvent(messages, completion, evCh)
			messages = resolveToolCalls(ctx, tools, completion.ToolCalls, messages, hooks, evCh)
			return messages, completion, nil
		}
		retryableErr, ok := errors.AsType[RetryableModelError](err)
		// return on unretryable error
		if !ok {
			return nil, nil, err
		}
		// TODO: must be separated event.
		evCh <- NewCompletionMistakeEvent(retryableErr)
		time.Sleep(retryableErr.Retention())
	}
	return nil, nil, fmt.Errorf("model error retry budget expired: %w", err)
}

func applyCompletionEvent(
	messages []Message,
	completion *Completion,
	evCh chan Event,
) []Message {
	evCh <- NewCompleteEvent(completion)
	agentMsg := NewAgentMessage(completion.Content, completion.ToolCalls)
	return append(messages, agentMsg)
}

func resolveToolCalls(
	ctx context.Context,
	tools []Tool,
	toolcalls []*ToolCall,
	messages []Message,
	hooks []any,
	evCh chan Event,
) []Message {
	toolMap := toolsToMap(tools)

	for _, call := range toolcalls {
		result, err := resolveToolCallWithHooks(ctx, toolMap, call, hooks)
		if err != nil {
			explanation := explainToolCallErr(call, evCh, err)
			result = NewToolResult(call.ID, explanation)
		}
		evCh <- NewToolCallResultEvent(call, result)
		messages = append(messages, NewToolResultMessage(result))
	}
	return messages
}

func explainToolCallErr(tc *ToolCall, evCh chan Event, err error) string {
	evCh <- NewErrToolCallEvent(tc.ToolName, tc.Arguments, err)

	msgs := []string{"toolcall error"}

	if errors.Is(err, context.DeadlineExceeded) {
		msgs = append(msgs, "timeout error")
		err = nil
	}

	if agentMistakeErr, ok := errors.AsType[*AgentMistakeError](err); ok {
		msgs = append(msgs, agentMistakeErr.Message())
		err = nil
	}

	if err != nil {
		msgs = append(msgs, fmt.Sprintf("some unknown error: %v", err))
	}

	return strings.Join(msgs, ", ")
}

func resolveToolCallWithHooks(
	ctx context.Context,
	toolkit map[ToolName]Tool,
	call *ToolCall,
	hooks []any,
) (result *ToolResult, err error) { //nolint: nonamedreturns // is required for recover
	// catch panic
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("tool %s panicked: %v", call.ToolName, p)
		}
	}()

	// check tool existence
	tool, exist := toolkit[call.ToolName]
	if !exist {
		return nil, ErrToolIsNotExist
	}

	// apply pre call hooks
	call, err = applyPreCallHooks(ctx, call, hooks)
	if err != nil {
		return nil, err
	}

	// set timeout
	ctx, cancel := resolveContextWithToolAwareTimeout(ctx, tool)
	defer cancel()

	// make a call
	content, err := tool.Call(ctx, call.Arguments)
	if err != nil {
		return nil, err
	}

	toolResult := NewToolResult(call.ID, content)
	// apply post call hooks
	toolResult, err = applyPostToolCallHooks(ctx, call, toolResult, hooks)
	if err != nil {
		return nil, err
	}

	return toolResult, nil
}

func applyPreCallHooks(
	ctx context.Context,
	call *ToolCall,
	hooks []any,
) (*ToolCall, error) {
	if len(hooks) == 0 {
		return call, nil
	}
	preToolCalls := &PreToolCall{
		ToolName:  call.ToolName,
		Arguments: call.Arguments,
	}
	preToolCalls, err := ApplyHooks(ctx, hooks, preToolCalls)
	if err != nil {
		return nil, err
	}
	call.Arguments = preToolCalls.Arguments
	return call, nil
}

func applyPostToolCallHooks(
	ctx context.Context,
	call *ToolCall,
	result *ToolResult,
	hooks []any,
) (*ToolResult, error) {
	if len(hooks) == 0 {
		return result, nil
	}
	postToolCall := &PostToolCall{
		ToolCall:   call,
		ToolResult: result,
	}
	postToolCall, err := ApplyHooks(ctx, hooks, postToolCall)
	if err != nil {
		return nil, err
	}

	return postToolCall.ToolResult, nil
}

// ToolWithSelfAwareTimeout is a tool that declares its own call timeout.
// A non-positive duration means the runtime default timeout is used.
type ToolWithSelfAwareTimeout interface{ TimeOut() time.Duration }

func resolveContextWithToolAwareTimeout(
	ctx context.Context,
	tool Tool,
) (context.Context, context.CancelFunc) {
	timeout := defaultToolCallTimeout
	if customTO, ok := tool.(ToolWithSelfAwareTimeout); ok {
		if to := customTO.TimeOut(); to > 0 {
			timeout = to
		}
	}
	return context.WithTimeout(ctx, timeout)
}

func ensureCompaction(
	ctx context.Context,
	completion *Completion,
	model Model,
	msgs []Message,
	evCh chan Event,
) ([]Message, error) {
	// no need to compact
	if !shouldCompact(
		completion.InputTokens,
		completion.CompletionTokens,
		model,
	) {
		return msgs, nil
	}
	messages, err := DoCompact(ctx, model, msgs, evCh)
	if err != nil {
		return nil, fmt.Errorf("threshold compaction: %w", err)
	}
	return messages, nil
}

// CompletionWithModelErrHandling helper for external call completion.
func CompletionWithModelErrHandling(
	ctx context.Context,
	model Model,
	messages []Message,
) (*Completion, error) {
	// just to swallow events
	evCh := make(chan Event)
	defer close(evCh)
	go func() {
		for range evCh {
		}
	}()

	_, completion, err := resolveCompletionWithModelErrHandling(ctx, model, []Tool{}, messages, []any{}, evCh)
	return completion, err
}

func ensureInterruption(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return true
	default:
	}
	return false
}

func toolsToMap(tools []Tool) map[ToolName]Tool {
	toolMap := map[ToolName]Tool{}

	if len(tools) == 0 {
		return toolMap
	}

	for _, tool := range tools {
		toolMap[tool.Name()] = tool
	}

	return toolMap
}
