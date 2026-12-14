package runtime

// TODO: rename package to loop or agentloop

import (
	"ard/internal/agent"
	"ard/internal/types"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	defaultTurnsLimit        = 100
	defaultToolCallTimeout   = 30 * time.Second
	completionMistakesBudget = 3
	completionModelErrBudget = 3
	compactionAttemptBudget  = 3
)

var (
	ErrContextOverflow  = errors.New("context is overflow")
	ErrMaxTurnsExceeded = errors.New("max turns limit exceed")
	ErrTooManyMistakes  = errors.New("agent makes too much mistakes")
	ErrToolIsNotExist   = errors.New("tool is not exist")
)

func RunAgentLoop(
	ctx context.Context,
	model agent.Model,
	messages []agent.Message,
	tools []agent.Tool,
	evCh chan Event,
	hooks []any,
) {
	for range resolveMaxTurns(model.Settings()) {
		if interrupted := ensureInterruption(ctx); interrupted {
			evCh <- NewLoopExitEvent(ctx.Err())
			return
		}

		var (
			err        error
			completion *agent.Completion
		)

		messages, completion, err = resolveCompletionWithOverflowHanlding(ctx, model, tools, messages, hooks, evCh)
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

func resolveCompletionWithOverflowHanlding(
	ctx context.Context,
	model agent.Model,
	tools []agent.Tool,
	messages []agent.Message,
	hooks []any,
	evCh chan Event,
) ([]agent.Message, *agent.Completion, error) {
	var (
		err        error
		completion *agent.Completion
	)
	for range compactionAttemptBudget {
		// this array is for case when overflow error recieved
		// cause messages will be overwrited by `messages, completion, err = nil,nil,err`
		// for process overflow messages will be copied in this stash
		stashMessages := slices.Clone(messages)

		messages, completion, err = resolveCompletionWithMistakeHandling(ctx, model, tools, messages, hooks, evCh)
		// success completion
		if err == nil {
			// try to compact if needed. For prevent overflow and make compaction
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
		messages, err = doCompact(ctx, model, stashMessages, evCh)
		if err != nil {
			return nil, nil, fmt.Errorf("overflow handling: %w", err)
		}
	}
	return nil, nil, fmt.Errorf("compaction attempt budget expires")
}

// TOOD: later it should be LoopExitMistake.
// And then completion will be 2 step nested:
//
//	resolveCompletionWithOverflowHanlding + resolveCompletionWithModelErrHandling
func resolveCompletionWithMistakeHandling(
	ctx context.Context,
	model agent.Model,
	tools []agent.Tool,
	messages []agent.Message,
	hooks []any,
	evCh chan Event,
) ([]agent.Message, *agent.Completion, error) {
	var (
		completion *agent.Completion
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
		// return on hooks applyed succeceful
		if err == nil {
			return messages, completion, nil
		}
		mistakeErr, ok := errors.AsType[*types.AgentMistakeError](err)
		// return on unknown error in hook
		if !ok {
			return nil, nil, err
		}
		// handle mistake
		evCh <- NewCompletionMistakeEvent(err)
		// TODO: must add tool calls and tool call result placeholders for safe comption as is
		// otherwise it broke cache
		cautionMsg := agent.NewUserMessage(mistakeErr.Message())
		messages = append(messages, cautionMsg)
	}
	return nil, nil, ErrTooManyMistakes
}

func resolveCompletionWithModelErrHandling(
	ctx context.Context,
	model agent.Model,
	tools []agent.Tool,
	messages []agent.Message,
	hooks []any,
	evCh chan Event,
) ([]agent.Message, *agent.Completion, error) {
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
		retryableErr, ok := errors.AsType[agent.ErrRetryable](err)
		// return on unretryable error
		if !ok {
			return nil, nil, err
		}
		// TODO: must be separated event.
		evCh <- NewCompletionMistakeEvent(retryableErr)
		time.Sleep(retryableErr.Retention())
	}
	return nil, nil, fmt.Errorf("model error retry is budget expires: %w", err)
}

func applyCompletionEvent(
	messages []agent.Message,
	completion *agent.Completion,
	evCh chan Event,
) []agent.Message {
	evCh <- NewCompleteEvent(completion)
	agentMsg := agent.NewAgentMessage(completion.Content, completion.ToolCalls)
	return append(messages, agentMsg)
}

func resolveToolCalls(
	ctx context.Context,
	tools []agent.Tool,
	toolcalls []*agent.ToolCall,
	messages []agent.Message,
	hooks []any,
	evCh chan Event,
) []agent.Message {
	toolMap := toolsToMap(tools)

	for _, call := range toolcalls {
		result, err := resolveToolCallWithHooks(ctx, toolMap, call, hooks)
		if err != nil {
			explanation := explainToolCallErr(call, evCh, err)
			result = agent.NewToolResult(call.ID, explanation)
		}
		evCh <- NewToolCallResultEvent(call, result)
		messages = append(messages, agent.NewToolResultMessage(result))
	}
	return messages
}

func explainToolCallErr(tc *agent.ToolCall, evCh chan Event, err error) string {
	evCh <- NewErrToolCallEvent(tc.ToolName, tc.Arguments, err)

	msgs := []string{"toolcall error"}

	if errors.Is(err, context.DeadlineExceeded) {
		msgs = append(msgs, "timeout error")
		err = nil
	}

	if agentMistakeErr, ok := errors.AsType[*types.AgentMistakeError](err); ok {
		msgs = append(msgs, agentMistakeErr.Message())
		err = nil
	}

	if err != nil {
		msgs = append(msgs, fmt.Sprintf("some unkown error: %v", err))
	}

	return strings.Join(msgs, ", ")
}

func resolveToolCallWithHooks(
	ctx context.Context,
	toolkit map[agent.ToolName]agent.Tool,
	call *agent.ToolCall,
	hooks []any,
) (result *agent.ToolResult, err error) { //nolint: nonamedreturns // is a require for recover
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

	toolResult := agent.NewToolResult(call.ID, content)
	// apply post call hooks
	toolResult, err = applyPostToolCallHooks(ctx, call, toolResult, hooks)
	if err != nil {
		return nil, err
	}

	return toolResult, nil
}

func applyPreCallHooks(
	ctx context.Context,
	call *agent.ToolCall,
	hooks []any,
) (*agent.ToolCall, error) {
	if len(hooks) == 0 {
		return call, nil
	}
	preTooCalls := &PreToolCall{
		ToolName:  call.ToolName,
		Arguments: call.Arguments,
	}
	preTooCalls, err := ApplyHooks(ctx, hooks, preTooCalls)
	if err != nil {
		return nil, err
	}
	call.Arguments = preTooCalls.Arguments
	return call, nil
}

func applyPostToolCallHooks(
	ctx context.Context,
	call *agent.ToolCall,
	result *agent.ToolResult,
	hooks []any,
) (*agent.ToolResult, error) {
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

func resolveContextWithToolAwareTimeout(
	ctx context.Context,
	tool agent.Tool,
) (context.Context, context.CancelFunc) {
	timeout := defaultToolCallTimeout
	if customTO, ok := tool.(interface{ TimeOut() time.Duration }); ok {
		timeout = customTO.TimeOut()
	}
	return context.WithTimeout(ctx, timeout)
}

func resolveMaxTurns(settings agent.ModelSettings) int {
	v, ok := settings["max_turns"]
	if !ok {
		return defaultTurnsLimit
	}

	maxTurns, ok := v.(int)
	if !ok {
		return defaultTurnsLimit
	}

	return maxTurns
}

func ensureCompaction(
	ctx context.Context,
	completion *agent.Completion,
	model agent.Model,
	msgs []agent.Message,
	evCh chan Event,
) ([]agent.Message, error) {
	// no need to compact
	if !shouldCompact(
		completion.InputTokens,
		completion.CompletionTokens,
		model.ContextLimit(),
	) {
		return msgs, nil
	}
	messages, err := doCompact(ctx, model, msgs, evCh)
	if err != nil {
		return nil, fmt.Errorf("thereshold compaction: %w", err)
	}
	return messages, nil
}

// CompletionWithModelErrHandling helper for external call completion.
func CompletionWithModelErrHandling(
	ctx context.Context,
	model agent.Model,
	messages []agent.Message,
) (*agent.Completion, error) {
	// just for swallow events
	evCh := make(chan Event)
	defer close(evCh)
	go func() {
		for range evCh {
		}
	}()

	_, completion, err := resolveCompletionWithModelErrHandling(ctx, model, []agent.Tool{}, messages, []any{}, evCh)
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

func toolsToMap(tools []agent.Tool) map[agent.ToolName]agent.Tool {
	toolMap := map[agent.ToolName]agent.Tool{}

	if len(tools) == 0 {
		return toolMap
	}

	for _, tool := range tools {
		toolMap[tool.Name()] = tool
	}

	return toolMap
}
