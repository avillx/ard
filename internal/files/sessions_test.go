package files_test

import (
	"ard/internal/agent"
	"ard/internal/files"
	"ard/internal/session"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func newSessionRepo(t *testing.T) (*files.SessionFiles, *files.Storage) {
	t.Helper()

	dir := t.TempDir()

	storage := files.NewStorage()
	if err := storage.Init(context.Background(), dir); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	SetRecursiveChmod(storage, t)

	return files.NewSessionFiles(storage), storage
}

func sessionFixture(id session.ID) session.Session {
	s := session.NewSession(id, "test-profile", map[string]any{})
	s.AddMessages(agent.NewUserMessage("hello"))
	s.ApplyCompletion(&agent.Completion{
		Content:          "done",
		ToolCalls:        []*agent.ToolCall{agent.NewToolCall("call-1", "fs", agent.ToolArguments(`{"path":"a.txt"}`))},
		InputTokens:      10,
		CompletionTokens: 5,
	})
	s.SetExtras(map[string]any{"source": "test"})
	return s
}

func TestSessions_SaveLoad(t *testing.T) {
	repo, _ := newSessionRepo(t)

	fixture := sessionFixture("sess-1")
	if err := repo.Save(fixture); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	loaded, err := repo.Session(fixture.ID())
	if err != nil {
		t.Fatalf("Session() error = %v", err)
	}

	if loaded.ID() != fixture.ID() {
		t.Fatalf("Session() ID = %s, want %s", loaded.ID(), fixture.ID())
	}
	if loaded.InputTokens() != fixture.InputTokens() {
		t.Fatalf("Session() InputTokens = %d, want %d", loaded.InputTokens(), fixture.InputTokens())
	}
	if loaded.OutputTokens() != fixture.OutputTokens() {
		t.Fatalf("Session() OutputTokens = %d, want %d", loaded.OutputTokens(), fixture.OutputTokens())
	}
	if !loaded.CreatedAt().Equal(fixture.CreatedAt()) {
		t.Fatalf("Session() CreatedAt = %v, want %v", loaded.CreatedAt(), fixture.CreatedAt())
	}
	if !loaded.UpdatedAt().Equal(fixture.UpdatedAt()) {
		t.Fatalf("Session() UpdatedAt = %v, want %v", loaded.UpdatedAt(), fixture.UpdatedAt())
	}
	if loaded.ProfileID() != fixture.ProfileID() {
		t.Fatalf("Session() ProfileID = %s, want %s", loaded.ProfileID(), fixture.ProfileID())
	}
	if !reflect.DeepEqual(loaded.Extras(), fixture.Extras()) {
		t.Fatalf("Session() Extras = %#v, want %#v", loaded.Extras(), fixture.Extras())
	}
	if !reflect.DeepEqual(loaded.Messages(), fixture.Messages()) {
		t.Fatalf("Session() Messages = %#v, want %#v", loaded.Messages(), fixture.Messages())
	}
}

func TestSessions_SaveDeleteSession(t *testing.T) {
	repo, _ := newSessionRepo(t)

	fixture := sessionFixture("sess-1")
	if err := repo.Save(fixture); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	if err := repo.Delete(fixture.ID()); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	_, err := repo.Session(fixture.ID())
	if !errors.Is(err, session.ErrSessionNotExist) {
		t.Fatalf("Session() error = %v, want %v", err, session.ErrSessionNotExist)
	}
}

func TestSessions_Headers(t *testing.T) {
	repo, _ := newSessionRepo(t)

	ids := []session.ID{"sess-1", "sess-2", "sess-3"}
	for _, id := range ids {
		if err := repo.Save(sessionFixture(id)); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
	}

	headers, err := repo.Headers()
	if err != nil {
		t.Fatalf("Headers() error = %v", err)
	}

	if len(headers) != len(ids) {
		t.Fatalf("Headers() returned %d headers, want %d", len(headers), len(ids))
	}
}

func TestSessions_HeadersWithBrokenSessions(t *testing.T) {
	repo, storage := newSessionRepo(t)

	normal := sessionFixture("normal")
	if err := repo.Save(normal); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	// sessions dir is seeded no-access, open it to drop corrupted files
	if err := storage.Root().Chmod(files.SessionsDir, files.ModeARWX); err != nil {
		t.Fatalf("Chmod() error = %v", err)
	}

	brokenIDs := []session.ID{"broken-1", "broken-2"}
	for _, id := range brokenIDs {
		path := filepath.Join(files.SessionsDir, string(id)+".jsonl")
		if err := storage.Root().WriteFile(path, []byte("not a session header\n"), files.ModeARW); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}
	}

	headers, err := repo.Headers()
	if err == nil {
		t.Fatal("Headers() error = nil, want *session.BrokenHeadersError")
	}

	if len(headers) != 1 {
		t.Fatalf("Headers() returned %d headers, want 1", len(headers))
	}
	if headers[0].ID() != normal.ID() {
		t.Fatalf("Headers()[0] ID = %s, want %s", headers[0].ID(), normal.ID())
	}

	broken, ok := errors.AsType[*session.BrokenHeadersError](err)
	if !ok {
		t.Fatalf("Headers() error = %v, want *session.BrokenHeadersError", err)
	}
	if len(broken.Errors) != len(brokenIDs) {
		t.Fatalf("BrokenHeadersError has %d errors, want %d", len(broken.Errors), len(brokenIDs))
	}

	got := make(map[session.ID]bool, len(broken.Errors))
	for _, e := range broken.Errors {
		got[e.SessID] = true
	}
	for _, want := range brokenIDs {
		if _, ok := got[want]; !ok {
			t.Fatalf("BrokenHeadersError misses broken session %s", want)
		}
	}
}

func TestSessions_SaveHidesSessionFromExternalReaders(t *testing.T) {
	repo, storage := newSessionRepo(t)

	fixture := sessionFixture("sess-1")
	if err := repo.Save(fixture); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	sessionPath := filepath.Join(storage.Root().Name(), files.SessionsDir, string(fixture.ID())+".jsonl")
	if _, err := os.ReadFile(sessionPath); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("os.ReadFile() error = %v, want %v", err, fs.ErrPermission)
	}
}
