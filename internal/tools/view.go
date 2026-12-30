package tools

import (
	"ard/internal/agent"
	"ard/internal/files"
	"context"
	"errors"
	"log/slog"
)

const ViewToolServerName = "view"

var _ agent.ToolServer = (*ViewToolServer)(nil)

type ViewToolServer struct {
	*BuildInToolServer
}

func NewViewToolServer(storage *files.Storage, logger *slog.Logger) *ViewToolServer {
	return &ViewToolServer{
		BuildInToolServer: NewBuildInToolServer(
			NewViewTool(storage, logger),
		),
	}
}

var _ rawTool[ViewToolArgs] = (*ViewTool)(nil)

type ViewTool struct {
	storage *files.Storage
}

func NewViewTool(storage *files.Storage, logger *slog.Logger) *typedTool[ViewToolArgs] {
	return NewTypedTool(&ViewTool{storage: storage}, logger)
}

func (t *ViewTool) Name() agent.ToolName { return "view" }

func (t *ViewTool) Description() string {
	return `View an image file by path, supported formats: png, jpeg, webp, bmp`
}

type ViewToolArgs struct {
	Path string `json:"path" jsonschema:"Path to image file, e.g. 'shared/img.png'"`
}

func (t *ViewTool) CallWith(_ context.Context, args ViewToolArgs) ([]agent.ContentPart, error) {
	imageType := detectImageType(args.Path)
	if imageType == "" {
		return nil, agent.NewAgentMistakeError("view supports only image files: png, jpeg, webp, bmp")
	}

	info, err := t.storage.Root().Stat(args.Path)
	if err != nil {
		return nil, mapFSErrs(err)
	}
	if info.IsDir() {
		return nil, agent.NewAgentMistakeError("view expects an image file, got a directory")
	}

	data, err := t.storage.Root().ReadFile(args.Path)
	if err != nil {
		return nil, mapFSErrs(err)
	}

	content, err := agent.NewImageContent(imageType, data)
	if err != nil {
		if errors.Is(err, agent.ErrBadMIMEType) {
			return nil, agent.NewAgentMistakeError(err.Error())
		}
		return nil, err
	}

	return []agent.ContentPart{content}, nil
}
