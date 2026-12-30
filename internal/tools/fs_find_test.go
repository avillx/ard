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

func newFindStorage(t *testing.T) *files.Storage {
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

type findFixtureFile struct {
	Path    string
	Content string
}

type findFixture struct {
	Dir   string
	Files []findFixtureFile
}

func applyFindFixture(t *testing.T, storage *files.Storage, f findFixture) {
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

func callFind(t *testing.T, storage *files.Storage, args tools.FindToolArgs) ([]agent.ContentPart, error) {
	t.Helper()
	tool := tools.NewFindTool(storage, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return tool.CallWith(context.Background(), args)
}

func findText(t *testing.T, parts []agent.ContentPart) string {
	t.Helper()
	if len(parts) != 1 {
		t.Fatalf("expected 1 content part, got %d", len(parts))
	}
	return parts[0].Text
}

func assertFindOutput(t *testing.T, out string, wantContains, wantAbsent []string) {
	t.Helper()

	for _, want := range wantContains {
		if !strings.Contains(out, want) {
			t.Errorf("output misses %q:\n%s", want, out)
		}
	}
	for _, absent := range wantAbsent {
		if strings.Contains(out, absent) {
			t.Errorf("output leaks %q:\n%s", absent, out)
		}
	}
}

func TestFindTool_Glob(t *testing.T) {
	tests := []struct {
		name         string
		fixture      findFixture
		glob         string
		wantContains []string
		wantAbsent   []string
	}{
		{
			name: "matches files by extension",
			fixture: findFixture{Dir: "findme", Files: []findFixtureFile{
				{Path: "a.txt", Content: "alpha\n"},
				{Path: "b.md", Content: "beta\n"},
				{Path: "nested/c.txt", Content: "gamma\n"},
			}},
			glob:         "findme/*.txt",
			wantContains: []string{"findme/a.txt"},
			wantAbsent:   []string{"findme/b.md", "findme/nested/c.txt"},
		},
		{
			name: "skips directories",
			fixture: findFixture{Dir: "findme", Files: []findFixtureFile{
				{Path: "a.txt", Content: "alpha\n"},
				{Path: "sub/inner.txt", Content: "inner\n"},
			}},
			glob:         "findme/*",
			wantContains: []string{"findme/a.txt"},
			wantAbsent:   []string{"findme/sub\n", "findme/sub/"},
		},
		{
			name: "case insensitive match",
			fixture: findFixture{Dir: "findme", Files: []findFixtureFile{
				{Path: "Report.MD", Content: "report\n"},
			}},
			glob:         "findme/*.md",
			wantContains: []string{"findme/Report.MD"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			storage := newFindStorage(t)
			applyFindFixture(t, storage, tc.fixture)

			parts, err := callFind(t, storage, tools.FindToolArgs{Glob: tc.glob})
			if err != nil {
				t.Fatalf("CallWith() error = %v", err)
			}

			assertFindOutput(t, findText(t, parts), tc.wantContains, tc.wantAbsent)
		})
	}
}

func TestFindTool_Regex(t *testing.T) {
	tests := []struct {
		name         string
		fixture      findFixture
		glob         string
		regex        string
		wantContains []string
		wantAbsent   []string
	}{
		{
			name: "binary files are skipped",
			fixture: findFixture{Dir: "findme", Files: []findFixtureFile{
				{Path: "text.txt", Content: "needle here\n"},
				{Path: "blob.bin", Content: "needle\x00here\n"},
			}},
			glob:         "findme/*",
			regex:        "needle",
			wantContains: []string{"findme/text.txt", "line: 1 | needle here"},
			wantAbsent:   []string{"findme/blob.bin"},
		},
		{
			name: "files without matches are omitted",
			fixture: findFixture{Dir: "findme", Files: []findFixtureFile{
				{Path: "has.txt", Content: "needle\n"},
				{Path: "miss.txt", Content: "nothing\n"},
			}},
			glob:         "findme/*",
			regex:        "needle",
			wantContains: []string{"findme/has.txt"},
			wantAbsent:   []string{"findme/miss.txt"},
		},
		{
			name: "reports line number and content",
			fixture: findFixture{Dir: "findme", Files: []findFixtureFile{
				{Path: "multi.txt", Content: "alpha\nneedle beta\ngamma\n"},
			}},
			glob:         "findme/*",
			regex:        "needle",
			wantContains: []string{"findme/multi.txt", "line: 2 | needle beta"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			storage := newFindStorage(t)
			applyFindFixture(t, storage, tc.fixture)

			regex := tc.regex
			parts, err := callFind(t, storage, tools.FindToolArgs{Glob: tc.glob, Regex: &regex})
			if err != nil {
				t.Fatalf("CallWith() error = %v", err)
			}

			assertFindOutput(t, findText(t, parts), tc.wantContains, tc.wantAbsent)
		})
	}
}

func TestFindTool_InvalidRegexIsMistake(t *testing.T) {
	storage := newFindStorage(t)
	applyFindFixture(t, storage, findFixture{Dir: "findme", Files: []findFixtureFile{
		{Path: "a.txt", Content: "x\n"},
	}})

	badRegex := "[invalid"
	_, err := callFind(t, storage, tools.FindToolArgs{Glob: "findme/*", Regex: &badRegex})
	if err == nil {
		t.Fatal("CallWith() error = nil, want bad regex mistake")
	}

	mistake, ok := errors.AsType[*agent.AgentMistakeError](err)
	if !ok {
		t.Fatalf("CallWith() error = %T (%v), want *agent.AgentMistakeError", err, err)
	}
	if !strings.Contains(mistake.Message(), "bad regex") {
		t.Fatalf("Message() = %q, want it to mention %q", mistake.Message(), "bad regex")
	}
}
