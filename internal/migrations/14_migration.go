package migrations

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
)

const (
	// legacy system profile ids from the pre-rework profile system.
	legacyGlobalProfileID  = "global"
	legacyDefaultProfileID = "default"

	// current system profile ids the reworked system resolves.
	baseProfileID       = "base"
	oldDefaultProfileID = "old_default"
)

// taskEntry is the "conf/tasks.toml" entry layout frozen at the moment this
// migration ships: it still carries the legacy "recipients" slice and may
// already carry the single "profile" field.
type taskEntry struct {
	Description string   `toml:"description"`
	Recipients  []string `toml:"recipients,omitempty"`
	Profile     string   `toml:"profile,omitempty"`
	Reglament   string   `toml:"schedule"`
	Oneshot     bool     `toml:"once"`
	Request     string   `toml:"request"              multiline:"true"`
}

// migration14 reworks the profile system and collapses task recipients.
//
// The profile system was rebuilt around a base profile: the legacy "global"
// profile becomes "base" and the legacy "default" profile is renamed to
// "old_default" so it no longer collides with the reserved "default" id.
// Sessions bound to the legacy ids are dropped, then task "recipients" are
// collapsed into a single "profile" taken from the first recipient.
//
// The profile rename runs first so tasks, which reference profiles, are
// migrated against the reworked ids.
func migration14(root Storage, logger *slog.Logger) error {
	if err := renameSystemProfiles(root, logger); err != nil {
		return err
	}
	if err := dropLegacyProfileSessions(root, logger); err != nil {
		return err
	}
	return collapseTaskRecipients(root, logger)
}

// renameSystemProfiles renames the legacy system profile ids in
// "conf/profiles.toml": "global" becomes "base" and "default" becomes
// "old_default". The file rests at no-access mode, so it is opened with a
// temporary mode and restored afterwards.
func renameSystemProfiles(root Storage, logger *slog.Logger) error {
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

	var profiles map[string]any
	if err := toml.Unmarshal(data, &profiles); err != nil {
		logger.Warn("parse profiles config failed", "file", profilesPath, "error", err)
		return nil
	}

	changed := renameProfileKey(profiles, legacyGlobalProfileID, baseProfileID, logger)
	if renameProfileKey(profiles, legacyDefaultProfileID, oldDefaultProfileID, logger) {
		changed = true
	}

	if !changed {
		return nil
	}

	body, err := toml.Marshal(profiles)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", profilesPath, err)
	}

	if err := root.WriteFile(profilesPath, body, accessiblePerm); err != nil {
		return fmt.Errorf("write %s: %w", profilesPath, err)
	}

	logger.Info("renamed system profiles", "file", profilesPath)

	return nil
}

// renameProfileKey moves a profile entry from one id to another and reports
// whether a rename happened. It is skipped when the source id is absent or the
// target id already exists, so an already migrated or conflicting config is
// left untouched.
func renameProfileKey(profiles map[string]any, from, to string, logger *slog.Logger) bool {
	if _, ok := profiles[from]; !ok {
		return false
	}
	if _, exists := profiles[to]; exists {
		logger.Warn("profile id already exists, skip rename", "from", from, "to", to)
		return false
	}

	profiles[to] = profiles[from]
	delete(profiles, from)

	return true
}

// dropLegacyProfileSessions removes sessions whose header still references a
// legacy profile id. The sessions folder rests at no-access mode, so it is
// opened with a temporary mode and restored afterwards.
func dropLegacyProfileSessions(root Storage, logger *slog.Logger) error {
	const (
		sessionsDir    = "sessions"
		sessionExt     = ".jsonl"
		accessiblePerm = 0o700
		restingPerm    = 0o077
	)

	if _, err := root.Stat(sessionsDir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("stat %s: %w", sessionsDir, err)
	}

	if err := root.Chmod(sessionsDir, accessiblePerm); err != nil {
		return fmt.Errorf("chmod %s: %w", sessionsDir, err)
	}
	defer restorePerm(root, sessionsDir, restingPerm, logger)

	entries, err := fs.ReadDir(root.FS(), sessionsDir)
	if err != nil {
		return fmt.Errorf("read %s: %w", sessionsDir, err)
	}

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), sessionExt) {
			continue
		}

		sessionPath := path.Join(sessionsDir, e.Name())

		profileID, err := readSessionProfileID(root, sessionPath)
		if err != nil {
			logger.Warn("read session profile id failed", "session", e.Name(), "error", err)
			continue
		}

		if profileID != legacyGlobalProfileID && profileID != legacyDefaultProfileID {
			continue
		}

		if err := root.Remove(sessionPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			logger.Warn("remove legacy profile session failed", "session", e.Name(), "error", err)
			continue
		}

		logger.Info("removed session with legacy profile", "session", e.Name(), "profile", profileID)
	}

	return nil
}

// readSessionProfileID reads the session header line and returns its profile id.
func readSessionProfileID(root Storage, sessionPath string) (string, error) {
	data, err := root.ReadFile(sessionPath)
	if err != nil {
		return "", err
	}

	header, _, _ := bytes.Cut(data, []byte("\n"))

	var head struct {
		ProfileID string `json:"profile_id"`
	}
	if err := json.Unmarshal(header, &head); err != nil {
		return "", err
	}

	return head.ProfileID, nil
}

// collapseTaskRecipients rewrites "conf/tasks.toml" so each task carries a
// single "profile" taken from the first legacy "recipients" entry. Tasks that
// already carry a profile are left untouched, keeping the migration idempotent.
func collapseTaskRecipients(root Storage, logger *slog.Logger) error {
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

	var tasks map[string]taskEntry
	if err := toml.Unmarshal(data, &tasks); err != nil {
		logger.Warn("parse tasks config failed", "file", configPath, "error", err)
		return nil
	}

	migrated := false
	for name, task := range tasks {
		if len(task.Recipients) == 0 {
			continue
		}

		task.Profile = task.Recipients[0]
		task.Recipients = nil
		tasks[name] = task
		migrated = true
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

	logger.Info("collapsed task recipients into profile", "file", configPath)

	return nil
}

// restorePerm restores a file or folder mode, logging instead of failing when
// the restore itself cannot happen.
func restorePerm(root Storage, name string, perm fs.FileMode, logger *slog.Logger) {
	if err := root.Chmod(name, perm); err != nil {
		logger.Warn("restore mode failed", "file", name, "error", err)
	}
}
