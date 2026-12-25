package files

import (
	"ard/internal/secrets"
	"io/fs"
	"path/filepath"
)

const secretsConfigDoc = //nolint: gosec // is a only doc, no secrets here
`# Secrets storage

# Key names should prefer upper snake case (e.g. SOME_VARIABLE)
# Variables must be unique, file format is toml, one variable per line
# SOME_VARIABLE='sk-100abc200'

# Content is hidden from the agent behind placeholders (e.g. { secret.SOME_VARIABLE } )

# In shell, these secrets are available as environment variables

# Do not touch this comment!
# After edit, ensure file consistency and comment integrity`

const (
	SecretsConfigFileName             = "secrets.toml"
	SecretsConfigFileMode fs.FileMode = 0o700
)

var SecretsConfigFilePath = filepath.Join( //nolint: gochecknoglobals // os safe path
	ConfigDir,
	SecretsConfigFileName,
)

var _ secrets.Repo = (*SecretsConfigFile)(nil)

type SecretsConfigDTO map[string]string

type SecretsConfigFile struct {
	*ConfigFile[SecretsConfigDTO]
}

func NewSecretsConfigFile(storage *Storage) *SecretsConfigFile {
	return &SecretsConfigFile{
		ConfigFile: NewConfigFile[SecretsConfigDTO](
			storage,
			SecretsConfigFilePath,
			secretsConfigDoc,
			SecretsConfigFileMode,
		),
	}
}

func (sf *SecretsConfigFile) Load() (map[string]string, error) {
	return sf.LoadConfig()
}

func (sf *SecretsConfigFile) Save(secrets map[string]string) error {
	return sf.SaveConfig(secrets)
}
