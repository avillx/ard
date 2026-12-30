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

// restoredProfile is the "conf/profiles.toml" entry layout the current build
// reads and writes, vendored inside the package. The multiline tag is what
// keeps the system prompt in the """...""" form.
type restoredProfile struct {
	Description  string   `toml:"description,omitempty"`
	Model        string   `toml:"model,omitempty"`
	HasMemory    bool     `toml:"memory,omitempty"`
	ToolServers  []string `toml:"tool_servers,omitempty"`
	SystemPrompt string   `toml:"prompt"                 multiline:"true"`
}

// restoredTask is the "conf/tasks.toml" entry layout the current build reads
// and writes, vendored inside the package.
type restoredTask struct {
	Description string `toml:"description"`
	Profile     string `toml:"profile"`
	Reglament   string `toml:"schedule"`
	Oneshot     bool   `toml:"once"`
	Request     string `toml:"request"     multiline:"true"`
}

// migration15 restores the multiline """...""" form of config strings that
// migration 14 collapsed into single-line basic strings with escaped newlines.
//
// The profile rework rewrote "conf/profiles.toml" through a generic map, and
// the TOML encoder marks values as multiline only through struct tags, which
// a map cannot carry: every prompt holding newlines came back as one escaped
// line. This migration re-reads both affected configs into the typed layouts
// above and writes them back, so the tagged prompt and request fields are
// emitted in the multiline form again.
//
// Files without the escaped-newline signature are left untouched, so clean
// configs keep their headers and layout and the migration stays idempotent.
// A damaged file is flat marshal output, so the rewrite drops nothing the
// current build could read; fields outside the layouts above would be lost,
// mirroring the cost every structural migration already pays.
func migration15(root Storage, logger *slog.Logger) error {
	if err := restoreMultilineProfiles(root, logger); err != nil {
		return err
	}
	return restoreMultilineTasks(root, logger)
}

// restoreMultilineProfiles repairs "conf/profiles.toml". The file rests at
// no-access mode, so it is opened with a temporary mode and restored afterwards.
func restoreMultilineProfiles(root Storage, logger *slog.Logger) error {
	const (
		configDir      = "conf"
		profilesFile   = "profiles.toml"
		accessiblePerm = 0o600
		restingPerm    = 0o077
	)

	profilesPath := path.Join(configDir, profilesFile)

	if _, err := root.Stat(profilesPath); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("stat %s: %w", profilesPath, err)
	}

	if err := root.Chmod(profilesPath, accessiblePerm); err != nil {
		return fmt.Errorf("chmod %s: %w", profilesPath, err)
	}
	defer restorePerm(root, profilesPath, restingPerm, logger)

	data, err := root.ReadFile(profilesPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", profilesPath, err)
	}

	if !bytes.Contains(data, []byte(`\n`)) {
		return nil
	}

	var profiles map[string]restoredProfile
	if err := toml.Unmarshal(data, &profiles); err != nil {
		logger.Warn("parse profiles config failed", "file", profilesPath, "error", err)
		return nil
	}

	body, err := toml.Marshal(profiles)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", profilesPath, err)
	}

	if bytes.Equal(body, data) {
		return nil
	}

	if err := root.WriteFile(profilesPath, body, accessiblePerm); err != nil {
		return fmt.Errorf("write %s: %w", profilesPath, err)
	}

	logger.Info("restored multiline strings", "file", profilesPath)

	return nil
}

// restoreMultilineTasks repairs "conf/tasks.toml".
func restoreMultilineTasks(root Storage, logger *slog.Logger) error {
	const (
		configDir  = "conf"
		configFile = "tasks.toml"
		filePerm   = 0o644
	)

	configPath := path.Join(configDir, configFile)

	data, err := root.ReadFile(configPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read %s: %w", configPath, err)
	}

	if !bytes.Contains(data, []byte(`\n`)) {
		return nil
	}

	var tasks map[string]restoredTask
	if err := toml.Unmarshal(data, &tasks); err != nil {
		logger.Warn("parse tasks config failed", "file", configPath, "error", err)
		return nil
	}

	body, err := toml.Marshal(tasks)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", configPath, err)
	}

	if bytes.Equal(body, data) {
		return nil
	}

	if err := root.WriteFile(configPath, body, filePerm); err != nil {
		return fmt.Errorf("write %s: %w", configPath, err)
	}

	logger.Info("restored multiline strings", "file", configPath)

	return nil
}
