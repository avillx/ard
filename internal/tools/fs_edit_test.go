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

func newEditStorage(t *testing.T) *files.Storage {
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

func editFixture(t *testing.T, storage *files.Storage, rel, content string) {
	t.Helper()
	if err := storage.Root().MkdirAll(filepath.Dir(rel), files.ModeARWX); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", filepath.Dir(rel), err)
	}
	if err := os.WriteFile(filepath.Join(storage.Root().Name(), rel), []byte(content), files.ModeARW); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", rel, err)
	}
}

func readEditFile(t *testing.T, storage *files.Storage, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(storage.Root().Name(), rel))
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", rel, err)
	}
	return string(data)
}

func assertEditMistake(t *testing.T, err error, wantSubstrings ...string) {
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

func TestEditTool(t *testing.T) {
	tests := []struct {
		name      string
		files     map[string]string
		args      tools.EditToolArgs
		wantText  string
		wantErr   bool
		wantErrIn []string
		wantAfter map[string]string
	}{
		{
			name:  "single replacement",
			files: map[string]string{"notes/edit.txt": "alpha\nbeta\ngamma\n"},
			args: tools.EditToolArgs{
				Path:  "notes/edit.txt",
				Edits: []tools.Edits{{Old: "beta", New: "BETA"}},
			},
			wantText:  "edited notes/edit.txt",
			wantAfter: map[string]string{"notes/edit.txt": "alpha\nBETA\ngamma\n"},
		},
		{
			name:  "multiple edits apply in one call",
			files: map[string]string{"notes/edit.txt": "one\ntwo\nthree\n"},
			args: tools.EditToolArgs{
				Path: "notes/edit.txt",
				Edits: []tools.Edits{
					{Old: "one", New: "1"},
					{Old: "three", New: "3"},
				},
			},
			wantText:  "edited notes/edit.txt",
			wantAfter: map[string]string{"notes/edit.txt": "1\ntwo\n3\n"},
		},
		{
			name:  "empty new deletes old text",
			files: map[string]string{"notes/edit.txt": "alpha\nbeta\ngamma\n"},
			args: tools.EditToolArgs{
				Path:  "notes/edit.txt",
				Edits: []tools.Edits{{Old: "beta\n", New: ""}},
			},
			wantText:  "edited notes/edit.txt",
			wantAfter: map[string]string{"notes/edit.txt": "alpha\ngamma\n"},
		},
		{
			name:    "empty edits list is a mistake",
			files:   map[string]string{"notes/edit.txt": "alpha\n"},
			args:    tools.EditToolArgs{Path: "notes/edit.txt", Edits: []tools.Edits{}},
			wantErr: true,
			wantErrIn: []string{
				"for edit at least one edit required. got: 0",
			},
			wantAfter: map[string]string{"notes/edit.txt": "alpha\n"},
		},
		{
			name:    "old not found is a mistake",
			files:   map[string]string{"notes/edit.txt": "alpha\n"},
			args:    tools.EditToolArgs{Path: "notes/edit.txt", Edits: []tools.Edits{{Old: "missing", New: "x"}}},
			wantErr: true,
			wantErrIn: []string{
				"notes/edit.txt",
				"'old' not found",
			},
			wantAfter: map[string]string{"notes/edit.txt": "alpha\n"},
		},
		{
			name:    "old not unique is a mistake",
			files:   map[string]string{"notes/edit.txt": "dup\nkeep\ndup\n"},
			args:    tools.EditToolArgs{Path: "notes/edit.txt", Edits: []tools.Edits{{Old: "dup", New: "x"}}},
			wantErr: true,
			wantErrIn: []string{
				"notes/edit.txt",
				"found 2 times",
				"must be unique",
			},
			wantAfter: map[string]string{"notes/edit.txt": "dup\nkeep\ndup\n"},
		},
		{
			name:    "missing file is a mistake",
			args:    tools.EditToolArgs{Path: "notes/missing.txt", Edits: []tools.Edits{{Old: "a", New: "b"}}},
			wantErr: true,
			wantErrIn: []string{
				"notes/missing.txt",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storage := newEditStorage(t)
			for rel, content := range tt.files {
				editFixture(t, storage, rel, content)
			}

			tool := tools.NewEditTool(storage, slog.New(slog.NewTextHandler(io.Discard, nil)))
			parts, err := tool.CallWith(context.Background(), tt.args)

			if tt.wantErr {
				if err == nil {
					t.Fatal("CallWith() error = nil, want mistake")
				}
				assertEditMistake(t, err, tt.wantErrIn...)
			} else {
				if err != nil {
					t.Fatalf("CallWith() error = %v", err)
				}
				if len(parts) != 1 || parts[0].Text != tt.wantText {
					t.Fatalf("parts = %#v, want single %q part", parts, tt.wantText)
				}
			}

			for rel, want := range tt.wantAfter {
				if got := readEditFile(t, storage, rel); got != want {
					t.Errorf("file %s = %q, want %q", rel, got, want)
				}
			}
		})
	}
}
