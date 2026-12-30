package api

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"context"
	"encoding/json"
)

var (
	_ agent.ToolServer    = (*ProvidedToolServer)(nil)
	_ chat.ToolInstructor = (*ProvidedToolServer)(nil)
)

type ProvidedToolServer struct {
	tools       []agent.Tool
	instruction string
}

func NewProvidedToolServers(
	s *Stream,
	providedToolServers []ProvidedToolServerRequest,
	waiterRegister ResultWaiterRegister,
) []agent.ToolServer {
	toolServers := []agent.ToolServer{}

	for _, tsReq := range providedToolServers {
		providedTools := []agent.Tool{}
		for _, toolReq := range tsReq.ProvidedTools {
			t := NewProvidedTool(s, toolReq, waiterRegister)
			providedTools = append(providedTools, t)
		}

		// produce ts
		toolServers = append(toolServers, &ProvidedToolServer{
			tools:       providedTools,
			instruction: tsReq.Instruction,
		})
	}

	return toolServers
}

func (s *ProvidedToolServer) Instruction() string { return s.instruction }
func (s *ProvidedToolServer) Tools() []agent.Tool { return s.tools }

var _ agent.Tool = (*ProvidedTool)(nil)

type ResultWaiterRegister interface {
	Register() (string, chan ProvidedToolResultRequest, func())
}

type ProvidedTool struct {
	name           agent.ToolName
	description    string
	scheme         map[string]any
	stream         *Stream
	waiterRegister ResultWaiterRegister
}

func NewProvidedTool(
	s *Stream,
	req ProvidedToolRequest,
	waiterRegister ResultWaiterRegister,
) *ProvidedTool {
	return &ProvidedTool{
		name:           agent.ToolName(req.Name),
		description:    req.Description,
		scheme:         req.Schema,
		stream:         s,
		waiterRegister: waiterRegister,
	}
}
func (t *ProvidedTool) Name() agent.ToolName   { return t.name }
func (t *ProvidedTool) Description() string    { return t.description }
func (t *ProvidedTool) Schema() map[string]any { return t.scheme }

func (t *ProvidedTool) Call(ctx context.Context, args agent.ToolArguments) ([]agent.ContentPart, error) {
	var parsedArgs map[string]any

	if args != nil {
		if err := json.Unmarshal(args, &parsedArgs); err != nil {
			return nil, agent.NewAgentMistakeError("invalid parameters, broken json")
		}
	}

	// agentID and sessID guaranteed, so no need to check it
	profileID, _ := chat.ProfileIDFromContext(ctx)
	sessionID, _ := chat.SessionIDFromContext(ctx)

	// ID sent to gateway to await a response
	resultID, resultSink, releaseCh := t.waiterRegister.Register()
	defer releaseCh()

	t.stream.send(ProvidedToolCallResponse{
		Type:      ProvidedCall,
		ResultID:  resultID,
		Name:      t.name,
		Args:      parsedArgs,
		ProfileID: string(profileID),
		SessionID: string(sessionID),
	})

	// await result
	ctx, cancel := context.WithTimeout(ctx, providedToolResponseTimeout)
	defer cancel()

	var response ProvidedToolResultRequest
	select {
	case <-ctx.Done():
		msg := "timeout exceeded, if tool can work longer than 30s - system will drop this toolcall after 30s anyway"
		return nil, agent.NewAgentMistakeError(msg)
	case response = <-resultSink:
	}

	if response.ErrMessage != "" {
		return nil, agent.NewAgentMistakeError(response.ErrMessage)
	}

	return response.Result, nil
}
