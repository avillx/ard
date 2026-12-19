package mcp

import (
	"ard/internal/agent"
	"encoding/json"
	"fmt"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func mcptoolToInternal(fileSink FileSink, tool *mcpsdk.Tool, session *mcpsdk.ClientSession) *mcpTool {
	return &mcpTool{
		name:        agent.ToolName(tool.Name),
		description: tool.Description,
		schema:      schemaProperties(tool.InputSchema),
		session:     session,
		fileSink:    fileSink,
	}
}

func schemaProperties(raw any) map[string]any {
	m, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	return m
}

const (
	AudioIsNotSupported = "MCP server respond with audio, but it not supported"
	NullResource        = "MCP server respond with empty resource"
	FileURIPrefix       = "file:///"
)

type FileSink interface {
	SaveFile(string, []byte) (string, error)
}

func toResult(fileSink FileSink, content *mcpsdk.CallToolResult) ([]agent.ContentPart, error) {
	internalContent := []agent.ContentPart{}
	for _, c := range content.Content {
		switch tc := c.(type) {
		case *mcpsdk.EmbeddedResource:
			if tc.Resource == nil {
				internalContent = append(internalContent, agent.NewContent(NullResource)...)
				continue
			}
			if len(tc.Resource.Blob) > 0 {
				uri, _ := strings.CutPrefix(tc.Resource.URI, FileURIPrefix)
				savedPath, err := fileSink.SaveFile(uri, tc.Resource.Blob)
				if err != nil {
					return nil, fmt.Errorf("MCP server send file data, save failed: %w", err)
				}
				msg := fmt.Sprintf("File saved to: %s", savedPath)
				internalContent = append(internalContent, agent.NewContent(msg)...)
			}
			internalContent = append(internalContent, agent.NewContent(tc.Resource.Text)...)

		case *mcpsdk.ResourceLink:
			var msg string
			marshaled, err := json.MarshalIndent(tc, "", "	")
			if err != nil {
				msg = fmt.Sprintf("MCP server respond with Resource link, can't represent: %v", err)
			} else {
				msg = string(marshaled)
			}
			internalContent = append(internalContent, agent.NewContent(msg)...)

		case *mcpsdk.ImageContent:
			mimeType := agent.AllowedMIME(tc.MIMEType)
			contentPart, err := agent.NewImageContent(mimeType, tc.Data)
			if err != nil {
				contentPart.Text = fmt.Sprintf("bad content: %v", err)
			}
			internalContent = append(internalContent, contentPart)

		case *mcpsdk.AudioContent:
			internalContent = append(internalContent, agent.NewContent(AudioIsNotSupported)...)

		case *mcpsdk.TextContent:
			internalContent = append(internalContent, agent.NewContent(tc.Text)...)
		}
	}
	return internalContent, content.GetError()
}
