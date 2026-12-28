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
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	SubAgentToolServerName = "agent"
	// a sub agent works autonomously, so it gets a generous deadline.
	subAgentCallTimeout = 10 * time.Minute
)

type SubAgentToolServer struct {
	*BuildInToolServer

	profilesOrigin profile.Origin
	logger         *slog.Logger
}

func NewSubAgentToolServer(
	s *subagent.Service,
	profilesOrigin profile.Origin,
	logger *slog.Logger,
) *SubAgentToolServer {
	return &SubAgentToolServer{
		profilesOrigin: profilesOrigin,
		BuildInToolServer: NewBuildInToolServer(
			&SubAgentTool{
				subagentSvc:     s,
				allowedProfiles: []string{},
			},
		),
		logger: logger.WithGroup("call_agent_tool"),
	}
}

func (t *SubAgentToolServer) Instruction() string {
	const instruction = `## Sub Agents:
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

	profiles, err := t.profilesOrigin.All()
	if err != nil {
		t.logger.Error("sub agent tool", "error", "can't gather profiles")
		return ""
	}
	for _, t := range t.tools {
		// Side effect. Reason: prevent second profiles read in tool
		// and keep one point of sync here.
		if profiled, ok := t.(interface{ setAllowedProfiles([]profile.Profile) }); ok {
			profiled.setAllowedProfiles(profiles)
		}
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

type SubAgentTool struct {
	subagentSvc     *subagent.Service
	allowedProfiles []string

	mu sync.Mutex
}

func (t *SubAgentTool) setAllowedProfiles(profiles []profile.Profile) {
	t.mu.Lock()
	defer t.mu.Unlock()

	profileIDs := []string{}
	for _, p := range profiles {
		profileIDs = append(profileIDs, string(p.ID()))
	}

	// delete base cause agent should use default over base
	profileIDs = slices.DeleteFunc(profileIDs, func(s string) bool {
		return s == string(profile.BaseProfileID)
	})
	profileIDs = append(profileIDs, string(profile.DefaultProfileID))

	// it's set in any case, expected idempotence
	slices.Sort(profileIDs)
	t.allowedProfiles = profileIDs
}

func (t *SubAgentTool) Name() agent.ToolName {
	return "sub_agent"
}

func (t *SubAgentTool) Description() string {
	return "Ask question or delegate a task to sub agent"
}

func (t *SubAgentTool) TimeOut() time.Duration {
	return subAgentCallTimeout
}

func (t *SubAgentTool) Schema() map[string]any {
	t.mu.Lock()
	defer t.mu.Unlock()

	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"profile_id": map[string]any{
				"type": "string",
				"description": "Target agent profile ID. Required for a new session; " +
					"not required for request to already exist session",
				"enum": t.allowedProfiles,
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

func (t *SubAgentTool) Call(ctx context.Context, rawArgs agent.ToolArguments) ([]agent.ContentPart, error) {
	args, err := UnwrapArgs[struct {
		ProfileID profile.ID `json:"profile_id"`
		Request   string     `json:"request"`
		SessionID session.ID `json:"session_id"`
		Todos     []string   `json:"todos"`
	}](rawArgs)
	if err != nil {
		return nil, err
	}

	res, err := t.subagentSvc.Call(ctx, args.SessionID, args.ProfileID, args.Request, args.Todos)
	if err != nil {
		switch {
		// profile or session is required, Recive nothing.
		case errors.Is(err, subagent.ErrProfileOrSessIDRequired):
			explanation := "set profile ID for create a new session or specify id of aleady existed session"
			err = agent.NewAgentMistakeErrorf("%v: %s", err, explanation)

		// errors with profile
		case errors.Is(err, profile.ErrProfileIsNotExist),
			errors.Is(err, subagent.ErrProfileSpecified):
			err = agent.NewAgentMistakeErrorf("profile %q: %v", args.ProfileID, err)

		// errors with session
		case errors.Is(err, subagent.ErrNotASubAgentSession),
			errors.Is(err, subagent.ErrNotAllowedSession),
			errors.Is(err, subagent.ErrSelfSessionAsSubAgent),
			errors.Is(err, session.ErrSessionNotExist):
			err = agent.NewAgentMistakeErrorf("session %q: %v", args.SessionID, err)
		}
		return nil, err
	}

	return Result(res), nil
}
