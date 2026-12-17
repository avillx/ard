package fstools

import (
	"ard/internal/agent"
	"ard/internal/files"
	"ard/internal/prompt"
	"ard/internal/tools"
	"bytes"
	"errors"
	"io/fs"
)

type FileSystemToolServer struct {
	*tools.BuildInToolServer

	storage files.FileStorage
}

func NewFileSystemToolServer(storage files.FileStorage, skipPatterns []string) (*FileSystemToolServer, error) {
	findTool, err := NewFindTool(storage, skipPatterns)
	if err != nil {
		return nil, err
	}

	readTool, err := NewReadTool(storage, skipPatterns)
	if err != nil {
		return nil, err
	}

	ts := tools.NewBuildInToolServer(
		readTool,
		findTool,
		&EditTool{storage: storage},
		&MoveTool{storage: storage},
		&WriteTool{storage: storage},
	)

	return &FileSystemToolServer{
		storage:           storage,
		BuildInToolServer: ts,
	}, nil
}

func (r *FileSystemToolServer) Instruction() string {
	return prompt.FileSystemInstruction()
}

func mapErrs(err error) error {
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		return agent.NewAgentMistakeErrorf("path %s is not found, ensure path existence", pathErr.Path)
	}
	if errors.Is(err, fs.ErrPermission) {
		return agent.NewAgentMistakeError(err.Error())
	}
	if errors.Is(err, fs.ErrExist) {
		return agent.NewAgentMistakeError(err.Error())
	}
	if errors.Is(err, fs.ErrNotExist) {
		return agent.NewAgentMistakeError(err.Error())
	}
	return err
}

func isBinary(data []byte) bool {
	return bytes.IndexByte(data, nullByte) != -1
}

const nullByte = 0x00
