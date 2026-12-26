package files_test

import (
	"ard/internal/files"
	"context"
	"reflect"
	"testing"
)

func secretsFixture() map[string]string {
	return map[string]string{
		"OPENAI_API_KEY": "sk-test-123",
		"GITHUB_TOKEN":   "ghp_test456",
		"SOME_VARIABLE":  "plain-value",
	}
}

func newSecretsConfigFile(t *testing.T) *files.SecretsConfigFile {
	t.Helper()

	dir := t.TempDir()

	storage := files.NewStorage()
	if err := storage.Init(context.Background(), dir); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	SetRecursiveChmod(storage, t)

	return files.NewSecretsConfigFile(storage)
}

func TestConfigSecrets_LoadReturnsSavedFixture(t *testing.T) {
	scfg := newSecretsConfigFile(t)

	fixture := secretsFixture()

	if err := scfg.Save(fixture); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	loaded, err := scfg.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if !reflect.DeepEqual(loaded, fixture) {
		t.Fatalf("Load() = %#v, want %#v", loaded, fixture)
	}
}
