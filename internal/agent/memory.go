package agent

import (
	"errors"
)

var ErrMemoryIsNotExist = errors.New("memory is not exist")

type MemoryIndexer interface {
	MemoryIndex() (map[string]string, error)
}

type MemoryRepo interface {
	GetMemory(string) (string, error)
}
