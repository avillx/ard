package tools_test

import (
	"ard/internal/agent"
	"ard/internal/files"
	"ard/internal/tools"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func newMoveStorage(t *testing.T) *files.Storage {
	t.Helper()

	dir := t.TempDir()

	storage := files.NewStorage()
	if err := storage.Init(context.Background(), dir); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	t.Cleanup(func() {
		// seeded dirs are read-only, TempDir cleanup can't remove them otherwise
		if err := files.RecursiveChmod(storage.Root(), ".", files.ModeARWX, files.ModeARWX); err != nil {
			t.Fatalf("chmod cleanup error = %v", err)
		}
	})

	return storage
}

type moveFixtureFile struct {
	Path    string
	Content string
}

type moveFixture struct {
	Dir   string
	Files []moveFixtureFile
}

func applyMoveFixture(t *testing.T, storage *files.Storage, f moveFixture) {
	t.Helper()

	for _, file := range f.Files {
		abs := filepath.Join(storage.Root().Name(), filepath.Join(f.Dir, file.Path))
		if err := os.MkdirAll(filepath.Dir(abs), files.ModeARWX); err != nil {
			t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(abs), err)
		}
		if err := os.WriteFile(abs, []byte(file.Content), files.ModeARW); err != nil {
			t.Fatalf("WriteFile(%q) error = %v", abs, err)
		}
	}
}

func moveAbsPath(storage *files.Storage, rel string) string {
	return filepath.Join(storage.Root().Name(), rel)
}

func callMove(t *testing.T, storage *files.Storage, args tools.MoveToolArgs) ([]agent.ContentPart, error) {
	t.Helper()
	tool := tools.NewMoveTool(storage, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return tool.CallWith(context.Background(), args)
}

func TestMoveTool_File(t *testing.T) {
	storage := newMoveStorage(t)
	applyMoveFixture(t, storage, moveFixture{Dir: "moveme", Files: []moveFixtureFile{
		{Path: "src.txt", Content: "payload\n"},
	}})

	_, err := callMove(t, storage, tools.MoveToolArgs{Src: "moveme/src.txt", Dst: "moveme/dst.txt"})
	if err != nil {
		t.Fatalf("CallWith() error = %v", err)
	}

	if _, err := os.Stat(moveAbsPath(storage, "moveme/src.txt")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("src still exists, stat error = %v", err)
	}

	data, err := os.ReadFile(moveAbsPath(storage, "moveme/dst.txt"))
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(data) != "payload\n" {
		t.Fatalf("content = %q, want %q", data, "payload\n")
	}
}

func TestMoveTool_Directory(t *testing.T) {
	storage := newMoveStorage(t)
	applyMoveFixture(t, storage, moveFixture{Dir: "moveme", Files: []moveFixtureFile{
		{Path: "proj/a.txt", Content: "alpha\n"},
		{Path: "proj/sub/c.txt", Content: "gamma\n"},
	}})

	if _, err := callMove(t, storage, tools.MoveToolArgs{Src: "moveme/proj", Dst: "moveme/renamed"}); err != nil {
		t.Fatalf("CallWith() error = %v", err)
	}

	if _, err := os.Stat(moveAbsPath(storage, "moveme/proj")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("src dir still exists, stat error = %v", err)
	}

	for _, tc := range []struct {
		rel  string
		want string
	}{
		{rel: "moveme/renamed/a.txt", want: "alpha\n"},
		{rel: "moveme/renamed/sub/c.txt", want: "gamma\n"},
	} {
		data, err := os.ReadFile(moveAbsPath(storage, tc.rel))
		if err != nil {
			t.Fatalf("ReadFile(%q) error = %v", tc.rel, err)
		}
		if string(data) != tc.want {
			t.Fatalf("%s content = %q, want %q", tc.rel, data, tc.want)
		}
	}
}

func TestMoveTool_MissingSrcIsError(t *testing.T) {
	storage := newMoveStorage(t)
	applyMoveFixture(t, storage, moveFixture{Dir: "moveme", Files: []moveFixtureFile{
		{Path: "keep.txt", Content: "keep\n"},
	}})

	_, err := callMove(t, storage, tools.MoveToolArgs{Src: "moveme/ghost.txt", Dst: "moveme/x.txt"})
	if err == nil {
		t.Fatal("CallWith() error = nil, want error for missing src")
	}

	// os.Root.Rename reports failures as *os.LinkError, which mapFSErrs leaves
	// unmapped because it only converts *fs.PathError
	_, ok := errors.AsType[*os.LinkError](err)
	if !ok {
		t.Fatalf("CallWith() error = %T (%v), want *os.LinkError", err, err)
	}
}
