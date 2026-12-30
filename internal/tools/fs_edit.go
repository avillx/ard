package tools

import (
	"ard/internal/agent"
	"ard/internal/files"
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"
)

var _ rawTool[EditToolArgs] = (*EditTool)(nil)

type EditTool struct {
	storage *files.Storage
}

// NewEditTool creates a new edit tool. A nil storage is allowed.
func NewEditTool(storage *files.Storage, logger *slog.Logger) *typedTool[EditToolArgs] {
	return NewTypedTool(&EditTool{storage: storage}, logger)
}

func (t *EditTool) Name() agent.ToolName { return "edit" }
func (t *EditTool) Description() string {
	return "Replace a unique string in a file; 'old' string must match exactly once"
}

type Edits struct {
	Old string `json:"old" jsonschema:"Unique string to replace"`
	New string `json:"new" jsonschema:"Replacement string; empty string to delete"`
}

type EditToolArgs struct {
	Path  string  `json:"path"  jsonschema:"File path e.g 'shared/project-x/README.md'"`
	Edits []Edits `json:"edits" jsonschema:"List of edits applied for file"`
}

func (t *EditTool) CallWith(_ context.Context, args EditToolArgs) ([]agent.ContentPart, error) {
	readFunc := os.ReadFile
	if t.storage != nil {
		readFunc = t.storage.Root().ReadFile
	}

	data, err := readFunc(args.Path)
	if err != nil {
		return nil, mapFSErrs(err)
	}

	if len(args.Edits) == 0 {
		return nil, agent.NewAgentMistakeErrorf("for edit at least one edit required. got: 0")
	}

	content := string(data)
	pairs := []string{}
	for _, e := range args.Edits {
		count := strings.Count(content, e.Old)

		switch {
		case count == 0:
			return nil, agent.NewAgentMistakeErrorf("%s: 'old' not found", args.Path)
		case count > 1:
			return nil, agent.NewAgentMistakeErrorf("%s: 'old' found %d times, must be unique", args.Path, count)
		}

		pairs = append(pairs, e.Old, e.New)
	}

	replaced := strings.NewReplacer(pairs...).Replace(content)

	// No point in cwd limits when the agent has shell access
	writeFunc := os.WriteFile
	if t.storage != nil {
		writeFunc = t.storage.Root().WriteFile
	}

	if err := writeFunc(args.Path, []byte(replaced), fs.ModePerm); err != nil {
		return nil, mapFSErrs(err)
	}

	return Result(fmt.Sprintf("edited %s", args.Path)), nil
}
