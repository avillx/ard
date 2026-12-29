package api

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"context"
	"encoding/json"
)

var _ agent.ToolServer = (*ProvidedToolServer)(nil)

type ProvidedToolServer struct {
	tools []agent.Tool
}

func (s *ProvidedToolServer) Tools() []agent.Tool {
	return s.tools
}

var _ chat.ToolInstructer = (*ProvidedToolServerInstructed)(nil)

type ProvidedToolServerInstructed struct {
	ProvidedToolServer

	instuction string
}

func (s *ProvidedToolServerInstructed) Instruction() string {
	return s.instuction
}

var _ agent.Tool = (*ProvidedTool)(nil)

type ProvidedTool struct {
	name        string
	description string
	scheme      map[string]any
	stream      *Stream

	// URL safe unique id
	id       string
	resultCh chan ProvidedToolResultRequest
}

func NewProvidedTool(
	registredID string,
	s *Stream,
	req ProvidedToolRequest,
	ch chan ProvidedToolResultRequest,
) *ProvidedTool {
	return &ProvidedTool{
		name:        req.Name,
		description: req.Description,
		scheme:      req.Schema,
		id:          registredID,
		stream:      s,
		resultCh:    ch,
	}
}
func (t *ProvidedTool) Name() agent.ToolName   { return agent.ToolName(t.name) }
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

	ctx, cancel := context.WithTimeout(ctx, providedToolResponseTimeout)
	defer cancel()

	t.stream.send(ProvidedToolCallResponse{
		Type:      ProvidedCall,
		Name:      t.name,
		Args:      parsedArgs,
		ResultID:  t.id,
		ProfileID: string(profileID),
		SessionID: string(sessionID),
	})

	// await result

	select {
	case <-ctx.Done():
		msg := "timeout exceed, if tool can work longer than 30s - system anyway drop this toolcall after 30s"
		return nil, agent.NewAgentMistakeError(msg)
	case res := <-t.resultCh:

		var agentErrMsg error
		if res.ErrMessage != "" {
			agentErrMsg = agent.NewAgentMistakeError(res.ErrMessage)
		}

		return res.Result, agentErrMsg
	}
}
