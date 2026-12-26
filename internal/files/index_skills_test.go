package files_test

import (
	"ard/internal/files"
	"context"
	"log/slog"
	"path/filepath"
	"testing"
)

func TestIndexSkills_Skills(t *testing.T) {
	storage := files.NewStorage()
	if err := storage.Init(context.Background(), t.TempDir()); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	SetRecursiveChmod(storage, t)

	removeSeededSystemSkills(t, storage)
	writeSkillFixture(t, storage)

	repo := files.NewSkillFiles(storage, slog.New(slog.DiscardHandler))

	got, err := repo.Skills()
	if err != nil {
		t.Fatalf("Skills() error = %v", err)
	}

	tests := []struct {
		name string
		path string
		want string
	}{
		{
			name: "top level skill is indexed",
			path: filepath.Join(files.SkillsDir, "alpha", files.SkillFile),
			want: "alpha skill",
		},
		{
			name: "deeply nested skill is indexed",
			path: filepath.Join(files.SkillsDir, "beta", "deep", "nested", files.SkillFile),
			want: "nested beta skill",
		},
		{
			name: "broken frontmatter is flagged",
			path: filepath.Join(files.SkillsDir, "gamma", files.SkillFile),
			want: "SKILL.md found. Frontmatter is broken",
		},
	}

	if len(got) != len(tests) {
		t.Fatalf("Skills() returned %d skills, want %d: %v", len(got), len(tests), got)
	}

	for _, tc := range tests {
		desc, ok := got[tc.path]
		if !ok {
			t.Fatalf("%s: skill %q not found in index", tc.name, tc.path)
		}
		if desc != tc.want {
			t.Fatalf("%s: Skills()[%q] = %q, want %q", tc.name, tc.path, desc, tc.want)
		}
	}
}

func writeSkillFixture(t *testing.T, storage *files.Storage) {
	t.Helper()

	fixture := []struct {
		path    string
		content string
	}{
		{
			path:    filepath.Join(files.SkillsDir, "alpha", files.SkillFile),
			content: "---\ndescription: alpha skill\n---\n# Alpha\n",
		},
		{
			path:    filepath.Join(files.SkillsDir, "beta", "deep", "nested", files.SkillFile),
			content: "---\ndescription: nested beta skill\n---\n# Beta\n",
		},
		{
			path:    filepath.Join(files.SkillsDir, "gamma", files.SkillFile),
			content: "# Gamma\nno frontmatter here\n",
		},
	}

	for _, f := range fixture {
		dir := filepath.Dir(f.path)
		if err := storage.Root().MkdirAll(dir, files.ModeARWX); err != nil {
			t.Fatalf("MkdirAll(%q) error = %v", dir, err)
		}
		if err := storage.Root().WriteFile(f.path, []byte(f.content), files.ModeARW); err != nil {
			t.Fatalf("WriteFile(%q) error = %v", f.path, err)
		}
	}
}

func removeSeededSystemSkills(t *testing.T, storage *files.Storage) {
	t.Helper()

	// embedded system skills would pollute the index under test
	dir := filepath.Join(files.SkillsDir, files.SkillsSystemDir)
	if err := files.RecursiveChmod(storage.Root(), dir, files.ModeARWX, files.ModeARWX); err != nil {
		t.Fatalf("chmod %q error = %v", dir, err)
	}
	if err := storage.Root().RemoveAll(dir); err != nil {
		t.Fatalf("RemoveAll(%q) error = %v", dir, err)
	}
}
