package profile

import (
	"ard/internal/agent"
	"ard/internal/prompt"
	"errors"
)

const (
	GlobalProfileID           ID     = "global"
	DefaultProfileID          ID     = "default"
	DefaultProfileDescription string = "Agent"
	DefaultMemoryState        bool   = false
	AnyModel                  string = ""

	// FileSystem is it is in profile domain to grant existance this toolnames
	// cause fs for agent is a most important part of buisness logic
	// so it here.
	FileSystem string = "filesystem"
)

type Repo interface {
	Load() (map[ID]Profile, error)
	Save(map[ID]Profile) error
}

type Sync interface {
	DeleteProfile(ID) error
}

type Service struct {
	toolReg              agent.ToolRegistry
	modelRepo            agent.ModelRegistry
	storage              Repo
	systemDefaultProfile *profile
	syncs                []Sync
}

func NewService(
	toolReg agent.ToolRegistry,
	modelRepo agent.ModelRegistry,
	storage Repo,
) *Service {
	systemDefaultProfile := NewProfile(
		DefaultProfileID,
		DefaultProfileDescription,
		prompt.DefaultAgentProfile(),
		AnyModel,
		[]string{FileSystem},
		DefaultMemoryState,
	)

	return &Service{
		systemDefaultProfile: systemDefaultProfile,
		toolReg:              toolReg,
		modelRepo:            modelRepo,
		storage:              storage,
		syncs:                []Sync{},
	}
}

func (s *Service) All() ([]Profile, error) {
	// Is a once readed profile map.
	// Can be mutated or edited is no matter
	profiles, err := s.storage.Load()
	if err != nil {
		return nil, err
	}

	// resolve system default profile
	defaultCopy := *s.systemDefaultProfile
	defP := &defaultCopy

	userDefualtProfile, ok := profiles[DefaultProfileID]
	if ok {
		defP.Patch(userDefualtProfile)
		delete(profiles, DefaultProfileID)
	}
	globalProfile, ok := profiles[GlobalProfileID]
	if ok {
		defP.Merge(globalProfile)
		delete(profiles, GlobalProfileID)
	}

	selectableProfiles := []Profile{defP}
	for _, selectableProfile := range profiles {
		defaultCopy := *s.systemDefaultProfile
		p := &defaultCopy
		p.Patch(selectableProfile)

		if userDefualtProfile != nil {
			p.Patch(userDefualtProfile)
		}
		if globalProfile != nil {
			p.Merge(globalProfile)
		}
		selectableProfiles = append(selectableProfiles, p)
	}

	return selectableProfiles, nil
}

func (s *Service) IsExist(id ID) (bool, error) {
	if id == DefaultProfileID || id == "" {
		return true, nil
	}

	m, err := s.storage.Load()
	if err != nil {
		return false, err
	}
	_, ok := m[id]
	return ok, nil
}

func (s *Service) Get(id ID) (Profile, error) {
	if id == GlobalProfileID {
		return nil, ErrGlobalIsNotProfile
	}

	storedProfiles, err := s.storage.Load()
	if err != nil {
		return nil, err
	}

	if id == "" {
		id = DefaultProfileID
	}

	// resolve system default profile
	defaultCopy := *s.systemDefaultProfile
	p := &defaultCopy

	// apply user defined default profile patch
	if userDefualtProfile, ok := storedProfiles[DefaultProfileID]; ok {
		p.Patch(userDefualtProfile)
	}

	// apply selected profile patch
	if id != DefaultProfileID {
		selectedProfile, ok := storedProfiles[id]
		if !ok {
			return nil, ErrProfileIsNotExist
		}
		p.Patch(selectedProfile)
	}

	// merge global profile
	if globalProfile, ok := storedProfiles[GlobalProfileID]; ok {
		p.Merge(globalProfile)
		return p, nil
	}

	return p, nil
}

func (s *Service) Save(p Profile) error {
	// validate model existence
	if _, err := s.modelRepo.Get(p.Model()); err != nil {
		return err
	}

	// validate tool servers existence
	if _, err := s.toolReg.ToolServers(p.ToolServers()...); err != nil {
		return err
	}

	profiles, err := s.storage.Load()
	if err != nil {
		return err
	}

	profiles[p.ID()] = p

	return s.storage.Save(profiles)
}

func (s *Service) Delete(id ID) error {
	// validate agent existence

	profiles, err := s.storage.Load()
	if err != nil {
		return err
	}

	delete(profiles, id)

	if err := s.storage.Save(profiles); err != nil {
		return err
	}

	var errs []error
	for _, syncr := range s.syncs {
		err := syncr.DeleteProfile(id)
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (s *Service) AttachSyncer(syncer Sync) {
	s.syncs = append(s.syncs, syncer)
}
