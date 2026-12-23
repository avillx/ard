package tools

import (
	"ard/internal/agent"
	"ard/internal/profile"
	"ard/internal/session"
	"ard/internal/subagent"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

const CallAgentToolServerName = "agent"

type CallAgentToolServer struct {
	*BuildInToolServer

	logger      *slog.Logger
	profilesSvc *profile.Service
}

func NewCallAgentToolServer(
	s *subagent.Service,
	profilesSvc *profile.Service,
	logger *slog.Logger,
) *CallAgentToolServer {
	return &CallAgentToolServer{
		profilesSvc: profilesSvc,
		logger:      logger.WithGroup("call_agent_tool"),
		BuildInToolServer: NewBuildInToolServer(
			&CallAgentTool{
				subagentSvc: s,
			},
		),
	}
}

func (t *CallAgentToolServer) Instruction() string {
	const instruction = `## Call Agents:
You can call sub agent for delegateing task. To agent with diffirent capabilities.
Sub agents is your side instance with clean context,
Do it when operation too complex (5+ toolcalls).
Request should be exhaustive: e.g. task, details, context and expected result.
You can manage it sessions.
Leave session_id blank and specify profile_id for create session
Specify session_id and leave profile_id blank for request to aleady exist session
You CAN set TODO's for agent. TODO's is list of requred steps to perform operation.
Todo is optional; Set it only when point is required and agent must do it.
`

	profiles, err := t.profilesSvc.All()
	if err != nil {
		t.logger.Error("call agent tool", "error", "can't gather agents")
		return ""
	}

	var sb strings.Builder

	fmt.Fprintf(&sb, "%s\n\n", instruction)
	fmt.Fprintf(&sb, "Profiles:\n")
	for _, p := range profiles {
		// Base profile for profile managmet by user. Agent should not be in context.
		// replace 'base' id to `default` it's ok.
		pID := p.ID()
		if pID == profile.BaseProfileID {
			pID = profile.DefaultProfileID
		}
		fmt.Fprintf(&sb, "- id: %s\n", string(pID))
		fmt.Fprintf(&sb, "  description: %s\n", p.Description())
		fmt.Fprintf(&sb, "  tools: %s\n\n", strings.Join(p.ToolServers(), ", "))
	}

	return sb.String()
}

type CallAgentTool struct {
	subagentSvc *subagent.Service
}

// a sub agent works autonomously, so it gets a generous deadline.
const subAgentCallTimeout = 10 * time.Minute

func (t *CallAgentTool) Name() agent.ToolName {
	return "call_agent"
}

func (t *CallAgentTool) Description() string {
	return "Ask question or delegate a task to sub agent"
}

func (t *CallAgentTool) TimeOut() time.Duration {
	return subAgentCallTimeout
}

func (t *CallAgentTool) Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"profile_id": map[string]any{
				"type": "string",
				"description": "Target agent profile ID. Required for a new session; " +
					"not required for request to already exist session",
			},
			"session_id": map[string]any{
				"type":        "string",
				"description": "Id of agent session, leave it blank for create new session",
			},
			"request": map[string]any{
				"type":        "string",
				"description": "Ask or question for agent",
			},
			"todos": map[string]any{
				"type":        "array",
				"description": "List of mandatory, sequential todos. Sub agent will follow it",
				"items":       map[string]any{"type": "string"},
				"minItems":    1,
			},
		},
		"required": []string{"request"},
	}
}

func (t *CallAgentTool) Call(ctx context.Context, rawArgs agent.ToolArguments) ([]agent.ContentPart, error) {
	args, err := UnwrapArgs[struct {
		ProfileID profile.ID `json:"profile_id"`
		Request   string     `json:"request"`
		SessionID session.ID `json:"session_id"`
		Todos     []string   `json:"todos"`
	}](rawArgs)
	if err != nil {
		return nil, err
	}

	res, err := t.subagentSvc.Call(
		ctx,
		args.SessionID,
		args.ProfileID,
		args.Request,
		args.Todos,
	)
	if err != nil {
		switch {
		case errors.Is(err, subagent.ErrSelfSessionAsSubAgent):
			return nil, agent.NewAgentMistakeErrorf(
				"session %q is already your current session. This session id is not allowed",
				args.SessionID,
			)
		case errors.Is(err, subagent.ErrProfileSpecified):
			return nil, agent.NewAgentMistakeErrorf("profile %q: %v", args.ProfileID, err)
		case errors.Is(err, subagent.ErrProfileOrSessIDRequired):
			explanation := "set profile ID for create a new session or specify id of aleady existed session"
			return nil, agent.NewAgentMistakeErrorf("%v: %s", err, explanation)
		case errors.Is(err, session.ErrSessionNotExist):
			return nil, agent.NewAgentMistakeErrorf("session %q: %v", args.SessionID, err)
		case errors.Is(err, profile.ErrProfileIsNotExist):
			return nil, agent.NewAgentMistakeErrorf("profile %q: %v", args.ProfileID, err)
		default:
			return nil, err
		}
	}

	return Result(res), nil
}
