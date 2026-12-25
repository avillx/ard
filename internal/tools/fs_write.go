package tools

import (
	"ard/internal/agent"
	"ard/internal/files"
	"context"
	"fmt"
	"os"
)

type WriteMode string

const (
	Append    WriteMode = "append"
	Overwrite WriteMode = "overwrite"
)

type WriteTool struct {
	storage *files.Storage
}

func (t *WriteTool) Name() agent.ToolName { return "write" }
func (t *WriteTool) Description() string {
	return "Write content to a file, creating it if it does not exist; default mode overwrites"
}

func (t *WriteTool) Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type": "string",
				"description": `File path, create full path when it is not exist.
e.g. 'shared/project-x/README.md', 'shared/non/exist/path/README.md'`,
			},
			"content": map[string]any{
				"type":        "string",
				"description": "Text content to write",
			},
			"mode": map[string]any{
				"type":        "string",
				"description": `"Overwrite" (default) or "append"`,
				"enum":        []string{string(Overwrite), string(Append)},
			},
		},
		"required": []string{"path", "content"},
	}
}

func (t *WriteTool) Call(_ context.Context, rawArgs agent.ToolArguments) ([]agent.ContentPart, error) {
	args, err := UnwrapArgs[struct {
		Path    string    `json:"path"`
		Content string    `json:"content"`
		Mode    WriteMode `json:"mode"`
	}](rawArgs)
	if err != nil {
		return nil, err
	}

	data := []byte(args.Content)

	if args.Mode == Append {
		f, err := t.storage.Root().OpenFile(
			args.Path,
			os.O_APPEND|os.O_WRONLY|os.O_CREATE,
			files.ModeFilePerm,
		)
		if err != nil {
			return nil, err
		}
		defer f.Close()

		if _, err := f.Write(data); err != nil {
			return nil, mapErrs(err)
		}

		msg := fmt.Sprintf("%d bytes appened to %s", len(data), args.Path)
		return Result(msg), nil
	}

	if err := t.storage.Root().WriteFile(args.Path, data, files.ModeFilePerm); err != nil {
		return nil, mapErrs(err)
	}

	msg := fmt.Sprintf("wrote %d bytes to %s", len(data), args.Path)
	return Result(msg), nil
}
