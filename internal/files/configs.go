package files

import (
	"ard/internal/sentinel"
	"context"
	"slices"
	"sync"

	"github.com/fsnotify/fsnotify"
	"github.com/pelletier/go-toml/v2"
)

const (
	ConfigDir     = "conf"
	ConfigDirMode = 0o755
)

type ConfigFile[T any] struct {
	storage   FileStorage
	fileName  string
	docString []byte
	fileMode  FileMode

	mu sync.RWMutex
}

func NewConfigFile[T any](
	storage FileStorage,
	name string,
	docString string,
	fileMode FileMode,
) *ConfigFile[T] {
	return &ConfigFile[T]{
		storage:   storage,
		fileName:  name,
		docString: []byte(docString),
		fileMode:  fileMode,
	}
}

func (f *ConfigFile[T]) SaveConfig(configData T) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, err := toml.Marshal(configData)
	if err != nil {
		return err
	}

	documentedData := slices.Concat(f.docString, []byte("\n\n"), data)

	return f.storage.WriteFile(f.fileName, documentedData, f.fileMode)
}

func (f *ConfigFile[T]) LoadConfig() (T, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	var value T

	rawData, err := f.storage.ReadFile(f.fileName)
	if err != nil {
		return value, err
	}

	if err = toml.Unmarshal(rawData, &value); err != nil {
		return value, err
	}

	return value, nil
}

func (f *ConfigFile[T]) ReloaderFor(
	reloadable interface{ Reload(context.Context) error },
) sentinel.Action {
	return func(ctx context.Context, _ fsnotify.Event) error {
		return reloadable.Reload(ctx)
	}
}
