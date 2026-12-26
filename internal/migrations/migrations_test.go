package migrations_test

import (
	"ard/internal/migrations"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

const lockfile = "ard.lock"

// migratedDir creates a fresh data root, applies a single no-op migration and
// returns the directory path. The read-only lockfile is restored to RW on cleanup.
func migratedDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatalf("OpenRoot() error = %v", err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	})

	lockPath := filepath.Join(dir, lockfile)
	t.Cleanup(func() {
		// the lockfile is read-only; restore RW so TempDir cleanup can remove it
		if err := os.Chmod(lockPath, 0o644); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("chmod cleanup error = %v", err)
		}
	})

	logger := slog.New(slog.DiscardHandler)
	ms := []migrations.Migration{
		{Name: "noop", Run: func(migrations.Storage, *slog.Logger) error { return nil }},
	}
	if err := migrations.ApplyAll(root, logger, ms); err != nil {
		t.Fatalf("ApplyAll() error = %v", err)
	}

	return dir
}

func TestApplyAll_WritesVersion(t *testing.T) {
	dir := migratedDir(t)

	data, err := os.ReadFile(filepath.Join(dir, lockfile))
	if err != nil {
		t.Fatalf("ReadFile(lockfile) error = %v", err)
	}
	if string(data) != "1" {
		t.Fatalf("lockfile version = %q, want %q", data, "1")
	}
}

func TestApplyAll_LockfileReadOnly(t *testing.T) {
	dir := migratedDir(t)
	lockPath := filepath.Join(dir, lockfile)

	info, err := os.Stat(lockPath)
	if err != nil {
		t.Fatalf("Stat(lockfile) error = %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o444 {
		t.Fatalf("lockfile mode = %o, want %o", perm, 0o444)
	}

	if err := os.WriteFile(lockPath, []byte("tamper"), 0o644); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("WriteFile(lockfile) error = %v, want fs.ErrPermission", err)
	}
}
