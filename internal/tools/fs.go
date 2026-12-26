package tools

import (
	"ard/internal/agent"
	"ard/internal/files"
	"ard/internal/prompt"
	"bytes"
	"errors"
	"io/fs"
)

const FileSystemToolServerName = "filesystem"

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
