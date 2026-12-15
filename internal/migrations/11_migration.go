package migrations

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"

	toml "github.com/pelletier/go-toml/v2"
)

// legacyTaskConfig is the old "conf/tasks.toml" entry layout, frozen in time.
// It must never follow changes of the living task config.
// Active is a pointer to tell the legacy flag apart from an already migrated entry.
type legacyTaskConfig struct {
	Description string   `toml:"description"`
	Recipients  []string `toml:"recipients"`
	Reglament   string   `toml:"schedule"`
	Active      *bool    `toml:"active,omitempty"`
	Oneshot     bool     `toml:"once"`
	Request     string   `toml:"request"     multiline:"true"`
}

// migration11 removes the legacy "active" flag from "conf/tasks.toml".
//
// A task no longer has a disabled state: it exists in the config only while it is scheduled.
// Tasks disabled with "active = false" are dropped, so they are not resurrected by the new layout.
// This also covers executed oneshot tasks, which the old code disabled with "active = false"
// and kept in the config, and would otherwise run a second time.
func migration11(root Storage, logger *slog.Logger) error {
	const (
		configDir  = "conf"
		configFile = "tasks.toml"
		filePerm   = 0o755
	)

	configPath := path.Join(configDir, configFile)

	data, err := root.ReadFile(configPath)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("read %s: %w", configPath, err)
		}
		return nil
	}

	var tasks map[string]legacyTaskConfig
	if err := toml.Unmarshal(data, &tasks); err != nil {
		logger.Warn("parse tasks config failed", "file", configPath, "error", err)
		return nil
	}

	migrated := false
	for name, task := range tasks {
		if task.Active == nil {
			continue
		}

		migrated = true

		if !*task.Active {
			delete(tasks, name)
			logger.Info("removed disabled task", "task", name)
			continue
		}

		task.Active = nil
		tasks[name] = task
	}

	if !migrated {
		return nil
	}

	updated, err := toml.Marshal(tasks)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", configPath, err)
	}

	if err := root.WriteFile(configPath, updated, filePerm); err != nil {
		return fmt.Errorf("write %s: %w", configPath, err)
	}

	return nil
}
