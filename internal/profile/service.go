package profile

import (
	"ard/internal/agent"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"sync"
)

// BaseProfileID is reserved name for profile that settings used as base for all other profiles.
const BaseProfileID ID = "base"

var (
	// ErrProfileIsNotExist is returned when get unexisted profile.
	ErrProfileIsNotExist = errors.New("profile is not exist")

	// ErrDefaultReserved is returned when trying to save profile with id 'DefaultProfileID'.
	ErrDefaultReserved = errors.New("can't set default profile. Is reserved name. use base instead")

	// ErrDeleteDefault is returned when trying to delete profile with id 'DefaultProfileID'.
	ErrDeleteDefault = errors.New("can't delete default profile")

	// ErrSyncProfileDeletion is returned when profile actially deleted but some sync point can't sync.
	ErrSyncProfileDeletion = errors.New("profile deleted but syncronize it failed")

	// ErrBaseProfilePersistent is returned when try to delete base profile when it is not difined as patch.
	ErrBaseProfilePersistent = errors.New("base profile is persistent. Only user defined base can be deleted")

	// ErrProfileIDRequired is returned when saved profile has empty ID.
	ErrProfileIDRequired = errors.New("profile ID is required")
)

type PatchRepo interface {
	Load() (map[ID]Patch, error)
	Save(map[ID]Patch) error
}

// Syncer is any other service or repository where profiles used
// is requred for profile deletion. Cause if profile has been deleted
// all other points where ID of deleted profile can be use must be notified
// about profile deletion.
type Syncer interface {
	ProfileSyncerName() string
	DeleteProfile(ID) error
}

type ExistChecker interface {
	IsExist(ID) (bool, error)
}

// Origin is a origin on fully patched and assembled profiles.
type Origin interface {
	Get(ID) (Profile, error)
}

type SourceOfTruth interface {
	AttachSyncer(syncer Syncer)
}

var (
	_ ExistChecker  = (*Service)(nil)
	_ Origin        = (*Service)(nil)
	_ SourceOfTruth = (*Service)(nil)
)

type Service struct {
	toolReg          agent.ToolRegistry
	modelRepo        agent.ModelRegistry
	profilePatchRepo PatchRepo

	defaultBaseProfile *profile
	profilePatches     map[ID]Patch
	mu                 sync.RWMutex

	syncs   []Syncer
	syncsMu sync.RWMutex

	logger *slog.Logger
}

func NewService(
	toolReg agent.ToolRegistry,
	modelRepo agent.ModelRegistry,
	profilePatchRepo PatchRepo,
	logger *slog.Logger,
) *Service {
	return &Service{
		toolReg:          toolReg,
		modelRepo:        modelRepo,
		profilePatchRepo: profilePatchRepo,

		defaultBaseProfile: NewDefaultBaseProfile(),
		syncs:              []Syncer{},
		profilePatches:     map[ID]Patch{},
		logger:             logger.WithGroup("profiles"),
	}
}

func (s *Service) Reload(_ context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	profilePatches, err := s.profilePatchRepo.Load()
	if err != nil {
		return err
	}

	if _, ok := profilePatches[DefaultProfileID]; ok {
		return ErrDefaultReserved
	}

	if _, ok := profilePatches[""]; ok {
		return fmt.Errorf("profiles contain profile with empty ID :%w", ErrProfileIDRequired)
	}

	s.profilePatches = profilePatches
	return nil
}

func (s *Service) Run(ctx context.Context) error {
	if err := s.Reload(ctx); err != nil {
		s.logger.ErrorContext(ctx, "profiles is not loded", "error", err)
	}

	<-ctx.Done()
	return nil
}

func (s *Service) IsExist(id ID) (bool, error) {
	if id == DefaultProfileID || id == BaseProfileID {
		return true, nil
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.profilePatches[id]
	return ok, nil
}

// baseProfile is default base profile overrided with user base profile settings
// or just default base when user base profile is not exist.
func (s *Service) baseProfile() Profile {
	baseProfile := s.defaultBaseProfile.Clone()

	userBaseProfilePatch, ok := s.profilePatches[BaseProfileID]
	if !ok {
		return baseProfile
	}

	baseProfile.Apply(userBaseProfilePatch)
	return baseProfile
}

func (s *Service) AllPatches() (map[ID]Patch, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return maps.Clone(s.profilePatches), nil
}

func (s *Service) All() ([]Profile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	baseProfile := s.baseProfile()

	profiles := []Profile{baseProfile}

	for id, selectableProfilePatch := range s.profilePatches {
		// it is aleady in list
		if id == BaseProfileID {
			continue
		}
		p := baseProfile.Clone()
		p.Apply(selectableProfilePatch)
		profiles = append(profiles, p)
	}

	return profiles, nil
}

func (s *Service) GetPatch(id ID) (Patch, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	selectedProfilePatch, ok := s.profilePatches[id]
	if !ok {
		return Patch{}, ErrProfileIsNotExist
	}

	return selectedProfilePatch, nil
}

func (s *Service) Get(id ID) (Profile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	p := s.baseProfile()

	if id == BaseProfileID ||
		id == DefaultProfileID {
		// On default ID it return 'default base' wrapped with 'user base' profile
		// Thats expected behaviour
		return p, nil
	}

	selectedProfilePatch, ok := s.profilePatches[id]
	if !ok {
		return nil, ErrProfileIsNotExist
	}

	p.Apply(selectedProfilePatch)

	return p, nil
}

func (s *Service) Save(p Patch) error {
	// validate name
	if p.ID == DefaultProfileID {
		return ErrDefaultReserved
	}

	if p.ID == "" {
		return ErrProfileIDRequired
	}

	// validate model existence
	if p.Model != nil && *p.Model != AnyModel {
		if _, err := s.modelRepo.Get(*p.Model); err != nil {
			return err
		}
	}

	// validate tool servers existence
	if len(p.ToolServers) > 0 {
		if _, err := s.toolReg.ToolServers(p.ToolServers...); err != nil {
			return err
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	stash := maps.Clone(s.profilePatches)

	s.profilePatches[p.ID] = p

	if err := s.profilePatchRepo.Save(s.profilePatches); err != nil {
		// restore
		s.profilePatches = stash

		return err
	}

	return nil
}

func (s *Service) Delete(id ID) error {
	if id == DefaultProfileID {
		return ErrDeleteDefault
	}

	// deletes with safe mu lock
	if err := s.deleteWithLock(id); err != nil {
		return err
	}

	s.syncsMu.RLock()
	defer s.syncsMu.RUnlock()

	var errs []error
	for _, syncr := range s.syncs {
		if err := syncr.DeleteProfile(id); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", syncr.ProfileSyncerName(), err))
		}
	}
	if len(errs) > 0 {
		errs = append(errs, ErrSyncProfileDeletion)
	}
	return errors.Join(errs...)
}

func (s *Service) deleteWithLock(id ID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// validate existence
	_, ok := s.profilePatches[id]
	if !ok {
		if id == BaseProfileID {
			return ErrBaseProfilePersistent
		}

		return ErrProfileIsNotExist
	}

	stash := maps.Clone(s.profilePatches)

	delete(s.profilePatches, id)

	if err := s.profilePatchRepo.Save(s.profilePatches); err != nil {
		// restore
		s.profilePatches = stash

		return err
	}

	return nil
}

// AttachSyncer attaches any entitry for notify about deletion some profile.
func (s *Service) AttachSyncer(syncer Syncer) {
	s.syncsMu.Lock()
	defer s.syncsMu.Unlock()

	s.syncs = append(s.syncs, syncer)
}
