package files

import (
	"ard/internal/secrets"
	"ard/internal/sentinel"
	"bytes"
	"context"
	"path/filepath"

	"github.com/fsnotify/fsnotify"
	toml "github.com/pelletier/go-toml/v2"
)

const (
	SecretsConfigFileName          = "secrets.toml"
	SecretsConfigFileMode FileMode = 0o700
	//nolint: gosec // is a only doc, no secrets here
	secretsConfigDoc = `# Secrets storage

# Key names should prefer upper snake case (e.g. SOME_VARIABLE)
# Variables must be unique, file format is toml, one variable per line
# SOME_VARIABLE='sk-100abc200'

# Content is hidden from the agent behind placeholders (e.g. { secret.SOME_VARIABLE } )

# In shell, these secrets are available as environment variables

# Do not touch this comment!
# After edit, ensure file consistency and comment integrity`
)

var SecretsConfigFilePath = filepath.Join( //nolint: gochecknoglobals // os safe path
	ConfigDir,
	SecretsConfigFileName,
)

var _ secrets.Repo = (*SecretsConfigFile)(nil)

type SecretsConfigFile struct {
	storage FileStorage
}

func NewSecretsConfigFile(storage FileStorage) *SecretsConfigFile {
	return &SecretsConfigFile{
		storage: storage,
	}
}

func (sf *SecretsConfigFile) Load() (map[string]string, error) {
	data, err := sf.storage.ReadFile(SecretsConfigFilePath)
	if err != nil {
		return nil, err
	}

	var secrets map[string]string
	if err := toml.Unmarshal(data, &secrets); err != nil {
		return nil, err
	}
	return secrets, nil
}

func (sf *SecretsConfigFile) Save(secrets map[string]string) error {
	data, err := toml.Marshal(secrets)
	if err != nil {
		return err
	}

	dataWithDoc := bytes.Join(
		[][]byte{[]byte(secretsConfigDoc), data},
		[]byte("\n\n"),
	)

	return sf.storage.WriteFile(SecretsConfigFilePath, dataWithDoc, ModeFilePerm)
}

func NewSecretsReloader(secretSvc *secrets.Service) sentinel.Action {
	return func(ctx context.Context, _ fsnotify.Event) error {
		return secretSvc.Reload(ctx)
	}
}
