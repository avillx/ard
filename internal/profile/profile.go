package profile

import (
	"ard/internal/prompt"
	"fmt"
	"slices"
	"strings"
)

const (
	// DefaultProfileID reserved profile name. Helper alias for base profile.
	DefaultProfileID ID = "default"

	DefaultProfileDescription string = "Default agent"
	DefaultMemoryState        bool   = false
	AnyModel                  string = ""
)

type ID string

var _ Profile = (*profile)(nil)

type Profile interface {
	ID() ID
	Description() string
	SystemPrompt() string
	Model() string
	ToolServers() []string
	HasMemory() bool
	Apply(Patch)
	Clone() Profile
}

type profile struct {
	id           ID
	description  string
	systemPrompt string
	model        string
	toolServers  []string
	hasMemory    bool
}

func NewProfile(
	id ID,
	description string,
	systemPrompt string,
	model string,
	toolServers []string,
	hasMemory bool,
) *profile {
	if toolServers == nil {
		toolServers = []string{}
	}

	return &profile{
		id:           id,
		description:  description,
		systemPrompt: systemPrompt,
		model:        model,
		toolServers:  toolServers,
		hasMemory:    hasMemory,
	}
}

func NewDefaultBaseProfile() *profile {
	return NewProfile(
		BaseProfileID,
		DefaultProfileDescription,
		prompt.DefaultAgentProfile(),
		AnyModel,
		[]string{},
		DefaultMemoryState,
	)
}

func (p *profile) ID() ID                { return p.id }
func (p *profile) Description() string   { return p.description }
func (p *profile) SystemPrompt() string  { return p.systemPrompt }
func (p *profile) Model() string         { return p.model }
func (p *profile) ToolServers() []string { return p.toolServers }
func (p *profile) HasMemory() bool       { return p.hasMemory }

func (p *profile) Clone() Profile {
	clone := *p
	clone.toolServers = slices.Clone(p.toolServers)
	return &clone
}

type Patch struct {
	ID           ID
	Description  *string
	SystemPrompt *string
	Model        *string
	ToolServers  []string
	HasMemory    *bool
}

func (p *profile) Apply(patch Patch) {
	if patch.ID != "" {
		p.id = patch.ID
	}

	if patch.Description != nil {
		p.description = *patch.Description
	}

	if patch.Model != nil {
		p.model = *patch.Model
	}

	// merge system prompts
	if patch.SystemPrompt != nil {
		p.systemPrompt = fmt.Sprintf("%s\n\n%s", p.systemPrompt, *patch.SystemPrompt)
		p.systemPrompt = strings.TrimSpace(p.systemPrompt)
	}

	if patch.ToolServers != nil {
		patchTools := slices.Clone(patch.ToolServers)
		patchTools = slices.DeleteFunc(patchTools, func(t string) bool { return slices.Contains(p.toolServers, t) })
		p.toolServers = append(p.toolServers, patchTools...)
	}

	if patch.HasMemory != nil {
		p.hasMemory = *patch.HasMemory
	}
}
