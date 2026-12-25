package files

import (
	"ard/internal/model"
	"io/fs"
	"path/filepath"
	"sync"
)

const modelsConfigDoc = //
`# Models config file
# LLM models available for agents

# Unique provider ID
# [open_ai]

# Type of API, only 'openai' is supported
# api_type='openai'

# Reference to variable from 'secrets.toml'
# key_ref='API_KEY'

# API URL
# base_url='https://api.openai.com/v1'

# List of provider models
# No need to describe every supported model, only the ones that will be used
# [open_ai.models]

# Current model config, agent can use only the mentioned models
# [open_ai.models.'openai/gpt-4o']

# Supported modalities. Agent receives only supported modalities.
# A model that doesn't support a modality, or shouldn't receive it
# for some other reason, should not be described here
# modalities= ['text', 'image']

# When session reaches ~90% of this limit, the session will be compacted
# context_limit = 200000

# Any other parameters supported by the API
# tool_choice = 'auto'
# reasoning_effort = 'medium'
# extras = { "order" : "some" }
# etc...

# Do not touch this comment!
# After edit, ensure file consistency and comment integrity`

const (
	ModelsConfigFileName             = "models.toml"
	ModelsConfigFileMode fs.FileMode = 0o755
)

var ModelsConfigFilePath = filepath.Join( //nolint: gochecknoglobals // os safe path
	ConfigDir,
	ModelsConfigFileName,
)

var _ model.ProviderConfigRepo = (*ModelsConfigFile)(nil)

type modelsConfigDTO map[model.ProviderID]providerDTO

type providerDTO struct {
	BaseURL      string                  `toml:"base_url"`
	KeyReference string                  `toml:"key_ref"`
	APIType      model.APIType           `toml:"api_type"`
	Models       map[string]model.Config `toml:"models"`
}

type ModelsConfigFile struct {
	*ConfigFile[modelsConfigDTO]

	mu sync.RWMutex
}

func NewModelsConfigFile(storage *Storage) *ModelsConfigFile {
	return &ModelsConfigFile{
		ConfigFile: NewConfigFile[modelsConfigDTO](
			storage,
			ModelsConfigFilePath,
			modelsConfigDoc,
			ModelsConfigFileMode,
		),
	}
}

func (f *ModelsConfigFile) All() ([]model.ProviderConfig, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	provConfs := []model.ProviderConfig{}

	cfg, err := f.LoadConfig()
	if err != nil {
		return nil, err
	}

	for provName, provDTO := range cfg {
		provConfs = append(provConfs, model.ProviderConfig{
			Name:         provName,
			BaseURL:      provDTO.BaseURL,
			KeyReference: provDTO.KeyReference,
			APIType:      provDTO.APIType,
			Models:       provDTO.Models,
		})
	}

	return provConfs, nil
}

func (f *ModelsConfigFile) Get(id model.ProviderID) (model.ProviderConfig, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	cfg, err := f.LoadConfig()
	if err != nil {
		return model.ProviderConfig{}, err
	}

	provDTO, ok := cfg[id]
	if !ok {
		return model.ProviderConfig{}, model.ErrProviderNotExist
	}

	return model.ProviderConfig{
		Name:         id,
		BaseURL:      provDTO.BaseURL,
		KeyReference: provDTO.KeyReference,
		Models:       provDTO.Models,
		APIType:      provDTO.APIType,
	}, nil
}

func (f *ModelsConfigFile) Save(cfg model.ProviderConfig) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	cfgDTO, err := f.LoadConfig()
	if err != nil {
		return err
	}

	cfgDTO[cfg.Name] = providerDTO{
		BaseURL:      cfg.BaseURL,
		KeyReference: cfg.KeyReference,
		APIType:      cfg.APIType,
		Models:       cfg.Models,
	}

	return f.SaveConfig(cfgDTO)
}

func (f *ModelsConfigFile) Delete(id model.ProviderID) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	cfg, err := f.LoadConfig()
	if err != nil {
		return err
	}

	delete(cfg, id)

	return f.SaveConfig(cfg)
}
