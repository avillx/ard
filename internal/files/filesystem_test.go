package files_test

import (
	"ard/internal/files"
	"context"
	"testing"
)

func TestStorage_Init(t *testing.T) {
	dir := t.TempDir()

	storage := files.NewStorage()
	if err := storage.Init(context.Background(), dir); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
}
