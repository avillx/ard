package files

import (
	"ard/internal/activity"
	"io/fs"
	"path/filepath"
	"sync"
)

const activityConfigDoc string = //
`# Activity config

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

const (
	ActivityConfigFileName             = "activity.toml"
	ActivityConfigFileMode fs.FileMode = 0o755
)

var ActivityConfigFilePath = filepath.Join( //nolint: gochecknoglobals // os safe path
	ConfigDir,
	ActivityConfigFileName,
)

type ActivityConfigDTO struct {
	Activity activity.Config `toml:"activity,omitempty"`
}

var _ activity.ConfigRepo = (*ActivityConfigFile)(nil)

type ActivityConfigFile struct {
	*ConfigFile[ActivityConfigDTO]

	mu sync.Mutex
}

func NewActivityConfigFile(storage *Storage) *ActivityConfigFile {
	return &ActivityConfigFile{
		ConfigFile: NewConfigFile[ActivityConfigDTO](
			storage,
			ActivityConfigFilePath,
			activityConfigDoc,
			ActivityConfigFileMode,
		),
	}
}

func (r *ActivityConfigFile) Save(cfg activity.Config) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.SaveConfig(ActivityConfigDTO{Activity: cfg})
}

func (r *ActivityConfigFile) Load() (activity.Config, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	cfg, err := r.LoadConfig()
	if err != nil {
		return activity.Config{}, err
	}

	return cfg.Activity, nil
}
