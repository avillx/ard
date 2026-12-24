package tools

import (
	"ard/internal/agent"
	"ard/internal/files"
	"ard/internal/prompt"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/bmatcuk/doublestar/v4"
)

const FileSystemToolServerName = "filesystem"

type FileSystemToolServer struct {
	*BuildInToolServer

	storage files.FileStorage
}

func NewFileSystemToolServer(storage files.FileStorage) *FileSystemToolServer {
	skipPatterns := []string{path.Join("sessions", "**.jsonl")}

	// validate skip patterns
	for _, p := range skipPatterns {
		if !doublestar.ValidatePattern(p) {
			panic(fmt.Errorf("invalid pattern '%s'", p))
		}
	}

	findTool := NewFindTool(storage, skipPatterns)
	readTool := NewReadTool(storage, skipPatterns)

	ts := NewBuildInToolServer(
		readTool,
		findTool,
		&EditTool{storage: storage},
		&MoveTool{storage: storage},
		&WriteTool{storage: storage},
	)

	return &FileSystemToolServer{
		storage:           storage,
		BuildInToolServer: ts,
	}
}

func (r *FileSystemToolServer) Instruction() string {
	return prompt.FileSystemInstruction()
}

func mapErrs(err error) error {
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		// PathError has aleady path and explanation
		return agent.NewAgentMistakeError(pathErr.Error())
	}
	return err
}

func isBinary(data []byte) bool {
	return bytes.IndexByte(data, nullByte) != -1
}

const nullByte = 0x00
