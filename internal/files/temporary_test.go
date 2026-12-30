package files_test

import (
	"ard/internal/files"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

func TestTemporaryFiles_ReloadRemovesExpiredEntry(t *testing.T) {
	dir := t.TempDir()

	storage := files.NewStorage()
	if err := storage.Init(context.Background(), dir); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	SetRecursiveChmod(storage, t)

	tmpFiles := files.NewTemporaryFiles(storage, slog.New(slog.DiscardHandler))

	entryPath := filepath.Join(files.TMPDir, "fixture.txt")
	if err := storage.Root().WriteFile(entryPath, []byte("fixture"), files.ModeARW); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	synctest.Test(t, func(t *testing.T) {
		if err := tmpFiles.Reload(context.Background()); err != nil {
			t.Fatalf("Reload() error = %v", err)
		}

		time.Sleep(files.TMPEntryTTL + 5*time.Second) // TTL expires inside the bubble
		synctest.Wait()                               // let the deletion timer fire

		if _, err := os.Stat(filepath.Join(dir, entryPath)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("os.Stat() error = %v, want %v", err, fs.ErrNotExist)
		}
	})
}
