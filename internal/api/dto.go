package api

import (
	"ard/internal/activity"
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/mcp"
	"ard/internal/model"
	"ard/internal/profile"
	"ard/internal/session"
	"ard/internal/task"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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

type EventResponse struct {
	Type EventType `json:"type"`
}

type CompletionResponse struct {
	EventResponse

	Done      bool               `json:"done"`
	Content   string             `json:"completion"`
	ToolCalls []ToolCallResponse `json:"tool_calls"`
}

type CompletionMistakeResponse struct {
	EventResponse

	Cause string `json:"error"`
}

type ToolErrorResponse struct {
	EventResponse

	Cause    string              `json:"cause"`
	ToolName agent.ToolName      `json:"tool_name"`
	Args     agent.ToolArguments `json:"args"`
}

type ToolResultResponse struct {
	EventResponse

	ID     string              `json:"id"`
	Result []agent.ContentPart `json:"result"`
}

type CompactionResponse struct {
	EventResponse

	Message string `json:"message"`
	Result  string `json:"result"`
}

type LoopExitResponse struct {
	EventResponse

	Cause string `json:"cause,omitempty"`
}

type ToolCallResponse struct {
	ID   string         `json:"id"`
	Name agent.ToolName `json:"tool"`
	Args map[string]any `json:"args"`
}

func toolCallsToResponses(calls []*agent.ToolCall) []ToolCallResponse {
	responses := []ToolCallResponse{}

	for _, c := range slices.Clone(calls) {
		var args map[string]any
		if err := json.Unmarshal(c.Arguments, &args); err != nil {
			args = map[string]any{"invalid_args": string(c.Arguments)}
		}
		responses = append(responses, ToolCallResponse{
			ID:   c.ID,
			Name: c.ToolName,
			Args: args,
		})
	}

	return responses
}

// Chat.

var _ Validator = ChatRequest{}

type ChatRequest struct {
	UserRequest         []agent.ContentPart         `json:"user_request"`
	Logging             bool                        `json:"logging,omitempty"`
	ProvidedToolServers []ProvidedToolServerRequest `json:"tool_servers,omitempty"`
}

func (r ChatRequest) Validate(_ context.Context) error {
	if len(r.UserRequest) == 0 {
		return errors.New("user_request is required")
	}

	return nil
}

func (r ChatRequest) toRequest(
	sessionID session.ID,
	additionalToolServers []agent.ToolServer,
	handler chat.EventHandler,
) chat.Request {
	return chat.Request{
		SessionID:             sessionID,
		UserMessage:           agent.NewUserMessage(r.UserRequest),
		Logging:               r.Logging,
		AdditionalToolServers: additionalToolServers,
		Handler:               handler,
	}
}

// Sessions.

type SessionHeaderResponse struct {
	ID           session.ID     `json:"session_id"`
	InputTokens  int64          `json:"input_tokens"`
	OutputTokens int64          `json:"output_tokens"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	Extras       map[string]any `json:"extras,omitempty"`
	Cause        string         `json:"error,omitempty"`
}

type SessionResponse struct {
	SessionHeaderResponse

	Messages []MessageResponse `json:"messages"`
}

type MessageResponse struct {
	Role      string              `json:"role"`
	Content   []agent.ContentPart `json:"content"`
	ToolCalls []ToolCallResponse  `json:"tool_calls,omitempty"`
}

type SessionCreateRequest struct {
	ProfileID   profile.ID `json:"profile_id,omitempty"`
	Instruction string     `json:"instruction,omitempty"`
}

func messagesToResponses(msgs []agent.Message) []MessageResponse {
	responses := []MessageResponse{}
	for _, m := range msgs {
		response := MessageResponse{
			Role:    string(m.Role()),
			Content: m.Content(),
		}
		if agentMessage, ok := m.(*agent.AgentMessage); ok {
			response.ToolCalls = toolCallsToResponses(agentMessage.ToolCalls())
		}
		responses = append(responses, response)
	}
	return responses
}

func sessionHeaderToResponse(header session.Header) SessionHeaderResponse {
	return SessionHeaderResponse{
		ID:           header.ID(),
		InputTokens:  header.InputTokens(),
		OutputTokens: header.OutputTokens(),
		CreatedAt:    header.CreatedAt(),
		UpdatedAt:    header.UpdatedAt(),
		Extras:       header.Extras(),
	}
}

// Profiles.

type ProfileResponse struct {
	ID           string   `json:"id"`
	Model        string   `json:"model,omitempty"`
	HasMemory    bool     `json:"has_memory,omitempty"`
	Description  string   `json:"description,omitempty"`
	ToolServers  []string `json:"tool_servers,omitempty"`
	SystemPrompt string   `json:"system_prompt,omitempty"`
}

func profileToResponse(p profile.Profile) ProfileResponse {
	return ProfileResponse{
		Model:        p.Model(),
		HasMemory:    p.HasMemory(),
		Description:  p.Description(),
		ToolServers:  p.ToolServers(),
		SystemPrompt: p.SystemPrompt(),
	}
}

type ProfilePatchResponse struct {
	Model        *string  `json:"model,omitempty"`
	HasMemory    *bool    `json:"has_memory,omitempty"`
	Description  *string  `json:"description,omitempty"`
	ToolServers  []string `json:"tool_servers,omitempty"`
	SystemPrompt *string  `json:"system_prompt,omitempty"`
}

func profilePatchToResponse(p profile.Patch) ProfilePatchResponse {
	return ProfilePatchResponse{
		Model:        p.Model,
		HasMemory:    p.HasMemory,
		Description:  p.Description,
		ToolServers:  p.ToolServers,
		SystemPrompt: p.SystemPrompt,
	}
}

type ProfilePatchRequest struct {
	Model        *string  `json:"model,omitempty"`
	HasMemory    *bool    `json:"has_memory,omitempty"`
	Description  *string  `json:"description,omitempty"`
	ToolServers  []string `json:"tool_servers,omitempty"`
	SystemPrompt *string  `json:"system_prompt,omitempty"`
}

func (r ProfilePatchRequest) toPatch(id profile.ID) profile.Patch {
	return profile.Patch{
		ID:           id,
		Description:  r.Description,
		SystemPrompt: r.SystemPrompt,
		Model:        r.Model,
		ToolServers:  r.ToolServers,
		HasMemory:    r.HasMemory,
	}
}

// Memory.

type MemoryRecordResponse map[string]string

type MemoryResponse struct {
	Name    string `json:"memory_name"`
	Content string `json:"content"`
}

// Activity.

var _ Validator = ActivityRequest{}

type ActivityRequest struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

func (r ActivityRequest) Validate(_ context.Context) error {
	if r.From.IsZero() {
		return errors.New("from is required")
	}

	if !r.To.IsZero() && r.To.Before(r.From) {
		return errors.New("'to' must be after 'from'")
	}

	return nil
}

type ActivityResponse struct {
	Date    string `json:"date"`
	Content string `json:"content"`
}

var _ Validator = ActivityConfigRequest{}

type ActivityConfigRequest struct {
	Enabled   bool   `json:"enabled"`
	Interval  int64  `json:"interval"`
	ModelName string `json:"model"`
}

func (r ActivityConfigRequest) Validate(_ context.Context) error {
	if r.Interval <= 0 {
		return errors.New("interval must be greater than zero")
	}

	return nil
}

func (r ActivityConfigRequest) toConfig() activity.Config {
	return activity.Config{
		Enabled:   r.Enabled,
		Interval:  r.Interval,
		ModelName: r.ModelName,
	}
}

// Tasks.

var _ Validator = TaskCreateRequest{}

type TaskCreateRequest struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Profile     profile.ID `json:"profile"`
	Schedule    string     `json:"schedule"`
	Request     string     `json:"request"`
	Oneshot     bool       `json:"oneshot"`
}

func (r TaskCreateRequest) Validate(_ context.Context) error {
	if r.Name == "" {
		return errors.New("name is required")
	}

	if r.Description == "" {
		return errors.New("description is required")
	}

	if r.Profile == "" {
		return errors.New("profile is required")
	}

	if r.Schedule == "" {
		return errors.New("schedule is required")
	}

	if r.Request == "" {
		return errors.New("request is required")
	}

	return nil
}

func (r TaskCreateRequest) toConfig() task.Config {
	return task.Config{
		Name:        r.Name,
		Description: r.Description,
		Profile:     r.Profile,
		Reglament:   r.Schedule,
		Request:     r.Request,
		Oneshot:     r.Oneshot,
	}
}

type TaskPatchRequest struct {
	Name        *string     `json:"name,omitempty"`
	Description *string     `json:"description,omitempty"`
	Profile     *profile.ID `json:"profile,omitempty"`
	Schedule    *string     `json:"schedule,omitempty"`
	Request     *string     `json:"request,omitempty"`
	Oneshot     *bool       `json:"oneshot,omitempty"`
}

func (r TaskPatchRequest) toPatch() task.Patch {
	return task.Patch{
		Name:        r.Name,
		Description: r.Description,
		Profile:     r.Profile,
		Reglament:   r.Schedule,
		Request:     r.Request,
		Oneshot:     r.Oneshot,
	}
}

// Providers.

var _ Validator = ProviderCreateRequest{}

type ProviderCreateRequest struct {
	Name         model.ProviderID        `json:"name"`
	BaseURL      string                  `json:"base_url"`
	KeyReference string                  `json:"key_ref"`
	APIType      model.APIType           `json:"api_type"`
	Models       map[string]model.Config `json:"models"`
}

func (r ProviderCreateRequest) Validate(_ context.Context) error {
	if r.Name == "" {
		return model.ErrEmptyProviderName
	}

	if r.BaseURL == "" {
		return model.ErrBaseURLRequired
	}

	return nil
}

func (r ProviderCreateRequest) toProviderConfig() model.ProviderConfig {
	return model.ProviderConfig{
		Name:         r.Name,
		BaseURL:      r.BaseURL,
		KeyReference: r.KeyReference,
		APIType:      r.APIType,
		Models:       r.Models,
	}
}

var _ Validator = ProviderPatchRequest{}

type ProviderPatchRequest struct {
	Name         *model.ProviderID `json:"name"`
	BaseURL      *string           `json:"base_url"`
	KeyReference *string           `json:"key_ref"`
	APIType      *model.APIType    `json:"api_type"`
}

func (r ProviderPatchRequest) Validate(_ context.Context) error {
	if r.Name != nil && *r.Name == "" {
		return model.ErrEmptyProviderName
	}

	if r.BaseURL != nil && *r.BaseURL == "" {
		return fmt.Errorf("provider base url is blank: %w", model.ErrBaseURLRequired)
	}

	return nil
}

func (r ProviderPatchRequest) toProviderConfigPatch() model.ProviderConfigPatch {
	return model.ProviderConfigPatch{
		Name:         r.Name,
		BaseURL:      r.BaseURL,
		KeyReference: r.KeyReference,
		APIType:      r.APIType,
	}
}

type ModelConfigRequest map[string]any

func (r ModelConfigRequest) toConfig() model.Config {
	return model.Config(r)
}

// MCP.

var _ Validator = MCPConnectRequest{}

type MCPConnectRequest struct {
	HTTPGateway    *HTTPGatewayRequest    `json:"http_gateway,omitempty"`
	CommandGateway *CommandGatewayRequest `json:"command_gateway,omitempty"`
}

type HTTPGatewayRequest struct {
	URL   string `json:"url"`
	Token string `json:"token,omitempty"`
}

type CommandGatewayRequest struct {
	Command string            `json:"command"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

func (r MCPConnectRequest) Validate(_ context.Context) error {
	if r.HTTPGateway == nil && r.CommandGateway == nil {
		return errors.New("at least one gateway must be specified")
	}

	if r.HTTPGateway != nil && r.CommandGateway != nil {
		return errors.New("expected only one gateway, specified both")
	}

	if r.HTTPGateway != nil && r.HTTPGateway.URL == "" {
		return errors.New("http_gateway requires url")
	}

	if r.CommandGateway != nil && r.CommandGateway.Command == "" {
		return errors.New("command_gateway requires command")
	}

	return nil
}

func (r MCPConnectRequest) toServerGatewayConfig() mcp.ServerGatewayConfig {
	cfg := mcp.ServerGatewayConfig{}

	if r.HTTPGateway != nil {
		cfg.HTTPGateway = &mcp.HTTPGatewayConfig{
			URL:   r.HTTPGateway.URL,
			Token: r.HTTPGateway.Token,
		}
	}

	if r.CommandGateway != nil {
		cfg.CommandGateway = &mcp.CommandGatewayConfig{
			Command: r.CommandGateway.Command,
			Args:    r.CommandGateway.Args,
			Env:     r.CommandGateway.Env,
		}
	}

	return cfg
}

type ToolReprResponse map[agent.ToolName]string

type MCPServerResponse struct {
	Config mcp.ServerGatewayConfig `json:"config"`
	Tools  ToolReprResponse        `json:"tools"`
}

type MCPServersResponse map[mcp.ServerID]MCPServerResponse

// Provided tools.

var _ Validator = ProvidedToolResultRequest{}

type ProvidedToolResultRequest struct {
	Result []agent.ContentPart `json:"result"`

	// error message for agent
	ErrMessage string `json:"error_message"`
}

func (r ProvidedToolResultRequest) Validate(_ context.Context) error {
	if r.Result == nil {
		return errors.New("result content parts required")
	}

	return nil
}

type ProvidedToolRequest struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Schema      map[string]any `json:"schema,omitempty"`
}

type ProvidedToolServerRequest struct {
	ProvidedTools []ProvidedToolRequest `json:"tools"`
	Instruction   string                `json:"instruction,omitempty"`
}

type ProvidedToolCallResponse struct {
	EventResponse

	Name agent.ToolName `json:"tool"`
	Args map[string]any `json:"args,omitempty"`

	// link for awaiting result
	ResultID  string `json:"result_id,omitempty"`
	ProfileID string `json:"agent_id"`
	SessionID string `json:"session_id"`
}
