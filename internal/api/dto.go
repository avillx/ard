package api

import (
	"ard/internal/agent"
	"ard/internal/mcp"
	"ard/internal/profile"
	"ard/internal/session"
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Event stream.

type EventType string

const (
	Complete        EventType = "complete"
	CompleteMistake EventType = "complete_mistake"
	ToolResult      EventType = "tool_result"
	ToolError       EventType = "tool_error"
	Compaction      EventType = "compaction"
	ProvidedCall    EventType = "provided_toolcall"
	LoopExit        EventType = "loop_exit"
)

type EventTypeDTO struct {
	Type EventType `json:"type"`
}

type CompletionDTO struct {
	EventTypeDTO

	Done      bool          `json:"done"`
	Content   string        `json:"completion"`
	ToolCalls []ToolCallDTO `json:"tool_calls"`
}

type CompletionMistakeDTO struct {
	EventTypeDTO

	Cause string `json:"error"`
}

type ToolErrorDTO struct {
	EventTypeDTO

	Cause    string              `json:"cause"`
	ToolName agent.ToolName      `json:"tool_name"`
	Args     agent.ToolArguments `json:"args"`
}

type ToolResultDTO struct {
	EventTypeDTO

	ID     string              `json:"id"`
	Result []agent.ContentPart `json:"result"`
}

type CompactionDTO struct {
	EventTypeDTO

	Message string `json:"message"`
	Result  string `json:"result"`
}

type LoopExitDTO struct {
	EventTypeDTO

	Cause string `json:"cause,omitempty"`
}

type ToolCallDTO struct {
	ID   string         `json:"id"`
	Name agent.ToolName `json:"tool"`
	Args map[string]any `json:"args"`
}

func toolCallsToDTO(calls []*agent.ToolCall) []ToolCallDTO {
	dtos := []ToolCallDTO{}

	for _, c := range calls {
		var args map[string]any
		if err := json.Unmarshal(c.Arguments, &args); err != nil {
			args = map[string]any{"inavlid_args": string(c.Arguments)}
		}
		dtos = append(dtos, ToolCallDTO{
			ID:   c.ID,
			Name: c.ToolName,
			Args: args,
		})
	}

	return dtos
}

type ChatRequestDTO struct {
	UserRequest         []agent.ContentPart     `json:"user_request"`
	Logging             bool                    `json:"logging,omitempty"`
	AdditionalPrompt    string                  `json:"additional_prompt,omitempty"`
	ProvidedToolServers []ProvidedToolServerDTO `json:"tool_servers,omitempty"`
}

// Sessions.

type HeaderDTO struct {
	ID           session.ID     `json:"session_id"`
	InputTokens  int64          `json:"input_tokens"`
	OutputTokens int64          `json:"output_tokens"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	Extras       map[string]any `json:"extras,omitempty"`
	Cause        string         `json:"error,omitempty"`
}

type SessionDTO struct {
	HeaderDTO

	Messages []MessageDTO `json:"messages"`
}

type MessageDTO struct {
	Role      string              `json:"role"`
	Content   []agent.ContentPart `json:"content"`
	ToolCalls []ToolCallDTO       `json:"tool_calls,omitempty"`
}

type SessionCreateDTO struct {
	ProfileID   profile.ID `json:"profile_id,omitempty"`
	Instruction string     `json:"instruction,omitempty"`
}

func messagesToDTO(msgs []agent.Message) []MessageDTO {
	dtos := []MessageDTO{}
	for _, m := range msgs {
		dto := MessageDTO{
			Role:    string(m.Role()),
			Content: m.Content(),
		}
		if agentMessage, ok := m.(*agent.AgentMessage); ok {
			dto.ToolCalls = toolCallsToDTO(agentMessage.ToolCalls())
		}
		dtos = append(dtos, dto)
	}
	return dtos
}

func sessHeaderToDTO(header session.Header) HeaderDTO {
	return HeaderDTO{
		ID:           header.ID(),
		InputTokens:  header.InputTokens(),
		OutputTokens: header.OutputTokens(),
		CreatedAt:    header.CreatedAt(),
		UpdatedAt:    header.UpdatedAt(),
		Extras:       header.Extras(),
	}
}

// Profiles.
type ProfileDTO struct {
	ID           string   `json:"id"`
	Model        string   `json:"model,omitempty"`
	HasMemory    bool     `json:"has_memory,omitempty"`
	Description  string   `json:"description,omitempty"`
	ToolServers  []string `json:"tool_servers,omitempty"`
	SystemPrompt string   `json:"system_prompt,omitempty"`
}

func profileToDto(p profile.Profile) ProfileDTO {
	return ProfileDTO{
		Model:        p.Model(),
		HasMemory:    p.HasMemory(),
		Description:  p.Description(),
		ToolServers:  p.ToolServers(),
		SystemPrompt: p.SystemPrompt(),
	}
}

type ProfilePatchDTO struct {
	Model        *string  `json:"model,omitempty"`
	HasMemory    *bool    `json:"has_memory,omitempty"`
	Description  *string  `json:"description,omitempty"`
	ToolServers  []string `json:"tool_servers,omitempty"`
	SystemPrompt *string  `json:"system_prompt,omitempty"`
}

func profilePatchToDTO(p profile.Patch) ProfilePatchDTO {
	model := p.Model
	hasMemory := p.HasMemory
	description := p.Description
	toolServers := p.ToolServers
	systemPrompt := p.SystemPrompt
	return ProfilePatchDTO{
		Model:        model,
		HasMemory:    hasMemory,
		Description:  description,
		ToolServers:  toolServers,
		SystemPrompt: systemPrompt,
	}
}

func dtoToProfilePatch(id profile.ID, dto ProfilePatchDTO) profile.Patch {
	return profile.Patch{
		ID:           id,
		Description:  dto.Description,
		SystemPrompt: dto.SystemPrompt,
		Model:        dto.Model,
		ToolServers:  dto.ToolServers,
		HasMemory:    dto.HasMemory,
	}
}

// Memory.

type MemoryRecordDTO map[string]string

type MemoryDTO struct {
	Name    string `json:"memory_name"`
	Content string `json:"content"`
}

// Activity.

var _ Validator = ActivityRequestDTO{}

type ActivityRequestDTO struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

func (r ActivityRequestDTO) Validate(_ context.Context) error {
	if r.From.IsZero() {
		return errors.New("from is required")
	}

	if !r.To.IsZero() && r.To.Before(r.From) {
		return errors.New("'to' must be after 'from'")
	}

	return nil
}

type ActivityDTO struct {
	Date    string `json:"date"`
	Content string `json:"content"`
}

// MCP.

type ToolReprDTO map[agent.ToolName]string

type MCPServerDTO struct {
	Config mcp.ServerGatewayConfig `json:"config"`
	Tools  ToolReprDTO             `json:"tools"`
}

type MCPServersDTO map[mcp.ServerID]MCPServerDTO

// Provided tools.

type ProvidedToolResultDTO struct {
	Result []agent.ContentPart `json:"result"`

	// error message for agent
	ErrMessage string `json:"error_message"`
}

func (r ProvidedToolResultDTO) Validate(_ context.Context) error {
	if r.Result == nil {
		return errors.New("result content parts required")
	}
	return nil
}

type ProvidedToolDTO struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Schema      map[string]any `json:"schema,omitempty"`
}

type ProvidedToolServerDTO struct {
	ProvidedTools []ProvidedToolDTO `json:"tools"`
	Instruction   string            `json:"instruction,omitempty"`
}

type ProvidedToolCallDTO struct {
	EventTypeDTO

	Name string         `json:"tool"`
	Args map[string]any `json:"args,omitempty"`

	// link for await result
	ResultID  string `json:"result_id,omitempty"`
	ProfileID string `json:"agent_id"`
	SessionID string `json:"session_id"`
}

// Errors.

type ErrorDTO struct {
	Message string `json:"msg"`
}
