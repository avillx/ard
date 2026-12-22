package files

import (
	"ard/internal/profile"
	"path/filepath"
	"sync"

	toml "github.com/pelletier/go-toml/v2"
)

const (
	ProfileConfigFileName          = "profiles.toml"
	ProfileConfigFileMode FileMode = 0o755
)

var ProfileConfigFilePath = filepath.Join(ConfigDir, ProfileConfigFileName) //nolint: gochecknoglobals // os safe path

var _ profile.Repo = (*ProfileConfigFile)(nil)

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

func (s *ProfileConfigFile) Load() (map[profile.ID]profile.Profile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	cfg, err := s.loadConfig()
	if err != nil {
		return nil, err
	}

	profiles := map[profile.ID]profile.Profile{}
	for id, dto := range cfg {
		profiles[id] = dtoToProfile(id, dto)
	}

	return profiles, nil
}

func (s *ProfileConfigFile) Save(profiles map[profile.ID]profile.Profile) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg := map[profile.ID]ProfileDTO{}
	for id, p := range profiles {
		cfg[id] = ProfileDTO{
			Description:  p.Description(),
			Model:        p.Model(),
			HasMemory:    p.HasMemory(),
			ToolServers:  p.ToolServers(),
			SystemPrompt: p.SystemPrompt(),
		}
	}

	return s.saveConfig(cfg)
}

func (s *ProfileConfigFile) loadConfig() (map[profile.ID]ProfileDTO, error) {
	data, err := s.storage.ReadFile(ProfileConfigFilePath)
	if err != nil {
		return nil, err
	}

	var dto map[profile.ID]ProfileDTO
	if err := toml.Unmarshal(data, &dto); err != nil {
		return nil, err
	}

	return dto, nil
}

func (s *ProfileConfigFile) saveConfig(cfg map[profile.ID]ProfileDTO) error {
	data, err := toml.Marshal(cfg)
	if err != nil {
		return err
	}

	return s.storage.WriteFile(ProfileConfigFilePath, data, ProfileConfigFileMode)
}

type ProfileDTO struct {
	Description  string   `toml:"description,omitempty"`
	Model        string   `toml:"model,omitempty"`
	HasMemory    bool     `toml:"memory,omitempty"`
	ToolServers  []string `toml:"tool_servers,omitempty"`
	SystemPrompt string   `toml:"prompt"                 multiline:"true"`
}

func dtoToProfile(id profile.ID, p ProfileDTO) profile.Profile {
	return profile.NewProfile(
		id,
		p.Description,
		p.SystemPrompt,
		p.Model,
		p.ToolServers,
		p.HasMemory,
	)
}
