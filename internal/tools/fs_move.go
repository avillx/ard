package tools

import (
	"ard/internal/agent"
	"ard/internal/files"
	"context"
	"fmt"
	"log/slog"
)

var _ rawTool[MoveToolArgs] = (*MoveTool)(nil)

type MoveTool struct {
	storage *files.Storage
}

func NewMoveTool(storage *files.Storage, logger *slog.Logger) *typedTool[MoveToolArgs] {
	return NewTypedTool(&MoveTool{storage: storage}, logger)
}

func (t *MoveTool) Name() agent.ToolName { return "move" }
func (t *MoveTool) Description() string {
	return "Move or rename a file or directory from src to dst"
}

type MoveToolArgs struct {
	Src string `json:"src" jsonschema:"Source path e.g. 'shared/project-x' or 'shared/project-x/README.md'"`
	Dst string `json:"dst" jsonschema:"Destination path 'shared/other-project' or 'shared/other-project/README.md'"`
}

func (t *MoveTool) CallWith(_ context.Context, args MoveToolArgs) ([]agent.ContentPart, error) {
	if err := t.storage.Root().Rename(args.Src, args.Dst); err != nil {
		return nil, mapFSErrs(err)
	}

	msg := fmt.Sprintf("moved %s → %s", args.Src, args.Dst)
	return Result(msg), nil
}
