package agent

import (
	"ard/internal/prompt"
	"context"
	"fmt"
	"slices"
)

const (
	compactionRatio     = 0.7
	defaultContextLimit = 100_000
	thereshold          = 0.9
)

func doCompact(
	ctx context.Context,
	model Model,
	msgs []Message,
	evCh chan Event,
) ([]Message, error) {
	if len(msgs) <= 1 {
		return nil, fmt.Errorf("must be at least one message")
	}

	var (
		preContextMsgs          []Message
		onCompactionContextMsgs []Message
		tailContextMsgs         []Message
	)

	// keep system prompt message
	preContextMsgs = []Message{}
	if systemMsg, ok := msgs[0].(*SystemMessage); ok {
		preContextMsgs = append(preContextMsgs, systemMsg)
		msgs = msgs[1:]
	}

	// sepatare tail and compaction candidates
	divide := int(float32(len(msgs)) * compactionRatio)
	onCompactionContextMsgs = msgs[:divide]
	tailContextMsgs = msgs[divide:]

	compactionRequest := StringifyConversation(onCompactionContextMsgs)
	compactionContext := []Message{
		NewSystemMessage(prompt.Compaction()),
		NewUserMessage(compactionRequest),
	}

	// call llm
	_, completion, err := resolveCompletionWithModelErrHandling(ctx, model, nil, compactionContext, nil, evCh)
	if err != nil {
		return nil, err
	}

	// assemble new context
	summary := prompt.SummaryExplanation(completion.Content)
	tailContextMsgs = roleSafePushback(tailContextMsgs, NewUserMessage(summary))
	compactedContext := slices.Concat(preContextMsgs, tailContextMsgs)

	evCh <- NewCompactionEvent(
		completion.Content,
		compactedContext,
	)

	return compactedContext, nil
}

func roleSafePushback(
	messages []Message,
	newFirstMessage Message,
) []Message {
	firstMessage := messages[0]

	if firstMessage.Role() == newFirstMessage.Role() {
		prevFirstContent := firstMessage.Content()
		newFirstContent := newFirstMessage.Content()

		contentUnion := slices.Concat(prevFirstContent, newFirstContent)
		firstMessage.SetContent(contentUnion)

		return messages
	}

	newStack := []Message{}
	newStack = append(newStack, newFirstMessage)
	newStack = append(newStack, messages...)
	return newStack
}

func shouldCompact(
	inputTokens,
	outputTokens,
	contextLimit int64,
) bool {
	if contextLimit <= 0 {
		contextLimit = defaultContextLimit
	}
	return (inputTokens + outputTokens) >= int64(float64(contextLimit)*thereshold)
}
