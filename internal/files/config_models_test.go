package files_test

import (
	"ard/internal/files"
	"ard/internal/model"
	"context"
	"reflect"
	"testing"
)

func providersFixture() []model.ProviderConfig {
	return []model.ProviderConfig{
		{
			Name:         "open_ai",
			BaseURL:      "https://api.openai.com/v1",
			KeyReference: "API_KEY",
			APIType:      model.APIType("openai"),
			Models: map[string]model.Config{
				"openai/gpt-4o": {
					"context_limit":    int64(200000),
					"reasoning_effort": "medium",
					"tool_choice":      "auto",
				},
			},
		},
		{
			Name:         "open_router",
			BaseURL:      "https://openrouter.ai/api/v1",
			KeyReference: "OPENROUTER_KEY",
			APIType:      model.APIType("openai"),
			Models: map[string]model.Config{
				"openai/gpt-4o": {
					"context_limit": int64(128000),
				},
				"anthropic/claude-sonnet": {
					"context_limit": int64(1000000),
				},
			},
		},
		{
			Name:         "vllm",
			BaseURL:      "http://localhost:8000/v1",
			KeyReference: "VLLM_KEY",
			APIType:      model.APIType("openai"),
			Models: map[string]model.Config{
				"local/model": {
					"context_limit": int64(32000),
				},
			},
		},
	}
}

func newModelsConfigRepo(t *testing.T) model.ProviderConfigRepo {
	t.Helper()

	dir := t.TempDir()

	storage := files.NewStorage()
	if err := storage.Init(context.Background(), dir); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	SetRecursiveChmod(storage, t)

	return files.NewModelsConfigFile(storage)
}

func TestConfigModelsGetReturnsSavedFixture(t *testing.T) {
	repo := newModelsConfigRepo(t)

	fixture := providersFixture()[0]

	if err := repo.Save(fixture); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	got, err := repo.Get(fixture.Name)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	if !reflect.DeepEqual(got, fixture) {
		t.Fatalf("Get() = %#v, want %#v", got, fixture)
	}
}

func TestConfigModelsAllReturnsSavedProviders(t *testing.T) {
	repo := newModelsConfigRepo(t)

	fixtures := providersFixture()

	for _, fixture := range fixtures {
		if err := repo.Save(fixture); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
	}

	got, err := repo.All()
	if err != nil {
		t.Fatalf("All() error = %v", err)
	}

	if len(got) != len(fixtures) {
		t.Fatalf("All() returned %d providers, want %d", len(got), len(fixtures))
	}

	// All() iterates a map, so provider order is not guaranteed
	byName := map[model.ProviderID]model.ProviderConfig{}
	for _, provider := range got {
		byName[provider.Name] = provider
	}

	for _, want := range fixtures {
		gotProvider, ok := byName[want.Name]
		if !ok {
			t.Fatalf("All() has no provider %q, want all saved", want.Name)
		}
		if !reflect.DeepEqual(gotProvider, want) {
			t.Fatalf("All() provider %q = %#v, want %#v", want.Name, gotProvider, want)
		}
	}
}

func TestConfigModelsDeleteRemovesProviderFromAll(t *testing.T) {
	repo := newModelsConfigRepo(t)

	fixture := providersFixture()[0]

	if err := repo.Save(fixture); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	if err := repo.Delete(fixture.Name); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	got, err := repo.All()
	if err != nil {
		t.Fatalf("All() error = %v", err)
	}

	if len(got) != 0 {
		t.Fatalf("All() = %#v, want empty slice", got)
	}
}
