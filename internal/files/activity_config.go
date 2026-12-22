package files

import (
	"ard/internal/activity"
	"ard/internal/sentinel"
	"bytes"
	"context"
	"path/filepath"
	"sync"

	"github.com/fsnotify/fsnotify"
	toml "github.com/pelletier/go-toml/v2"
)

const (
	ActivityConfigFileName          = "activity.toml"
	ActivityConfigFileMode FileMode = 0o755
	activityConfigDoc      string   = `# Activity config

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

var ActivityConfigFilePath = filepath.Join( //nolint: gochecknoglobals // os safe path
	ConfigDir,
	ActivityConfigFileName,
)

var _ activity.ConfigRepo = (*ActivityConfigFile)(nil)

type ActivityConfigFile struct {
	storage FileStorage

	mu sync.Mutex
}

func NewActivityConfigFile(storage FileStorage) *ActivityConfigFile {
	return &ActivityConfigFile{
		storage: storage,
	}
}

func (r *ActivityConfigFile) Save(cfg activity.Config) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	data, err := toml.Marshal(ActivityConfigDTO{Activity: cfg})
	if err != nil {
		return err
	}

	// with doc
	data = bytes.Join(
		[][]byte{[]byte(activityConfigDoc), data},
		[]byte("\n\n"),
	)

	return r.storage.WriteFile(ActivityConfigFilePath, data, ModeFilePerm)
}

func (r *ActivityConfigFile) Load() (activity.Config, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	data, err := r.storage.ReadFile(ActivityConfigFilePath)
	if err != nil {
		return activity.Config{}, err
	}

	var dto *ActivityConfigDTO
	if err := toml.Unmarshal(data, &dto); err != nil {
		return activity.Config{}, err
	}

	if dto != nil {
		return dto.Activity, nil
	}

	return activity.Config{}, nil
}

type ActivityConfigDTO struct {
	Activity activity.Config `toml:"activity,omitempty"`
}

func NewActivityReloader(
	activitySvc *activity.Service,
) sentinel.Action {
	return func(_ context.Context, _ fsnotify.Event) error {
		return activitySvc.Reload()
	}
}
