package agent

import (
	"errors"
)

var ErrMemoryIsNotExist = errors.New("memory is not exist")

type MemoryIndexer interface {
	MemoryIndex() (map[string]string, error)
}

type ConsolidatorRepo interface {
	GetMemory(string) (string, error)
}
