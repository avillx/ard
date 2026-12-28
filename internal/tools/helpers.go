package tools

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/profile"
	"ard/internal/session"
	"context"
)

var _ agent.ToolServer = (*BuildInToolServer)(nil)

type BuildInToolServer struct {
	tools []agent.Tool
}

func NewBuildInToolServer(tools ...agent.Tool) *BuildInToolServer {
	return &BuildInToolServer{
		tools: tools,
	}
}

func (s *BuildInToolServer) Tools() []agent.Tool { return s.tools }

func MustProfileID(ctx context.Context) profile.ID {
	id, _ := chat.ProfileIDFromContext(ctx)
	return id
}

func MustSessionID(ctx context.Context) session.ID {
	sessionID, _ := chat.SessionIDFromContext(ctx)
	return sessionID
}

func Result[T string | []agent.ContentPart](res T) []agent.ContentPart {
	return agent.NewContent(res)
}
