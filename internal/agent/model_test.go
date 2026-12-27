package agent_test

import (
	"ard/internal/agent"
	"testing"
)

func TestModelSettings_MaxTurns(t *testing.T) {
	tests := []struct {
		name     string
		settings agent.ModelSettings
		want     int
	}{
		{
			name:     "empty settings",
			settings: agent.ModelSettings{},
			want:     agent.DefaultModelTurnsLimit,
		},
		{
			name:     "missing key",
			settings: agent.ModelSettings{"other": 1},
			want:     agent.DefaultModelTurnsLimit,
		},
		{
			name:     "wrong type",
			settings: agent.ModelSettings{agent.MaxTurnsKey: "5"},
			want:     agent.DefaultModelTurnsLimit,
		},
		{
			name:     "non positive",
			settings: agent.ModelSettings{agent.MaxTurnsKey: 0},
			want:     agent.DefaultModelTurnsLimit,
		},
		{
			name:     "valid",
			settings: agent.ModelSettings{agent.MaxTurnsKey: 5},
			want:     5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.settings.MaxTurns(); got != tt.want {
				t.Fatalf("MaxTurns() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestModelSettings_ContextLimit(t *testing.T) {
	tests := []struct {
		name     string
		settings agent.ModelSettings
		want     int64
	}{
		{
			name:     "empty settings",
			settings: agent.ModelSettings{},
			want:     agent.DefaultModelContextLimit,
		},
		{
			name:     "missing key",
			settings: agent.ModelSettings{"other": int64(1)},
			want:     agent.DefaultModelContextLimit,
		},
		{
			name:     "wrong type",
			settings: agent.ModelSettings{agent.ContextLimitKey: 200000},
			want:     agent.DefaultModelContextLimit,
		},
		{
			name:     "non positive",
			settings: agent.ModelSettings{agent.ContextLimitKey: int64(-1)},
			want:     agent.DefaultModelContextLimit,
		},
		{
			name:     "valid",
			settings: agent.ModelSettings{agent.ContextLimitKey: int64(200000)},
			want:     200000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.settings.ContextLimit(); got != tt.want {
				t.Fatalf("ContextLimit() = %d, want %d", got, tt.want)
			}
		})
	}
}
