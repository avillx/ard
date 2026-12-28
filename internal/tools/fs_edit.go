package tools

import (
	"ard/internal/agent"
	"ard/internal/files"
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"strings"
)

var _ rawTool[EditToolArgs] = (*EditTool)(nil)

type EditTool struct {
	storage *files.Storage
}

func NewEditTool2(storage *files.Storage, logger *slog.Logger) *typedTool[EditToolArgs] {
	return NewTypedTool(&EditTool{storage: storage}, logger)
}

func (t *EditTool) Name() agent.ToolName { return "edit" }
func (t *EditTool) Description() string {
	return "Replace a unique string in a file; 'old' string must match exactly once"
}

type EditToolArgs struct {
	Path string `json:"path" jsonschema:"File path e.g 'shared/project-x/README.md'"`
	Old  string `json:"old"  jsonschema:"Unique string to replace"`
	New  string `json:"new"  jsonschema:"Replacement string; empty string to delete"`
}

func (t *EditTool) CallWith(_ context.Context, args EditToolArgs) ([]agent.ContentPart, error) {
	data, err := t.storage.Root().ReadFile(args.Path)
	if err != nil {
		return nil, mapErrs(err)
	}

	content := string(data)
	count := strings.Count(content, args.Old)

	switch {
	case count == 0:
		return nil, agent.NewAgentMistakeErrorf("%s: 'old' not found", args.Path)
	case count > 1:
		return nil, agent.NewAgentMistakeErrorf("%s: 'old' found %d times, must be unique", args.Path, count)
	}

	updated := strings.Replace(content, args.Old, args.New, 1)
	if err := t.storage.Root().WriteFile(args.Path, []byte(updated), fs.ModePerm); err != nil {
		return nil, mapErrs(err)
	}

	return Result(fmt.Sprintf("edited %s", args.Path)), nil
}
