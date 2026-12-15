package migrations

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"

	toml "github.com/pelletier/go-toml/v2"
)

// memoryConfigHeader is the "conf/memory.toml" header written by the current build.
// It is a frozen copy of the living constant: consolidation is gone, only activity remains.
const memoryConfigHeader = `# Memory config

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

// legacyConsolidationHeader marks the consolidation documentation in the old file header.
const legacyConsolidationHeader = "# [consolidation]"

// migration12 removes everything the legacy consolidation config left in "conf/memory.toml":
// the "consolidation" table and its documentation in the file header.
//
// Consolidation is no longer a service: it runs as a cron task through a skill,
// so the current build neither reads nor writes that table.
func migration12(root Storage, logger *slog.Logger) error {
	const (
		configDir  = "conf"
		configFile = "memory.toml"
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

	var config map[string]any
	if err := toml.Unmarshal(data, &config); err != nil {
		logger.Warn("parse memory config failed", "file", configPath, "error", err)
		return nil
	}

	_, hasTable := config["consolidation"]
	hasDoc := bytes.Contains(data, []byte(legacyConsolidationHeader))

	if !hasTable && !hasDoc {
		return nil
	}

	delete(config, "consolidation")

	body, err := toml.Marshal(config)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", configPath, err)
	}

	updated := bytes.Join(
		[][]byte{[]byte(memoryConfigHeader), body},
		[]byte("\n\n"),
	)

	if err := root.WriteFile(configPath, updated, filePerm); err != nil {
		return fmt.Errorf("write %s: %w", configPath, err)
	}

	logger.Info("removed legacy consolidation config", "file", configPath)

	return nil
}
