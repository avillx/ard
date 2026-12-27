package openai

import (
	"ard/internal/agent"
	"context"
	"slices"
	"sync"

	"github.com/openai/openai-go/v3"
)

var _ agent.Model = (*ChatCompletionModel)(nil)

type ChatCompletionModel struct {
	client     *openai.Client
	settings   ChatCompletionModelSettings
	settingsMu sync.RWMutex
	mu         sync.Mutex
}

func NewChatCompletionModel(client *openai.Client, settings ChatCompletionModelSettings) *ChatCompletionModel {
	return &ChatCompletionModel{
		client:   client,
		settings: settings,
	}
}

func (r *ChatCompletionModel) Settings() agent.ModelSettings {
	r.settingsMu.RLock()
	defer r.settingsMu.RUnlock()

	return r.settings.toModelSettings()
}

func (r *ChatCompletionModel) Complete(
	ctx context.Context,
	tools []agent.Tool,
	messages []agent.Message,
) (*agent.Completion, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	messages = ExcludeUnsupportedModalities(messages, r.settings.SupportedModalities())
	completionParams := r.buildCompletionParams(messages, tools)

	res, err := r.client.Chat.Completions.New(ctx, completionParams)
	if err != nil {
		if retryableErr, ok := AsRetryableError(err); ok {
			return nil, retryableErr
		}

		return nil, err
	}

	return CompletionToReasonResult(res)
}

func (r *ChatCompletionModel) buildCompletionParams(
	messages []agent.Message,
	tools []agent.Tool,
) openai.ChatCompletionNewParams {
	completionParams := openai.ChatCompletionNewParams{}

	completionParams.Messages = messagesToOpenAI(messages)

	if tools != nil {
		completionParams.Tools = toolsToOpenAI(tools)
	}

	r.settings.applyToCompletionParams(&completionParams)

	return completionParams
}

func ExcludeUnsupportedModalities(msgs []agent.Message, mdls []agent.Modality) []agent.Message {
	if !slices.Contains(mdls, agent.ImageModality) {
		msgs = excludeImageModality(msgs)
	}

	return msgs
}

func excludeImageModality(msgs []agent.Message) []agent.Message {
	const unsupportedLabel = " image modality unsupported by model"
	for _, msg := range msgs {
		contentParts := msg.Content()
		safeContent := make([]agent.ContentPart, 0, len(contentParts))
		for _, contentPart := range contentParts {
			if contentPart.ImageURL != "" {
				contentPart.Text += unsupportedLabel
				contentPart.ImageURL = ""
			}
			safeContent = append(safeContent, contentPart)
		}
		msg.SetContent(safeContent)
	}
	return msgs
}
