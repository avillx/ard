package openai

import (
	"ard/internal/agent"
	"ard/internal/model"
	"encoding/json"
	"reflect"
	"slices"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/shared"
)

type ChatCompletionModelSettings struct {
	Model               string           `json:"model"`
	ToolChoice          *string          `json:"tool_choice,omitempty"`
	ReasoningEffort     *string          `json:"reasoning_effort,omitempty"`
	ContextLimit        *int64           `json:"context_limit,omitempty"`
	MaxOutputTokens     *int64           `json:"max_output_tokens,omitempty"`
	MaxCompletionTokens *int64           `json:"max_completion_tokens,omitempty"`
	Temperature         *float32         `json:"temperature,omitempty"`
	TopP                *float32         `json:"top_p,omitempty"`
	FrequencyPenalty    *float32         `json:"frequency_penalty,omitempty"`
	PresencePenalty     *float32         `json:"presence_penalty,omitempty"`
	RecallBudget        *int             `json:"recall_budget,omitempty"`
	MaxTurns            *int             `json:"max_turns,omitempty"`
	Modalities          []agent.Modality `json:"modalities,omitempty"`

	Extras map[string]any `json:"extras,omitempty"`
}

func NewChatCompletionModelSettings(modelSettings map[string]any) (ChatCompletionModelSettings, error) {
	// json marshal/unmarshal is the easiest way to convert map into struct
	var settings ChatCompletionModelSettings
	data, err := json.Marshal(modelSettings)
	if err != nil {
		return settings, err
	}

	if err := json.Unmarshal(data, &settings); err != nil {
		return settings, err
	}

	if settings.Model == "" {
		return settings, model.ErrEmptyModelName
	}

	return settings, nil
}

func (s ChatCompletionModelSettings) ModelName() string {
	return s.Model
}

func (s ChatCompletionModelSettings) SupportedModalities() []agent.Modality {
	modalities := s.Modalities
	if modalities == nil {
		return []agent.Modality{agent.TextModality}
	}

	if !slices.Contains(modalities, agent.TextModality) {
		modalities = append(modalities, agent.TextModality)
	}

	return modalities
}

func (s ChatCompletionModelSettings) toModelSettings() agent.ModelSettings {
	modelSettingsRaw := map[string]any{
		agent.MaxTurnsKey:       s.MaxTurns,
		agent.ContextLimitKey:   s.ContextLimit,
		"tool_choice":           s.ToolChoice,
		"reasoning_effort":      s.ReasoningEffort,
		"recall_budget":         s.RecallBudget,
		"temperature":           s.Temperature,
		"top_p":                 s.TopP,
		"frequency_penalty":     s.FrequencyPenalty,
		"presence_penalty":      s.PresencePenalty,
		"max_output_tokens":     s.MaxOutputTokens,
		"max_completion_tokens": s.MaxCompletionTokens,
		"extras":                s.Extras,
	}

	modelSettings := agent.ModelSettings{}
	for k, v := range modelSettingsRaw {
		if v == nil {
			continue
		}
		value := reflect.ValueOf(v)
		switch value.Kind() { //nolint: exhaustive // other cases unreachable
		case reflect.Pointer:
			if !value.IsNil() {
				modelSettings[k] = value.Elem().Interface()
			}
		case reflect.Map, reflect.Slice:
			if !value.IsNil() {
				modelSettings[k] = v
			}
		default:
			modelSettings[k] = v
		}
	}

	return modelSettings
}

func (s ChatCompletionModelSettings) applyToCompletionParams(completionParams *openai.ChatCompletionNewParams) {
	completionParams.Model = s.Model

	if s.MaxOutputTokens != nil {
		completionParams.MaxTokens = openai.Int(*s.MaxOutputTokens)
	}

	if s.MaxCompletionTokens != nil {
		completionParams.MaxCompletionTokens = openai.Int(*s.MaxCompletionTokens)
	}

	if s.ReasoningEffort != nil {
		completionParams.ReasoningEffort = shared.ReasoningEffort(*s.ReasoningEffort)
	}

	if s.ToolChoice != nil {
		completionParams.ToolChoice = ToolChoice(*s.ToolChoice)
	}

	if s.TopP != nil {
		completionParams.TopP = openai.Float(float64(*s.TopP))
	}

	if s.Temperature != nil {
		completionParams.Temperature = openai.Float(float64(*s.Temperature))
	}

	if s.FrequencyPenalty != nil {
		completionParams.FrequencyPenalty = openai.Float(float64(*s.FrequencyPenalty))
	}

	if s.PresencePenalty != nil {
		completionParams.PresencePenalty = openai.Float(float64(*s.PresencePenalty))
	}

	if s.Extras != nil {
		completionParams.SetExtraFields(s.Extras)
	}
}
