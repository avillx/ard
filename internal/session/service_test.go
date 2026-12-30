package session_test

import (
	"ard/internal/profile"
	"ard/internal/session"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"testing"
	"time"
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

func newServiceWithRepo(repo session.SessionsRepo) *session.Service {
	checker := &stubProfileChecker{}
	return newTestService(repo, &stubUUIDGenerator{}, checker, checker)
}

func headerWithProfile(id session.ID, profileID profile.ID) session.Header {
	now := time.Now()
	return session.NewHeader(id, 0, 0, now, now, profileID, nil)
}

func TestCreate_UnknownProfileReturnsErr(t *testing.T) {
	repo := &recordingSessionsRepo{}
	uuid := &stubUUIDGenerator{id: "generated"}
	checker := &stubProfileChecker{exists: false}
	service := newTestService(repo, uuid, checker, checker)

	_, err := service.Create(testProfileID, map[string]any{})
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

	_, err := service.Create(testProfileID, map[string]any{})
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

	id, err := service.Create(testProfileID, map[string]any{"instruction": instruction})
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

	if _, err := service.Create(testProfileID, map[string]any{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(repo.saved) != 1 {
		t.Fatalf("expected 1 saved session, got %d", len(repo.saved))
	}
	if _, ok := repo.saved[0].Extras()["instruction"]; ok {
		t.Fatalf("expected no instruction in extras, got %v", repo.saved[0].Extras())
	}
}

func TestHeaders_ReturnsAllHeadersExceptBrokenOnBrokenHeadersError(t *testing.T) {
	repo := &mockSessionsRepo{
		headers: []session.Header{
			headerWithProfile("s1", testProfileID),
			headerWithProfile("s2", testProfileID),
		},
		headersErr: session.NewBrokenHeadersError(
			session.NewBrokenHeaderError("broken-1", errors.New("cause")),
		),
	}
	service := newServiceWithRepo(repo)

	got, err := service.Headers()
	if err == nil {
		t.Fatal("Headers() error = nil, want *session.BrokenHeadersError")
	}
	if _, ok := errors.AsType[*session.BrokenHeadersError](err); !ok {
		t.Fatalf("Headers() error = %v, want *session.BrokenHeadersError", err)
	}

	gotIDs := []session.ID{}
	for _, h := range got {
		gotIDs = append(gotIDs, h.ID())
	}
	if want := []session.ID{"s1", "s2"}; !slices.Equal(gotIDs, want) {
		t.Fatalf("Headers() ids = %v, want %v", gotIDs, want)
	}
}

func TestHeaders_PropagatesNonBrokenHeadersError(t *testing.T) {
	sentinel := errors.New("read failure")
	repo := &mockSessionsRepo{headersErr: sentinel}
	service := newServiceWithRepo(repo)

	got, err := service.Headers()
	if !errors.Is(err, sentinel) {
		t.Fatalf("Headers() error = %v, want %v", err, sentinel)
	}
	if len(got) != 0 {
		t.Fatalf("expected no headers, got %d", len(got))
	}
}

func TestHeader_FindsHeaderWhenOtherSessionsAreBroken(t *testing.T) {
	repo := &mockSessionsRepo{
		headers: []session.Header{headerWithProfile("s1", testProfileID)},
		headersErr: session.NewBrokenHeadersError(
			session.NewBrokenHeaderError("broken-1", errors.New("cause")),
		),
	}
	service := newServiceWithRepo(repo)

	got, err := service.Header("s1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID() != "s1" {
		t.Fatalf("Header() id = %q, want %q", got.ID(), "s1")
	}
}

func TestHeader_ReturnsBrokenHeaderErrorForBrokenSession(t *testing.T) {
	cause := errors.New("corrupted file")
	repo := &mockSessionsRepo{
		headersErr: session.NewBrokenHeadersError(
			session.NewBrokenHeaderError("broken-1", cause),
		),
	}
	service := newServiceWithRepo(repo)

	_, err := service.Header("broken-1")
	broken, ok := errors.AsType[*session.BrokenHeaderError](err)
	if !ok {
		t.Fatalf("Header() error = %v, want *session.BrokenHeaderError", err)
	}
	if broken.SessID != "broken-1" {
		t.Fatalf("broken session id = %q, want %q", broken.SessID, "broken-1")
	}
	if !errors.Is(err, cause) {
		t.Fatalf("Header() error should wrap %v, got %v", cause, err)
	}
}

func TestHeader_PropagatesNonBrokenHeadersError(t *testing.T) {
	sentinel := errors.New("read failure")
	repo := &mockSessionsRepo{headersErr: sentinel}
	service := newServiceWithRepo(repo)

	_, err := service.Header("s1")
	if !errors.Is(err, sentinel) {
		t.Fatalf("Header() error = %v, want %v", err, sentinel)
	}
}

func TestDeleteProfile_DeletesOnlySessionsOfThatProfile(t *testing.T) {
	repo := &mockSessionsRepo{
		headers: []session.Header{
			headerWithProfile("s1", "profile-a"),
			headerWithProfile("s2", "profile-b"),
			headerWithProfile("s3", "profile-a"),
		},
	}
	service := newServiceWithRepo(repo)

	if err := service.DeleteProfile("profile-a"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []session.ID{"s1", "s3"}
	if got := repo.deletedIDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("deleted sessions %v, want %v", got, want)
	}
}

func TestDeleteProfile_PropagatesHeadersError(t *testing.T) {
	sentinel := errors.New("read failure")
	repo := &mockSessionsRepo{
		headers:    []session.Header{headerWithProfile("s1", "profile-a")},
		headersErr: sentinel,
	}
	service := newServiceWithRepo(repo)

	if err := service.DeleteProfile("profile-a"); !errors.Is(err, sentinel) {
		t.Fatalf("DeleteProfile() error = %v, want %v", err, sentinel)
	}
	if got := repo.deletedIDs(); len(got) != 0 {
		t.Fatalf("expected no deletions, got %v", got)
	}
}
