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

func newWriteStorage(t *testing.T) *files.Storage {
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

func mkdirWriteFixture(t *testing.T, storage *files.Storage, rel string) {
	t.Helper()
	if err := storage.Root().MkdirAll(rel, files.ModeARWX); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", rel, err)
	}
}

func writeFixtureFile(t *testing.T, storage *files.Storage, rel, content string) {
	t.Helper()
	if err := storage.Root().MkdirAll(filepath.Dir(rel), files.ModeARWX); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", filepath.Dir(rel), err)
	}
	if err := os.WriteFile(filepath.Join(storage.Root().Name(), rel), []byte(content), files.ModeARW); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", rel, err)
	}
}

func writeToolAbsPath(storage *files.Storage, rel string) string {
	return filepath.Join(storage.Root().Name(), rel)
}

func assertWriteMistake(t *testing.T, err error, wantSubstrings ...string) {
	t.Helper()

	mistake, ok := errors.AsType[*agent.AgentMistakeError](err)
	if !ok {
		t.Fatalf("expected *agent.AgentMistakeError, got %T: %v", err, err)
	}

	msg := mistake.Message()
	for _, want := range wantSubstrings {
		if !strings.Contains(msg, want) {
			t.Errorf("mistake message %q does not contain %q", msg, want)
		}
	}
}

func TestWriteTool(t *testing.T) {
	tests := []struct {
		name      string
		dirs      []string
		files     map[string]string
		args      tools.WriteToolArgs
		wantErr   bool
		wantErrIn []string
		wantAfter map[string]string
	}{
		{
			name: "overwrite creates file",
			dirs: []string{"notes"},
			args: tools.WriteToolArgs{Path: "notes/hello.txt", Content: "hello world"},
			wantAfter: map[string]string{
				"notes/hello.txt": "hello world",
			},
		},
		{
			name:  "overwrite replaces existing content",
			files: map[string]string{"notes/hello.txt": "old content"},
			args: tools.WriteToolArgs{
				Path:    "notes/hello.txt",
				Content: "bye",
				Mode:    tools.Overwrite,
			},
			wantAfter: map[string]string{
				"notes/hello.txt": "bye",
			},
		},
		{
			name:  "append adds to end",
			files: map[string]string{"notes/log.txt": "one\n"},
			args: tools.WriteToolArgs{
				Path:    "notes/log.txt",
				Content: "two\n",
				Mode:    tools.Append,
			},
			wantAfter: map[string]string{
				"notes/log.txt": "one\ntwo\n",
			},
		},
		{
			name:      "path escaping root is a mistake",
			args:      tools.WriteToolArgs{Path: "../escape.txt", Content: "x"},
			wantErr:   true,
			wantErrIn: []string{"../escape.txt"},
		},
		{
			name:      "absolute path is a mistake",
			args:      tools.WriteToolArgs{Path: "/tmp/evil.txt", Content: "x"},
			wantErr:   true,
			wantErrIn: []string{"/tmp/evil.txt"},
		},
		{
			name:      "read-only seeded dir is a mistake",
			args:      tools.WriteToolArgs{Path: "docs/new-file.txt", Content: "x"},
			wantErr:   true,
			wantErrIn: []string{"docs/new-file.txt"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storage := newWriteStorage(t)
			for _, dir := range tt.dirs {
				mkdirWriteFixture(t, storage, dir)
			}
			for rel, content := range tt.files {
				writeFixtureFile(t, storage, rel, content)
			}

			tool := tools.NewWriteTool(storage, slog.New(slog.NewTextHandler(io.Discard, nil)))
			_, err := tool.CallWith(context.Background(), tt.args)

			if tt.wantErr {
				if err == nil {
					t.Fatal("CallWith() error = nil, want mistake")
				}
				assertWriteMistake(t, err, tt.wantErrIn...)
			} else {
				if err != nil {
					t.Fatalf("CallWith() error = %v", err)
				}
			}

			for rel, want := range tt.wantAfter {
				data, err := os.ReadFile(writeToolAbsPath(storage, rel))
				if err != nil {
					t.Fatalf("ReadFile(%s) error = %v", rel, err)
				}
				if string(data) != want {
					t.Errorf("file %s = %q, want %q", rel, data, want)
				}
			}
		})
	}
}
