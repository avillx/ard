package mcp

import (
	"ard/internal/agent"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// Is not a actual errors, no sense to create a sentinel errors,
	// messages for agent is enough.
	AudioIsNotSupported = "MCP server respond with audio, but it not supported"
	NullResource        = "MCP server respond with empty resource"
	CantRepresentLink   = "MCP server respond with Resource link, can't represent"

	FileURIPrefix = "file:///"
)

var _ agent.Tool = (*mcpTool)(nil)

type FileSink interface {
	SaveFile(string, []byte) (string, error)
}

type mcpTool struct {
	name        agent.ToolName
	description string
	schema      map[string]any
	session     *mcpsdk.ClientSession
	fileSink    FileSink
}

func NewMCPTool(fileSink FileSink, tool *mcpsdk.Tool, session *mcpsdk.ClientSession) *mcpTool {
	return &mcpTool{
		name:        agent.ToolName(tool.Name),
		description: tool.Description,
		schema:      schemaProperties(tool.InputSchema),
		session:     session,
		fileSink:    fileSink,
	}
}

func (t *mcpTool) Name() agent.ToolName   { return t.name }
func (t *mcpTool) Description() string    { return t.description }
func (t *mcpTool) Schema() map[string]any { return t.schema }
func (t *mcpTool) Call(ctx context.Context, args agent.ToolArguments) ([]agent.ContentPart, error) {
	var m map[string]any
	if err := json.Unmarshal(args, &m); err != nil {
		return nil, fmt.Errorf("mcp tool %s: %w", t.name, err)
	}

	toolCallResult, err := t.session.CallTool(ctx, &mcpsdk.CallToolParams{
		Name:      string(t.name),
		Arguments: m,
	})
	if err != nil {
		return nil, fmt.Errorf("mcp tool %s: %w", t.name, err)
	}

	result := []agent.ContentPart{}
	for _, c := range toolCallResult.Content {
		switch tc := c.(type) {
		case *mcpsdk.EmbeddedResource:
			if tc.Resource == nil {
				result = append(result, agent.NewContent(NullResource)...)
				continue
			}
			result = append(result, agent.NewContent(tc.Resource.Text)...)
			if len(tc.Resource.Blob) == 0 {
				continue
			}
			uri, _ := strings.CutPrefix(tc.Resource.URI, FileURIPrefix)
			savedPath, err := t.fileSink.SaveFile(uri, tc.Resource.Blob)
			if err != nil {
				return nil, fmt.Errorf("MCP server send file data, save failed: %w", err)
			}
			msg := fmt.Sprintf("File saved to: %s", savedPath)
			result = append(result, agent.NewContent(msg)...)

		case *mcpsdk.ResourceLink:
			var msg string
			marshaled, err := json.MarshalIndent(tc, "", "	")
			if err != nil {
				msg = fmt.Sprintf("%s: %v", CantRepresentLink, err)
			} else {
				msg = string(marshaled)
			}
			result = append(result, agent.NewContent(msg)...)

		case *mcpsdk.ImageContent:
			mimeType := agent.AllowedMIME(tc.MIMEType)
			contentPart, err := agent.NewImageContent(mimeType, tc.Data)
			if err != nil {
				contentPart.Text = fmt.Sprintf("bad content: %v", err)
			}
			result = append(result, contentPart)

		case *mcpsdk.AudioContent:
			result = append(result, agent.NewContent(AudioIsNotSupported)...)

		case *mcpsdk.TextContent:
			result = append(result, agent.NewContent(tc.Text)...)
		}
	}
	return result, toolCallResult.GetError()
}

func schemaProperties(raw any) map[string]any {
	m, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	return m
}
