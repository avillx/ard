package files

import (
	"ard/internal/agent"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"strings"
)

const (
	MemoryDir                 = "memory"
	MemoryDirMode fs.FileMode = 0o755
)

var _ agent.MemoryIndexer = (*MemoryFiles)(nil)

type MemoryFiles struct {
	storage *Storage
	logger  *slog.Logger
}

func NewMemoryFiles(
	storage *Storage,
	logger *slog.Logger,
) *MemoryFiles {
	return &MemoryFiles{
		storage: storage,
		logger:  logger.WithGroup("memory_files"),
	}
}

func (f *MemoryFiles) MemoryIndex() (map[string]string, error) {
	index := map[string]string{}

	if _, err := fs.Stat(f.storage.Root().FS(), MemoryDir); err != nil {
		// no folder no memory
		if errors.Is(err, fs.ErrNotExist) {
			return index, nil
		}
		return nil, err
	}

	err := fs.WalkDir(f.storage.Root().FS(), MemoryDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			f.logger.Error("walking dir", "path", p, "error", err)
			return nil
		}

		if d == nil {
			return nil
		}

		if d.IsDir() {
			return nil
		}

		data, err := f.storage.Root().ReadFile(p)
		if err != nil {
			f.logger.Error("read file", "path", p, "error", err)
			return nil
		}

		hook, err := resolveFrontmatter[struct {
			Hook string `yaml:"hook"`
		}](data)
		if err != nil {
			f.logger.Error("resolve frontmatter", "path", p, "error", err)
			index[filepath.Clean(p)] = fmt.Sprintf("Has broken frontmatter: %v", err)
			return nil
		}

		index[filepath.Clean(p)] = hook.Hook
		return nil
	})
	if err != nil {
		return nil, err
	}

	return index, nil
}

func (f *MemoryFiles) GetMemory(name string) (string, error) {
	enties, err := fs.ReadDir(f.storage.Root().FS(), MemoryDir)
	if err != nil {
		return "", err
	}

	for _, e := range enties {
		if strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())) == name {
			data, err := f.storage.Root().ReadFile(filepath.Join(MemoryDir, e.Name()))
			if err != nil {
				return "", err
			}
			return string(data), nil
		}
	}

	return "", fmt.Errorf("%s: %w", name, agent.ErrMemoryIsNotExist)
}
