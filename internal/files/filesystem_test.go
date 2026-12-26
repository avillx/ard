package files_test

import (
	"ard/internal/files"
	"context"
	"testing"
)

func TestStorage_Init(t *testing.T) {
	dir := t.TempDir()

	storage := files.NewStorage()

	defer func() {
		// can't be deleted so this is the reason of tast failure
		if err := files.RecursiveChmod(storage.Root(), ".", files.ModeARWX, files.ModeARWX); err != nil {
			t.Fatalf("unexpected chmod error: %v", err)
		}
	}()

	for range 2 {
		if err := storage.Init(context.Background(), dir); err != nil {
			t.Fatalf("Init() error = %v", err)
		}
	}

	// for clean tmp dir. in other case docs has no permission RW only RX and
}
