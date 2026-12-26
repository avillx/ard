package files_test

import (
	"ard/internal/files"
	"testing"
)

func SetRecursiveChmod(storage *files.Storage, t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		// seeded dirs are read-only, TempDir cleanup can't remove them otherwise
		if err := files.RecursiveChmod(storage.Root(), ".", files.ModeARWX, files.ModeARWX); err != nil {
			t.Fatalf("chmod cleanup error = %v", err)
		}
	})
}
