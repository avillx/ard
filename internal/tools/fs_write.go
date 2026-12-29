package tools

import (
	"ard/internal/agent"
	"ard/internal/files"
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"
)

type WriteMode string

const (
	Append    WriteMode = "append"
	Overwrite WriteMode = "overwrite"
)

var _ rawTool[WriteToolArgs] = (*WriteTool)(nil)

type WriteTool struct {
	storage     *files.Storage
	typeSchemas map[reflect.Type]*jsonschema.Schema
}

func NewWriteTool(storage *files.Storage, logger *slog.Logger) *typedTool[WriteToolArgs] {
	return NewTypedTool(&WriteTool{
		storage: storage,
		typeSchemas: map[reflect.Type]*jsonschema.Schema{
			reflect.TypeFor[WriteMode](): {
				Type: "string",
				Enum: []any{string(Overwrite), string(Append)},
			},
		},
	}, logger)
}

func (t *WriteTool) Name() agent.ToolName { return "write" }
func (t *WriteTool) Description() string {
	return "Write content to a file, creating it if it does not exist; default mode overwrites"
}

func (t *WriteTool) TypesSchemas() map[reflect.Type]*jsonschema.Schema {
	return t.typeSchemas
}

type WriteToolArgs struct {
	Path    string    `json:"path"           jsonschema:"File path, create full path when it is not exist. e.g. 'shared/project-x/README.md', 'shared/non/exist/path/README.md'"`
	Content string    `json:"content"        jsonschema:"Text content to write"`
	Mode    WriteMode `json:"mode,omitempty" jsonschema:"Overwrite (default) or append"`
}

func (t *WriteTool) CallWith(_ context.Context, args WriteToolArgs) ([]agent.ContentPart, error) {
	data := []byte(args.Content)

	if args.Mode != Append {
		if err := t.storage.Root().WriteFile(args.Path, data, fs.ModePerm); err != nil {
			return nil, mapFSErrs(err)
		}

		msg := fmt.Sprintf("wrote %d bytes to %s", len(data), args.Path)
		return Result(msg), nil
	}

	f, err := t.storage.Root().OpenFile(
		args.Path,
		os.O_APPEND|os.O_WRONLY|os.O_CREATE,
		fs.ModePerm,
	)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	if _, err := f.Write(data); err != nil {
		return nil, mapFSErrs(err)
	}

	msg := fmt.Sprintf("%d bytes appended to %s", len(data), args.Path)
	return Result(msg), nil
}
