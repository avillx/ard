package tools

import (
	"ard/internal/agent"
	"ard/internal/files"
	"ard/internal/prompt"
	"bytes"
	"errors"
	"io/fs"
	"log/slog"
)

const (
	FileSystemToolServerName = "filesystem"
	EditToolServerName       = "edit"
)

type FileSystemToolServer struct {
	*BuildInToolServer
}

func NewFileSystemToolServer(storage *files.Storage, logger *slog.Logger) *FileSystemToolServer {
	return &FileSystemToolServer{
		BuildInToolServer: NewBuildInToolServer(
			NewReadTool(storage, logger),
			NewFindTool(storage, logger),
			NewEditTool(storage, logger),
			NewMoveTool(storage, logger),
			NewWriteTool(storage, logger),
		),
	}
}

// NewFileEditToolServer provides FileSystemToolServer with only edit tool.
// The reason of existence this tool server is the smarter models rely on
// a shell more than on an atomic tool. Better to give them shell + edit tool
// over full fs access, in any case they just use shell.
func NewFileEditToolServer(storage *files.Storage, logger *slog.Logger) *FileSystemToolServer {
	return &FileSystemToolServer{
		BuildInToolServer: NewBuildInToolServer(
			NewEditTool(storage, logger),
		),
	}
}

func (r *FileSystemToolServer) Instruction() string {
	return prompt.FileSystemInstruction()
}

func mapFSErrs(err error) error {
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		// PathError has already path and explanation
		return agent.NewAgentMistakeError(pathErr.Error())
	}
	return err
}

func isBinary(data []byte) bool {
	return bytes.IndexByte(data, nullByte) != -1
}

const nullByte = 0x00
