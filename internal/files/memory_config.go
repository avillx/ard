package files

import (
	"ard/internal/memory"
	"ard/internal/sentinel"
	"bytes"
	"context"
	"path/filepath"
	"sync"

	"github.com/fsnotify/fsnotify"
	"github.com/pelletier/go-toml/v2"
)

const (
	MemoryConfigFileMode FileMode = 0o755
	MemoryConfigFile              = "memory.toml"
	memoryConfigDoc      string   = `# Memory config

	# LLM called periodically to summarize a session segment and log it to activity.
	# [activity]

	# Enabled - true, Disabled - false
	# enabled = true

	# Model for logging; tool support is not required, a simple model is fine.
	# model = ""

	# Interval in seconds for flushing activity to logs. 120-600s is fine.
	# interval = 600

	# All available models are described in 'models.toml'.
	# If a model is not listed in 'models.toml', it is not allowed.

	# Do not touch this comment!
	# After edit, ensure file consistency and comment integrity`
)

var MemoryConfigFilePath = filepath.Join( //nolint: gochecknoglobals // os safe path
	ConfigDir,
	MemoryConfigFile,
)

type MemoryFile struct {
	storage FileStorage

	mu sync.Mutex
}

func NewMemoryConfigFile(storage FileStorage) (*MemoryFile, error) {
	if err := ensureFilePlaceholder(
		storage,
		MemoryConfigFilePath,
		[]byte(memoryConfigDoc),
		MemoryConfigFileMode,
	); err != nil {
		return nil, err
	}

	return &MemoryFile{
		storage: storage,
	}, nil
}

func (r *MemoryFile) Save(patch MemoryConfigDTO) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	data, err := r.storage.ReadFile(MemoryConfigFilePath)
	if err != nil {
		return err
	}

	var dto MemoryConfigDTO
	if err = toml.Unmarshal(data, &dto); err != nil {
		return err
	}

	if patch.Activity != nil {
		dto.Activity = patch.Activity
	}

	data, err = toml.Marshal(dto)
	if err != nil {
		return err
	}

	// with doc
	data = bytes.Join(
		[][]byte{[]byte(memoryConfigDoc), data},
		[]byte("\n\n"),
	)

	return r.storage.WriteFile(MemoryConfigFilePath, data, ModeFilePerm)
}

func (r *MemoryFile) Load() (MemoryConfigDTO, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	data, err := r.storage.ReadFile(MemoryConfigFilePath)
	if err != nil {
		return MemoryConfigDTO{}, err
	}

	var dto *MemoryConfigDTO
	if err := toml.Unmarshal(data, &dto); err != nil {
		return MemoryConfigDTO{}, err
	}

	if dto != nil {
		return *dto, nil
	}

	return MemoryConfigDTO{}, nil
}

// activity memory repo.
var _ memory.ActivityConfigRepo = (*ActivityRepo)(nil)

type ActivityRepo struct {
	*MemoryFile
}

func NewActivityRepo(c *MemoryFile) *ActivityRepo {
	return &ActivityRepo{
		MemoryFile: c,
	}
}

func (r *ActivityRepo) Save(ac memory.ActivityConfig) error {
	return r.MemoryFile.Save(MemoryConfigDTO{
		Activity: &ac,
	})
}

func (r *ActivityRepo) Load() (memory.ActivityConfig, error) {
	cfg, err := r.MemoryFile.Load()
	if err != nil {
		return memory.ActivityConfig{}, err
	}

	if cfg.Activity != nil {
		return *cfg.Activity, nil
	}

	return memory.ActivityConfig{}, nil
}

type MemoryConfigDTO struct {
	Activity *memory.ActivityConfig `toml:"activity,omitempty"`
}

func NewActivityReloader(
	activitySvc *memory.ActivityService,
) sentinel.Action {
	return func(_ context.Context, _ fsnotify.Event) error {
		return activitySvc.Reload()
	}
}
