package files

import (
	"ard/internal/profile"
	"io/fs"
	"path/filepath"
	"sync"
)

const profileConfigDoc = //
``

const (
	ProfileConfigFileName             = "profiles.toml"
	ProfileConfigFileMode fs.FileMode = 0o755
)

var ProfileConfigFilePath = filepath.Join(ConfigDir, ProfileConfigFileName) //nolint: gochecknoglobals // os safe path

type ProfileConfigFileDTO map[profile.ID]*ProfilePatchDTO

type ProfilePatchDTO struct {
	Description  *string  `toml:"description,omitempty"`
	Model        *string  `toml:"model,omitempty"`
	HasMemory    *bool    `toml:"memory,omitempty"`
	ToolServers  []string `toml:"tool_servers,omitempty"`
	SystemPrompt *string  `toml:"prompt,omitempty"       multiline:"true"`
}

func (dto *ProfilePatchDTO) fromPatch(p profile.Patch) {
	dto.Description = p.Description
	dto.Model = p.Model
	dto.HasMemory = p.HasMemory
	dto.ToolServers = p.ToolServers
	dto.SystemPrompt = p.SystemPrompt
}

func (dto *ProfilePatchDTO) toPatch(id profile.ID) profile.Patch {
	return profile.Patch{
		ID:           id,
		Description:  dto.Description,
		SystemPrompt: dto.SystemPrompt,
		Model:        dto.Model,
		ToolServers:  dto.ToolServers,
		HasMemory:    dto.HasMemory,
	}
}

var _ profile.PatchRepo = (*ProfileConfigFile)(nil)

type ProfileConfigFile struct {
	*ConfigFile[ProfileConfigFileDTO]

	mu sync.RWMutex
}

func NewProfileConfigFile(
	storage *Storage,
) *ProfileConfigFile {
	return &ProfileConfigFile{
		ConfigFile: NewConfigFile[ProfileConfigFileDTO](
			storage,
			ProfileConfigFilePath,
			profileConfigDoc,
			ProfileConfigFileMode,
		),
	}
}

func (s *ProfileConfigFile) Load() (map[profile.ID]profile.Patch, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// For prevent access by agent
	tryChmod(s.storage.Root(), ProfileConfigFilePath, ProfileConfigFileMode)
	defer tryChmod(s.storage.Root(), ProfileConfigFilePath, ModeNoAccess)

	cfg, err := s.LoadConfig()
	if err != nil {
		return nil, err
	}

	profilePatches := map[profile.ID]profile.Patch{}
	for id, dto := range cfg {
		profilePatches[id] = dto.toPatch(id)
	}

	return profilePatches, nil
}

func (s *ProfileConfigFile) Save(profilePatches map[profile.ID]profile.Patch) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// For prevent access by agent
	tryChmod(s.storage.Root(), ProfileConfigFilePath, ProfileConfigFileMode)
	defer tryChmod(s.storage.Root(), ProfileConfigFilePath, ModeNoAccess)

	cfg := map[profile.ID]*ProfilePatchDTO{}
	for id, p := range profilePatches {
		dto := &ProfilePatchDTO{}
		dto.fromPatch(p)
		cfg[id] = dto
	}

	return s.SaveConfig(cfg)
}
