package session_test

import (
	"ard/internal/profile"
	"ard/internal/session"
	"errors"
	"log/slog"
	"testing"
)

type recordingSessionsRepo struct {
	saved []session.Session
}

func (m *recordingSessionsRepo) Session(session.ID) (session.Session, error) {
	return nil, errNotImplemented
}

func (m *recordingSessionsRepo) Save(sess session.Session) error {
	m.saved = append(m.saved, sess)
	return nil
}

func (m *recordingSessionsRepo) Delete(session.ID) error {
	return errNotImplemented
}

func (m *recordingSessionsRepo) Headers() ([]session.Header, error) {
	return nil, errNotImplemented
}

type stubUUIDGenerator struct {
	id string
}

func (g *stubUUIDGenerator) New() string {
	return g.id
}

type stubProfileChecker struct {
	exists     bool
	isExistErr error
}

func (c *stubProfileChecker) IsExist(profile.ID) (bool, error) {
	if c.isExistErr != nil {
		return false, c.isExistErr
	}

	return c.exists, nil
}

var _ profile.SourceOfTruth = (*stubProfileChecker)(nil)

func (c *stubProfileChecker) AttachSyncer(syncer profile.Syncer) {
}

func newTestService(
	repo session.SessionsRepo,
	uuid session.UUIDGenerator,
	checker profile.ExistChecker,
	srcTrth profile.SourceOfTruth,
) *session.Service {
	return session.NewService(repo, uuid, checker, srcTrth, slog.New(slog.DiscardHandler))
}

func TestCreate_UnknownProfileReturnsErr(t *testing.T) {
	repo := &recordingSessionsRepo{}
	uuid := &stubUUIDGenerator{id: "generated"}
	checker := &stubProfileChecker{exists: false}
	service := newTestService(repo, uuid, checker, checker)

	_, err := service.Create(testProfileID, "")
	if !errors.Is(err, profile.ErrProfileIsNotExist) {
		t.Fatalf("expected %v, got %v", profile.ErrProfileIsNotExist, err)
	}

	if len(repo.saved) != 0 {
		t.Fatalf("expected no saved sessions, got %d", len(repo.saved))
	}
}

func TestCreate_PropagatesProfileCheckerError(t *testing.T) {
	checkerErr := errors.New("storage failure")
	repo := &recordingSessionsRepo{}
	uuid := &stubUUIDGenerator{id: "generated"}
	checker := &stubProfileChecker{isExistErr: checkerErr}
	service := newTestService(repo, uuid, checker, checker)

	_, err := service.Create(testProfileID, "")
	if !errors.Is(err, checkerErr) {
		t.Fatalf("expected %v, got %v", checkerErr, err)
	}

	if len(repo.saved) != 0 {
		t.Fatalf("expected no saved sessions, got %d", len(repo.saved))
	}
}

func TestCreate_ExistingProfileSavesSessionWithInstruction(t *testing.T) {
	const instruction = "be careful"
	repo := &recordingSessionsRepo{}
	uuid := &stubUUIDGenerator{id: "generated"}
	checker := &stubProfileChecker{exists: true}
	service := newTestService(repo, uuid, checker, checker)

	id, err := service.Create(testProfileID, instruction)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := session.ID("generated"); id != want {
		t.Fatalf("returned id %q, want %q", id, want)
	}

	if len(repo.saved) != 1 {
		t.Fatalf("expected 1 saved session, got %d", len(repo.saved))
	}
	saved := repo.saved[0]
	if got := saved.ID(); got != id {
		t.Fatalf("saved session id %q, want %q", got, id)
	}
	if got := saved.ProfileID(); got != testProfileID {
		t.Fatalf("saved profile id %q, want %q", got, testProfileID)
	}

	storedInstruction, ok := saved.Extras()["instruction"]
	if !ok {
		t.Fatalf("expected instruction in extras, got %v", saved.Extras())
	}
	if storedInstruction != instruction {
		t.Fatalf("stored instruction %v, want %q", storedInstruction, instruction)
	}
}

func TestCreate_ExistingProfileWithoutInstructionStoresNoExtras(t *testing.T) {
	repo := &recordingSessionsRepo{}
	uuid := &stubUUIDGenerator{id: "generated"}
	checker := &stubProfileChecker{exists: true}
	service := newTestService(repo, uuid, checker, checker)

	if _, err := service.Create(testProfileID, ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(repo.saved) != 1 {
		t.Fatalf("expected 1 saved session, got %d", len(repo.saved))
	}
	if _, ok := repo.saved[0].Extras()["instruction"]; ok {
		t.Fatalf("expected no instruction in extras, got %v", repo.saved[0].Extras())
	}
}
