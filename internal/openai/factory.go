package openai

import (
	"ard/internal/agent"
	"ard/internal/model"
	"errors"
	"fmt"
	"sync"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

// ErrAPIKeyNotFound is returned when api key reference is not found in secrets.
var ErrAPIKeyNotFound = errors.New("api key is not found in secrets")

const APITypeOpenAI model.APIType = "openai"

type clientKey struct {
	URL    string
	KeyRef string
}

type Secrets interface {
	Get(string) (string, bool)
}

var _ model.Factory = (*ChatCompletionModelFactory)(nil)

type ChatCompletionModelFactory struct {
	secrets      Secrets
	clientsCache map[clientKey]*openai.Client
	mu           sync.Mutex
}

func NewChatCompletionModelFactory(secrets Secrets) *ChatCompletionModelFactory {
	return &ChatCompletionModelFactory{
		secrets:      secrets,
		clientsCache: map[clientKey]*openai.Client{},
	}
}

func (f *ChatCompletionModelFactory) APIType() model.APIType {
	return APITypeOpenAI
}

func (f *ChatCompletionModelFactory) CreateModel(
	baseURL string,
	keyReference string,
	modelSettings agent.ModelSettings,
) (agent.Model, error) {
	client, err := f.getClient(baseURL, keyReference)
	if err != nil {
		return nil, fmt.Errorf("get client for provider %s: %w", baseURL, err)
	}

	settings, err := NewChatCompletionModelSettings(modelSettings)
	if err != nil {
		return nil, err
	}

	return NewChatCompletionModel(client, settings), nil
}

func (f *ChatCompletionModelFactory) getClient(
	baseURL string,
	keyReference string,
) (*openai.Client, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	apiKey, found := f.secrets.Get(keyReference)
	if !found {
		return nil, fmt.Errorf("%s: %w", keyReference, ErrAPIKeyNotFound)
	}

	cacheKey := clientKey{URL: baseURL, KeyRef: keyReference}

	if client, ok := f.clientsCache[cacheKey]; ok {
		return client, nil
	}

	client := openai.NewClient(
		option.WithAPIKey(apiKey),
		option.WithBaseURL(baseURL),
	)

	f.clientsCache[cacheKey] = &client
	return &client, nil
}
