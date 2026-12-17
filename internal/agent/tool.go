package agent

import (
	"context"
	"errors"
)

var ErrToolServerIsNotExist = errors.New("tool server is not exist")

type ToolName string

type ToolRegistry interface {
	ToolServers(...string) ([]ToolServer, error)
	Connect(string, ToolServer) error
	Disconnect(serverName string)
}

type ToolServer interface {
	Tools() []Tool
}

type Tool interface {
	Name() ToolName
	Description() string
	Schema() map[string]any
	Call(context.Context, ToolArguments) ([]ContentPart, error)
}
