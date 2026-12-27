package openai_test

import (
	"ard/internal/agent"
	"ard/internal/model"
	"ard/internal/openai"
	"errors"
	"reflect"
	"testing"

	sdk "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

func TestNewChatCompletionModelSettings_WithoutModelName(t *testing.T) {
	tests := []struct {
		name          string
		modelSettings map[string]any
	}{
		{name: "empty settings", modelSettings: map[string]any{}},
		{name: "blank model name", modelSettings: map[string]any{"model": ""}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := openai.NewChatCompletionModelSettings(tc.modelSettings)
			if !errors.Is(err, model.ErrEmptyModelName) {
				t.Fatalf("NewChatCompletionModelSettings() error = %v, want %v", err, model.ErrEmptyModelName)
			}
		})
	}
}

// isNilValue reports whether value holds a nil pointer, map, slice or other
// nilable kind, not just an untyped nil interface.
func isNilValue(value any) bool {
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface, reflect.Func, reflect.Chan:
		return v.IsNil()
	default:
		return false
	}
}

func TestChatCompletionModel_SettingsContainsNoNilValues(t *testing.T) {
	client := sdk.NewClient(
		option.WithBaseURL("http://provider.example.com/v1"),
		option.WithAPIKey("test-key"),
	)

	settings, err := openai.NewChatCompletionModelSettings(agent.ModelSettings{
		"model":       "gpt-test",
		"temperature": float64(0.7),
	})
	if err != nil {
		t.Fatalf("NewChatCompletionModelSettings() error = %v", err)
	}

	m := openai.NewChatCompletionModel(&client, settings)

	got := m.Settings()
	for key, value := range got {
		if value == nil {
			t.Fatalf("settings[%q] is nil, want the key absent from the map instead", key)
		}
		if isNilValue(value) {
			t.Fatalf(
				"settings[%q] holds a nil %s, want the key absent from the map instead",
				key,
				reflect.ValueOf(value).Kind(),
			)
		}
	}
}
