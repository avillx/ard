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
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
)

const (
	SubAgentToolServerName = "agent"
	// a sub agent works autonomously, so it gets a generous deadline.
	subAgentCallTimeout = 10 * time.Minute
)

type SubAgentToolServer struct {
	*BuildInToolServer

	subAgentTool   *SubAgentTool
	profilesOrigin profile.Origin
	logger         *slog.Logger
}

func NewSubAgentToolServer(
	s SubAgentCaller,
	profilesOrigin profile.Origin,
	logger *slog.Logger,
) *SubAgentToolServer {
	toolLogger := logger.WithGroup("sub_agent_tool")

	subAgentTool := &SubAgentTool{
		subAgentCaller:  s,
		allowedProfiles: []string{},
	}

	return &SubAgentToolServer{
		subAgentTool:   subAgentTool,
		profilesOrigin: profilesOrigin,
		BuildInToolServer: NewBuildInToolServer(
			NewTypedToolWithTimeout(subAgentTool, subAgentCallTimeout, toolLogger),
		),
		logger: toolLogger,
	}
}

func (t *SubAgentToolServer) Instruction() string {
	const instruction = `## Sub Agents:
You can call sub agent for delegating task. To agent with different capabilities.
Sub agents is your side instance with clean context,
Do it when operation too complex (5+ toolcalls).
Request should be exhaustive: e.g. task, details, context and expected result.
You can manage it sessions.
Leave session_id blank and specify profile_id for create session
Specify session_id and leave profile_id blank for request to already exist session
You CAN set TODO's for agent. TODO's is list of required steps to perform operation.
Todo is optional; Set it only when point is required and agent must do it.
`

	profiles, err := t.profilesOrigin.All()
	if err != nil {
		t.logger.Error("sub agent tool", "error", "can't gather profiles")
		return ""
	}

	// Side effect. Reason: prevent second profiles read in tool
	// and keep one point of sync here.
	t.subAgentTool.setAllowedProfiles(profiles)

	var sb strings.Builder

	fmt.Fprintf(&sb, "%s\n\n", instruction)
	fmt.Fprintf(&sb, "Profiles:\n")
	for _, p := range profiles {
		// Base profile for profile management by user. Agent should not be in context.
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

var _ rawTool[SubAgentToolArgs] = (*SubAgentTool)(nil)

type SubAgentCaller interface {
	Call(context.Context, session.ID, profile.ID, string, []string) (string, error)
}

type SubAgentTool struct {
	subAgentCaller  SubAgentCaller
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

func (t *SubAgentTool) TypesSchemas() map[reflect.Type]*jsonschema.Schema {
	t.mu.Lock()
	defer t.mu.Unlock()

	profiles := make([]any, 0, len(t.allowedProfiles))
	for _, id := range t.allowedProfiles {
		profiles = append(profiles, id)
	}

	return map[reflect.Type]*jsonschema.Schema{
		reflect.TypeFor[profile.ID](): {
			Type: "string",
			Enum: profiles,
		},
	}
}

type SubAgentToolArgs struct {
	ProfileID profile.ID `json:"profile_id,omitempty" jsonschema:"Target agent profile ID. Required for a new session; not required for request to already exist session"`
	SessionID session.ID `json:"session_id,omitempty" jsonschema:"Id of agent session, leave it blank for create new session"`
	Request   string     `json:"request"              jsonschema:"Ask or question for agent"`
	Todos     []string   `json:"todos,omitempty"      jsonschema:"List of mandatory, sequential todos. Sub agent will follow it"`
}

func (t *SubAgentTool) CallWith(ctx context.Context, args SubAgentToolArgs) ([]agent.ContentPart, error) {
	res, err := t.subAgentCaller.Call(ctx, args.SessionID, args.ProfileID, args.Request, args.Todos)
	if err != nil {
		switch {
		// profile or session is required, Receive nothing.
		case errors.Is(err, subagent.ErrProfileOrSessIDRequired):
			explanation := "set profile ID for create a new session or specify id of already existed session"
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
