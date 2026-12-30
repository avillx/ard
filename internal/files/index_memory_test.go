package files_test

import (
	"ard/internal/agent"
	"ard/internal/files"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"
)

const brokenFrontmatterMsg = "memory file found. Frontmatter is broken"

// memoryFixture seeds the memory repo: two files with valid frontmatter,
// one with broken frontmatter.
func memoryFixture() []struct {
	name    string
	content string
} {
	return []struct {
		name    string
		content string
	}{
		{
			name:    "alpha.md",
			content: "---\nhook: alpha hook\n---\nalpha body\n",
		},
		{
			name:    "beta.md",
			content: "---\nhook: beta hook\n---\nbeta body\n",
		},
		{
			name:    "broken.md",
			content: "no frontmatter here\n",
		},
	}
}

func newMemoryFiles(t *testing.T) *files.MemoryFiles {
	t.Helper()

	storage := files.NewStorage()
	if err := storage.Init(context.Background(), t.TempDir()); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	SetRecursiveChmod(storage, t)

	for _, f := range memoryFixture() {
		path := filepath.Join(files.MemoryDir, f.name)
		if err := storage.Root().WriteFile(path, []byte(f.content), files.ModeARW); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}
	}

	return files.NewMemoryFiles(storage, slog.New(slog.DiscardHandler))
}

func TestMemoryFiles_MemoryIndex(t *testing.T) {
	repo := newMemoryFiles(t)

	tests := []struct {
		name string
		path string
		want string
	}{
		{
			name: "valid frontmatter returns hook",
			path: filepath.Join(files.MemoryDir, "alpha.md"),
			want: "alpha hook",
		},
		{
			name: "second valid frontmatter returns its own hook",
			path: filepath.Join(files.MemoryDir, "beta.md"),
			want: "beta hook",
		},
		{
			name: "broken frontmatter is flagged",
			path: filepath.Join(files.MemoryDir, "broken.md"),
			want: brokenFrontmatterMsg,
		},
	}

	index, err := repo.MemoryIndex()
	if err != nil {
		t.Fatalf("MemoryIndex() error = %v", err)
	}

	if len(index) != len(tests) {
		t.Fatalf("MemoryIndex() returned %d entries, want %d", len(index), len(tests))
	}

	for _, tc := range tests {
		got, ok := index[tc.path]
		if !ok {
			t.Fatalf("%s: MemoryIndex() has no entry for %q", tc.name, tc.path)
		}
		if got != tc.want {
			t.Fatalf("%s: MemoryIndex()[%q] = %q, want %q", tc.name, tc.path, got, tc.want)
		}
	}
}

func TestMemoryFiles_GetMemory(t *testing.T) {
	repo := newMemoryFiles(t)

	tests := []struct {
		name    string
		memory  string
		want    string
		wantErr error
	}{
		{
			name:   "existing memory returns file content",
			memory: "alpha",
			want:   "---\nhook: alpha hook\n---\nalpha body\n",
		},
		{
			name:    "missing memory returns ErrMemoryIsNotExist",
			memory:  "ghost",
			wantErr: agent.ErrMemoryIsNotExist,
		},
	}

	for _, tc := range tests {
		got, err := repo.GetMemory(tc.memory)
		if tc.wantErr != nil {
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("%s: GetMemory() error = %v, want %v", tc.name, err, tc.wantErr)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: GetMemory() error = %v", tc.name, err)
		}
		if got != tc.want {
			t.Fatalf("%s: GetMemory() = %q, want %q", tc.name, got, tc.want)
		}
	}
}
