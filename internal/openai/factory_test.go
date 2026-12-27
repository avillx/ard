package openai_test

import (
	"ard/internal/agent"
	"ard/internal/openai"
	"reflect"
	"testing"
)

type mapSecrets map[string]string

func (s mapSecrets) Get(key string) (string, bool) {
	value, ok := s[key]
	return value, ok
}

// cachedClientCount reads the unexported clientsCache of the factory to
// observe how many distinct clients were created.
func cachedClientCount(t *testing.T, factory *openai.ChatCompletionModelFactory) int {
	t.Helper()

	cache := reflect.ValueOf(factory).Elem().FieldByName("clientsCache")
	if !cache.IsValid() {
		t.Fatal("factory has no clientsCache field")
	}

	return cache.Len()
}

func TestCreateModel_ReusesClientForSameURLAndKeyReference(t *testing.T) {
	secrets := mapSecrets{"key-ref": "secret"}
	factory := openai.NewChatCompletionModelFactory(secrets)

	const baseURL = "http://provider.example.com/v1"
	modelSettings := agent.ModelSettings{"model": "gpt-test"}

	for i := range 3 {
		model, err := factory.CreateModel(baseURL, "key-ref", modelSettings)
		if err != nil {
			t.Fatalf("CreateModel() call %d error = %v", i, err)
		}
		if model == nil {
			t.Fatalf("CreateModel() call %d returned nil model", i)
		}
	}

	if got := cachedClientCount(t, factory); got != 1 {
		t.Fatalf("cached clients = %d, want 1: same URL and key reference must reuse the client", got)
	}
}

func TestCreateModel_DifferentKeyReferenceCreatesSeparateClient(t *testing.T) {
	secrets := mapSecrets{"key-ref-a": "secret-a", "key-ref-b": "secret-b"}
	factory := openai.NewChatCompletionModelFactory(secrets)

	const baseURL = "http://provider.example.com/v1"
	modelSettings := agent.ModelSettings{"model": "gpt-test"}

	if _, err := factory.CreateModel(baseURL, "key-ref-a", modelSettings); err != nil {
		t.Fatalf("CreateModel() with key-ref-a error = %v", err)
	}
	if _, err := factory.CreateModel(baseURL, "key-ref-b", modelSettings); err != nil {
		t.Fatalf("CreateModel() with key-ref-b error = %v", err)
	}

	if got := cachedClientCount(t, factory); got != 2 {
		t.Fatalf("cached clients = %d, want 2: different key references must get separate clients", got)
	}
}
