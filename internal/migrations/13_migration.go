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

// activityConfigKey is the table both the legacy memory config and the current activity config use.
const activityConfigKey = "activity"

// activityConfigHeader is the "conf/activity.toml" header written by the current build.
// It is a frozen copy of the living constant.
const activityConfigHeader = `# Activity config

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

// migration13 moves the "activity" table from "conf/memory.toml" into "conf/activity.toml".
//
// Activity config used to be a part of the memory config. The current build reads it
// from a dedicated "activity.toml" and does not read "memory.toml" at all, so the legacy
// file is dropped once its activity table has been carried over.
func migration13(root Storage, logger *slog.Logger) error {
	const (
		configDir  = "conf"
		legacyFile = "memory.toml"
		configFile = "activity.toml"
		filePerm   = 0o755
	)

	legacyPath := path.Join(configDir, legacyFile)
	configPath := path.Join(configDir, configFile)

	legacyData, err := root.ReadFile(legacyPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read %s: %w", legacyPath, err)
	}

	var memory map[string]any
	if err := toml.Unmarshal(legacyData, &memory); err != nil {
		logger.Warn("parse memory config failed", "file", legacyPath, "error", err)
		return nil
	}

	rawActivity, hasActivity := memory[activityConfigKey]
	delete(memory, activityConfigKey)

	activity, isTable := rawActivity.(map[string]any)
	if hasActivity && !isTable {
		logger.Warn("memory config activity is not a table, keep memory config", "file", legacyPath)
		return nil
	}

	if hasActivity {
		carried, err := carryActivityConfig(root, configPath, activity, logger)
		if err != nil {
			return err
		}
		if !carried {
			logger.Warn("keep memory config, activity config is broken", "file", legacyPath)
			return nil
		}
	}

	// settings left in memory config are not read by the current build and are not ours to drop
	if len(memory) > 0 {
		body, err := toml.Marshal(memory)
		if err != nil {
			return fmt.Errorf("marshal %s: %w", legacyPath, err)
		}

		if err := root.WriteFile(legacyPath, body, filePerm); err != nil {
			return fmt.Errorf("write %s: %w", legacyPath, err)
		}

		logger.Warn("memory config has settings the current build does not read", "file", legacyPath)

		return nil
	}

	if err := root.Remove(legacyPath); err != nil {
		logger.Warn("remove legacy memory config failed", "file", legacyPath, "error", err)
		return nil
	}

	logger.Info("removed legacy memory config", "file", legacyPath)

	return nil
}

// carryActivityConfig stores the legacy activity table in "conf/activity.toml".
// It reports whether the table is safe to drop: a current config that already has
// its own activity table, or one that cannot be parsed, is left untouched.
func carryActivityConfig(
	root Storage,
	configPath string,
	activity map[string]any,
	logger *slog.Logger,
) (bool, error) {
	const filePerm = 0o755

	config := map[string]any{}

	data, err := root.ReadFile(configPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("read %s: %w", configPath, err)
	}

	if data != nil {
		if err := toml.Unmarshal(data, &config); err != nil {
			logger.Warn("parse activity config failed", "file", configPath, "error", err)
			return false, nil
		}
	}

	if _, ok := config[activityConfigKey]; ok {
		logger.Info("activity config already has settings", "file", configPath)
		return true, nil
	}

	config[activityConfigKey] = activity

	body, err := toml.Marshal(config)
	if err != nil {
		return false, fmt.Errorf("marshal %s: %w", configPath, err)
	}

	updated := bytes.Join(
		[][]byte{[]byte(activityConfigHeader), body},
		[]byte("\n\n"),
	)

	if err := root.WriteFile(configPath, updated, filePerm); err != nil {
		return false, fmt.Errorf("write %s: %w", configPath, err)
	}

	logger.Info("moved activity config", "to", configPath)

	return true, nil
}
