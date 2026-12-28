package tools

import (
	"ard/internal/agent"
	"ard/internal/files"
	"ard/internal/prompt"
	"bytes"
	"errors"
	"io/fs"
)

const (
	FileSystemToolServerName = "filesystem"
	EditToolServerName       = "edit"
)

type FileSystemToolServer struct {
	*BuildInToolServer
}

func NewFileSystemToolServer(storage *files.Storage) *FileSystemToolServer {
	return &FileSystemToolServer{
		BuildInToolServer: NewBuildInToolServer(
			&ReadTool{storage: storage},
			&FindTool{storage: storage},
			&EditTool{storage: storage},
			&MoveTool{storage: storage},
			&WriteTool{storage: storage},
		),
	}
}

// NewFileEditToolServer provides FileSystemToolServer with only edit tool.
// The reason of existence this tool server is the smarter models rely on
// a shell more than on a atomic toolbetter to give them shell + edit tool
// over full fs access, in any case they just use shell.
func NewFileEditToolServer(storage *files.Storage) *FileSystemToolServer {
	return &FileSystemToolServer{
		BuildInToolServer: NewBuildInToolServer(
			&EditTool{storage: storage},
		),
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
