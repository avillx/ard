package files

import (
	"ard/internal/profile"
	"ard/internal/sentinel"
	"context"
	"path/filepath"
	"sync"

	"github.com/fsnotify/fsnotify"
	toml "github.com/pelletier/go-toml/v2"
)

const (
	ProfileConfigFileName          = "profiles.toml"
	ProfileConfigFileMode FileMode = 0o755
)

var ProfileConfigFilePath = filepath.Join(ConfigDir, ProfileConfigFileName) //nolint: gochecknoglobals // os safe path

var _ profile.PatchRepo = (*ProfileConfigFile)(nil)

type ProfileConfigFile struct {
	storage FileStorage
	mu      sync.RWMutex
}

func NewProfileConfigFile(
	storage FileStorage,
) *ProfileConfigFile {
	return &ProfileConfigFile{
		storage: storage,
	}
}

func (s *ProfileConfigFile) Load() (map[profile.ID]profile.Patch, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	cfg, err := s.loadConfig()
	if err != nil {
		return nil, err
	}

	profilePatches := map[profile.ID]profile.Patch{}
	for id, dto := range cfg {
		profilePatches[id] = dtoToProfilePatch(id, dto)
	}

	return profilePatches, nil
}

func (s *ProfileConfigFile) Save(profilePatches map[profile.ID]profile.Patch) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg := map[profile.ID]ProfilePatchDTO{}
	for id, p := range profilePatches {
		cfg[id] = ProfilePatchDTO{
			Description:  p.Description,
			Model:        p.Model,
			HasMemory:    p.HasMemory,
			ToolServers:  p.ToolServers,
			SystemPrompt: p.SystemPrompt,
		}
	}

	return s.saveConfig(cfg)
}

func (s *ProfileConfigFile) loadConfig() (map[profile.ID]ProfilePatchDTO, error) {
	data, err := s.storage.ReadFile(ProfileConfigFilePath)
	if err != nil {
		return nil, err
	}

	var dto map[profile.ID]ProfilePatchDTO
	if err := toml.Unmarshal(data, &dto); err != nil {
		return nil, err
	}

	return dto, nil
}

func (s *ProfileConfigFile) saveConfig(cfg map[profile.ID]ProfilePatchDTO) error {
	data, err := toml.Marshal(cfg)
	if err != nil {
		return err
	}

	return s.storage.WriteFile(ProfileConfigFilePath, data, ProfileConfigFileMode)
}

type ProfilePatchDTO struct {
	Description  *string  `toml:"description,omitempty"`
	Model        *string  `toml:"model,omitempty"`
	HasMemory    *bool    `toml:"memory,omitempty"`
	ToolServers  []string `toml:"tool_servers,omitempty"`
	SystemPrompt *string  `toml:"prompt,omitempty"       multiline:"true"`
}

func dtoToProfilePatch(id profile.ID, p ProfilePatchDTO) profile.Patch {
	return profile.Patch{
		ID:           id,
		Description:  p.Description,
		SystemPrompt: p.SystemPrompt,
		Model:        p.Model,
		ToolServers:  p.ToolServers,
		HasMemory:    p.HasMemory,
	}
}

func NewProfilesReloader(profileSvc *profile.Service) sentinel.Action {
	return func(ctx context.Context, _ fsnotify.Event) error {
		return profileSvc.Reload(ctx)
	}
}
