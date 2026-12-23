package profile_test

import (
	"ard/internal/profile"
	"slices"
	"testing"
)

func TestClone_IsolatesToolServers(t *testing.T) {
	original := profile.NewProfile(
		"writer",
		"description",
		"prompt",
		"model-a",
		[]string{"shell"},
		false,
	)

	clone := original.Clone()
	clone.Apply(profile.Patch{ToolServers: []string{"filesystem"}})

	if got, want := original.ToolServers(), []string{"shell"}; !slices.Equal(got, want) {
		t.Fatalf("original ToolServers() = %v, want %v", got, want)
	}
	if got, want := clone.ToolServers(), []string{"shell", "filesystem"}; !slices.Equal(got, want) {
		t.Fatalf("clone ToolServers() = %v, want %v", got, want)
	}
}

func TestApply_MergesPromptAndToolServers(t *testing.T) {
	p := profile.NewProfile(
		"writer",
		"description",
		"base prompt",
		"model-a",
		[]string{"shell"},
		false,
	)

	p.Apply(profile.Patch{
		ID:           "selected",
		Description:  new("selected description"),
		SystemPrompt: new("selected prompt"),
		Model:        new("model-b"),
		ToolServers:  []string{"filesystem"},
		HasMemory:    new(true),
	})

	assertProfile(t, p, profile.NewProfile(
		"selected",
		"selected description",
		"base prompt\n\nselected prompt",
		"model-b",
		[]string{"shell", "filesystem"},
		true,
	))
}

func TestApply_IgnoresNilFields(t *testing.T) {
	p := profile.NewProfile(
		"writer",
		"description",
		"prompt",
		"model-a",
		[]string{"shell"},
		true,
	)

	p.Apply(profile.Patch{ID: "writer"})

	assertProfile(t, p, profile.NewProfile(
		"writer",
		"description",
		"prompt",
		"model-a",
		[]string{"shell"},
		true,
	))
}
