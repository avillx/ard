package files

import (
	"ard/internal/agent"
	"encoding/json"
	"fmt"
)

type ContentPartDTO struct {
	Text  string `json:"text"`
	Image string `json:"image"`
}

func (dto *ContentPartDTO) fromContentPart(part agent.ContentPart) {
	dto.Text = part.Text
	dto.Image = part.ImageURL
}

func (dto *ContentPartDTO) toContentPart() agent.ContentPart {
	return agent.ContentPart{
		Text:     dto.Text,
		ImageURL: dto.Image,
	}
}

type ToolCallDTO struct {
	ID   string          `json:"id"`
	Tool agent.ToolName  `json:"tool"`
	Args json.RawMessage `json:"args"`
}

func (dto *ToolCallDTO) fromToolCall(call *agent.ToolCall) {
	dto.ID = call.ID
	dto.Tool = call.ToolName
	dto.Args = json.RawMessage(call.Arguments)
}

func (dto *ToolCallDTO) toToolCall() *agent.ToolCall {
	return agent.NewToolCall(dto.ID, dto.Tool, agent.ToolArguments(dto.Args))
}

type MessageDTO struct {
	Role      string           `json:"role"`
	Content   []ContentPartDTO `json:"content"`
	ToolCalls []ToolCallDTO    `json:"tool_calls,omitempty"`
	CallID    string           `json:"call_id,omitempty"`
}

func (dto *MessageDTO) fromMessage(msg agent.Message) {
	dto.Role = string(msg.Role())
	dto.Content = contentPartsToDTO(msg.Content())

	switch typed := msg.(type) {
	case *agent.AgentMessage:
		dto.ToolCalls = toolCallsToDTO(typed.ToolCalls())
	case *agent.ToolResultMessage:
		dto.CallID = typed.ToolCallID()
	}
}

func (dto *MessageDTO) toMessage() (agent.Message, error) {
	content := contentPartsFromDTO(dto.Content)

	switch dto.Role {
	case string(agent.UserMessageRole):
		return agent.NewUserMessage(content), nil

	case string(agent.SystemMessageRole):
		return agent.NewSystemMessage(content), nil

	case string(agent.AgentMessageRole):
		return agent.NewAgentMessage(content, toolCallsFromDTO(dto.ToolCalls)), nil

	case string(agent.ToolMessageRole):
		return agent.NewToolResultMessage(agent.NewToolResult(dto.CallID, content)), nil

	default:
		return nil, fmt.Errorf("unknown role: %s", dto.Role)
	}
}

func contentPartsToDTO(parts []agent.ContentPart) []ContentPartDTO {
	dtos := make([]ContentPartDTO, len(parts))
	for i, part := range parts {
		dtos[i].fromContentPart(part)
	}
	return dtos
}

func contentPartsFromDTO(dtos []ContentPartDTO) []agent.ContentPart {
	parts := make([]agent.ContentPart, len(dtos))
	for i, dto := range dtos {
		parts[i] = dto.toContentPart()
	}
	return parts
}

func toolCallsToDTO(calls []*agent.ToolCall) []ToolCallDTO {
	dtos := make([]ToolCallDTO, 0, len(calls))
	for _, call := range calls {
		var dto ToolCallDTO
		dto.fromToolCall(call)
		dtos = append(dtos, dto)
	}
	return dtos
}

func toolCallsFromDTO(dtos []ToolCallDTO) []*agent.ToolCall {
	calls := make([]*agent.ToolCall, len(dtos))
	for i, dto := range dtos {
		calls[i] = dto.toToolCall()
	}
	return calls
}

func messagesToDTO(msgs []agent.Message) []MessageDTO {
	dtos := make([]MessageDTO, len(msgs))
	for i, msg := range msgs {
		dtos[i].fromMessage(msg)
	}
	return dtos
}

func messagesFromDTO(dtos []MessageDTO) ([]agent.Message, error) {
	msgs := make([]agent.Message, len(dtos))
	for i, dto := range dtos {
		msg, err := dto.toMessage()
		if err != nil {
			return nil, err
		}
		msgs[i] = msg
	}
	return msgs, nil
}
