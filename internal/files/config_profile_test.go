package files_test

import (
	"ard/internal/files"
	"ard/internal/profile"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func profilePatchFixture() map[profile.ID]profile.Patch {
	return map[profile.ID]profile.Patch{
		"coder": {
			ID:           "coder",
			Description:  new("writes code"),
			Model:        new("gpt-test"),
			HasMemory:    new(true),
			ToolServers:  []string{"fs", "shell"},
			SystemPrompt: new("be precise"),
		},
		"reviewer": {
			ID:          "reviewer",
			Description: new("reviews diffs"),
			ToolServers: []string{"fetch"},
		},
	}
}

func newProfileConfigFile(t *testing.T) (*files.ProfileConfigFile, string) {
	t.Helper()

	dir := t.TempDir()

	storage := files.NewStorage()
	if err := storage.Init(context.Background(), dir); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	SetRecursiveChmod(storage, t)

	return files.NewProfileConfigFile(storage), dir
}

func TestProfileConfigFile_LoadReturnsSavedConfig(t *testing.T) {
	pcfg, _ := newProfileConfigFile(t)

	fixture := profilePatchFixture()

	if err := pcfg.Save(fixture); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	loaded, err := pcfg.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if !reflect.DeepEqual(loaded, fixture) {
		t.Fatalf("Load() = %#v, want %#v", loaded, fixture)
	}
}

func TestProfileConfigFile_SaveHidesFileFromExternalReaders(t *testing.T) {
	pcfg, dir := newProfileConfigFile(t)

	if err := pcfg.Save(profilePatchFixture()); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	_, err := os.ReadFile(filepath.Join(dir, files.ProfileConfigFilePath))
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("os.ReadFile() error = %v, want %v", err, fs.ErrPermission)
	}
}
