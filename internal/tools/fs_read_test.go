package tools_test

import (
	"ard/internal/agent"
	"ard/internal/files"
	"ard/internal/tools"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newReadStorage(t *testing.T) *files.Storage {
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

func absPath(storage *files.Storage, rel string) string {
	return filepath.Join(storage.Root().Name(), rel)
}

func writeFixture(t *testing.T, storage *files.Storage, rel string, data []byte) {
	t.Helper()
	if err := os.WriteFile(absPath(storage, rel), data, files.ModeARW); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", rel, err)
	}
}

func mkdirFixture(t *testing.T, storage *files.Storage, rel string) {
	t.Helper()
	if err := os.MkdirAll(absPath(storage, rel), files.ModeARWX); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", rel, err)
	}
}

func seedReadTree(t *testing.T, storage *files.Storage) {
	t.Helper()

	writeFixture(t, storage, "repos/top.txt", []byte("alpha\nbeta\ngamma\n"))
	writeFixture(t, storage, "repos/no_nl.txt", []byte("one\ntwo"))
	writeFixture(t, storage, "repos/blob.bin", []byte("a\x00b"))

	mkdirFixture(t, storage, "repos/l1/l2/l3")
	writeFixture(t, storage, "repos/l1/mid.txt", []byte("mid\n"))
	writeFixture(t, storage, "repos/l1/l2/deep.txt", []byte("deep\n"))
	writeFixture(t, storage, "repos/l1/l2/l3/hidden.txt", []byte("hidden\n"))
}

func callRead(t *testing.T, storage *files.Storage, args tools.ReadToolArgs) ([]agent.ContentPart, error) {
	t.Helper()
	tool := tools.NewReadTool(storage, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return tool.CallWith(context.Background(), args)
}

func singleText(t *testing.T, parts []agent.ContentPart) string {
	t.Helper()
	if len(parts) != 1 {
		t.Fatalf("expected 1 content part, got %d", len(parts))
	}
	return parts[0].Text
}

func TestReadTextFile_BinaryRejected(t *testing.T) {
	storage := newReadStorage(t)
	writeFixture(t, storage, "repos/blob.bin", []byte("a\x00b"))

	_, err := callRead(t, storage, tools.ReadToolArgs{Path: "repos/blob.bin"})
	if err == nil {
		t.Fatal("CallWith() error = nil, want binary rejection")
	}

	mistake, ok := errors.AsType[*agent.AgentMistakeError](err)
	if !ok {
		t.Fatalf("CallWith() error = %T (%v), want *agent.AgentMistakeError", err, err)
	}
	if mistake.Message() != "you can't read binary file" {
		t.Fatalf("Message() = %q, want %q", mistake.Message(), "you can't read binary file")
	}
}

func TestReadTextFile_LineRange(t *testing.T) {
	storage := newReadStorage(t)
	writeFixture(t, storage, "repos/range.txt", []byte("l1\nl2\nl3\nl4\nl5\n"))

	start, end := 2, 4
	parts, err := callRead(t, storage, tools.ReadToolArgs{Path: "repos/range.txt", StartLine: &start, EndLine: &end})
	if err != nil {
		t.Fatalf("CallWith() error = %v", err)
	}

	want := "l2\nl3\nl4"
	if got := singleText(t, parts); got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

func TestReadTextFile_MissingPathMappedToMistake(t *testing.T) {
	storage := newReadStorage(t)

	_, err := callRead(t, storage, tools.ReadToolArgs{Path: "repos/missing.txt"})
	if err == nil {
		t.Fatal("CallWith() error = nil, want mapped mistake error")
	}

	mistake, ok := errors.AsType[*agent.AgentMistakeError](err)
	if !ok {
		t.Fatalf("CallWith() error = %T (%v), want *agent.AgentMistakeError", err, err)
	}
	if !strings.Contains(mistake.Message(), "repos/missing.txt") {
		t.Fatalf("Message() = %q, want it to mention %q", mistake.Message(), "repos/missing.txt")
	}
}

func TestReadDir_DepthLimit(t *testing.T) {
	storage := newReadStorage(t)
	seedReadTree(t, storage)

	parts, err := callRead(t, storage, tools.ReadToolArgs{Path: "repos"})
	if err != nil {
		t.Fatalf("CallWith() error = %v", err)
	}

	out := singleText(t, parts)

	if !strings.Contains(out, "repos/l1/l2/deep.txt") {
		t.Fatalf("output misses depth-2 file:\n%s", out)
	}
	if strings.Contains(out, "hidden.txt") {
		t.Fatalf("output leaks file beyond depth limit:\n%s", out)
	}
}

func TestReadDir_Labels(t *testing.T) {
	storage := newReadStorage(t)
	seedReadTree(t, storage)

	parts, err := callRead(t, storage, tools.ReadToolArgs{Path: "repos"})
	if err != nil {
		t.Fatalf("CallWith() error = %v", err)
	}

	out := singleText(t, parts)

	for _, want := range []string{
		"[dir]",
		"repos/top.txt 17b [3 lines]",
		"repos/no_nl.txt 7b [2 lines]",
		"repos/blob.bin 3b [bin]",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output misses %q:\n%s", want, out)
		}
	}
}

func TestReadDir_UnreadableEntryErrLabel(t *testing.T) {
	storage := newReadStorage(t)
	mkdirFixture(t, storage, "repos/locked")
	writeFixture(t, storage, "repos/locked/secret.txt", []byte("secret\n"))

	locked := absPath(storage, "repos/locked")
	if err := os.Chmod(locked, files.ModeNoAccess); err != nil {
		t.Fatalf("Chmod(%s) error = %v", locked, err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(locked, files.ModeARWX); err != nil {
			t.Fatalf("Chmod restore %s error = %v", locked, err)
		}
	})

	parts, err := callRead(t, storage, tools.ReadToolArgs{Path: "repos"})
	if err != nil {
		t.Fatalf("CallWith() error = %v", err)
	}

	out := singleText(t, parts)

	if !strings.Contains(out, "repos/locked") || !strings.Contains(out, "[err:") {
		t.Fatalf("output misses err label for %q:\n%s", "repos/locked", out)
	}
	if strings.Contains(out, "secret.txt") {
		t.Fatalf("output leaks contents of unreadable dir:\n%s", out)
	}
}
