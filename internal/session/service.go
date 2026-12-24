package session

import (
	"ard/internal/profile"
	"errors"
	"log/slog"
)

var _ SessionsRepo = (*Service)(nil)

type SessionsRepo interface {
	Session(SessionID ID) (Session, error)
	Save(Session Session) error
	Delete(SessionID ID) error
	Headers() ([]Header, error)
}

type UUIDGenerator interface {
	New() string
}

type Service struct {
	repo                SessionsRepo
	uuid                UUIDGenerator
	profileExistChecker profile.ExistChecker

	logger *slog.Logger
}

func NewService(
	repo SessionsRepo,
	uuid UUIDGenerator,
	profileExistChecker profile.ExistChecker,
	profileSourceOfTruth profile.SourceOfTruth,
	logger *slog.Logger,
) *Service {
	svc := &Service{
		repo:                repo,
		uuid:                uuid,
		profileExistChecker: profileExistChecker,
		logger:              logger.WithGroup("sessions"),
	}
	profileSourceOfTruth.AttachSyncer(svc)
	return svc
}

func (s *Service) Create(profileID profile.ID, instruction string) (ID, error) {
	ok, err := s.profileExistChecker.IsExist(profileID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", profile.ErrProfileIsNotExist
	}

	newSessionID := ID(s.uuid.New())
	newSession := NewSession(newSessionID, profileID)

	if instruction != "" {
		newExtras := map[string]any{
			"instruction": instruction,
		}
		newSession.SetExtras(newExtras)
	}

	if err := s.repo.Save(newSession); err != nil {
		return "", err
	}

	s.logger.Info("created new", "session_id", newSession.ID())

	return newSession.ID(), nil
}

func (s *Service) Session(id ID) (Session, error) {
	return s.repo.Session(id)
}

func (s *Service) Save(sess Session) error {
	return s.repo.Save(sess)
}

func (s *Service) Delete(id ID) error {
	return s.repo.Delete(id)
}

func (s *Service) Headers() ([]Header, error) {
	return s.repo.Headers()
}

func (s *Service) Header(sessID ID) (Header, error) {
	headers, err := s.repo.Headers()
	if err != nil {
		brokenHeaders, ok := errors.AsType[*BrokenHeadersError](err)
		if !ok {
			return nil, err
		}
		for _, bh := range brokenHeaders.Errors {
			s.logger.Error("found broken session header", "sessionID", bh.SessID, "error", bh.cause)
			if bh.SessID == sessID {
				return nil, bh
			}
		}
	}
	for _, h := range headers {
		if h.ID() == sessID {
			return h, nil
		}
	}
	return nil, ErrSessionNotExist
}

var _ profile.Syncer = (*Service)(nil)

// ProfileSyncerName implement profile.Syncer.
func (s *Service) ProfileSyncerName() string { return "sessions" }

// DeleteProfile implement profile.Syncer.
func (s *Service) DeleteProfile(profileID profile.ID) error {
	headers, err := s.repo.Headers()
	if err != nil {
		return err
	}

	var errs []error
	for _, h := range headers {
		if h.ProfileID() != profileID {
			continue
		}
		if err := s.repo.Delete(h.ID()); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}
