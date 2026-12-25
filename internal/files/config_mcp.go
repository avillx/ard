package files

import (
	"ard/internal/mcp"
	"io/fs"
	"path/filepath"
	"sync"
)

const mcpConfigDoc = //
`# MCP servers connections config
# All MCP servers described here will be connected

# Unique MCP server id
# [my-mcp]

# Address for HTTP transport
# url = 'https://example.com/mcp'

# Auth token for server
# token = '<bearer token>'

# Unique MCP server id
# [other-mcp]

# Shell command for stdio transport
# command = 'uvx'

# Args for command
# args = ['my-mcp', '--arg', 'arg']

# Environment variables for stdio process
# [my-command-mcp.env]
# MY_ENVIRONMENT_VARIABLE = '1'
# ANOTHER_ENV = '{ env.SECRET_REFERENCES }'

# Do not touch this comment!
# After edit, ensure file consistency and comment integrity`

const (
	MCPConfigFileName             = "mcp.toml"
	MCPConfigFileMode fs.FileMode = 0o755
)

var MCPConfigFilePath = filepath.Join(ConfigDir, MCPConfigFileName) //nolint: gochecknoglobals // for os independet path

type MCPServerConfigFileDTO map[mcp.ServerID]*MCPServerConfigDTO

func (dto MCPServerConfigFileDTO) toConfigs() map[mcp.ServerID]mcp.ServerGatewayConfig {
	cfgs := map[mcp.ServerID]mcp.ServerGatewayConfig{}
	for id, d := range dto {
		cfgs[id] = d.toConfig()
	}
	return cfgs
}

type MCPServerConfigDTO struct {
	URL     string            `json:"url"             toml:"url,omitempty"`
	Token   string            `json:"token,omitempty" toml:"token,omitempty"`
	Command string            `json:"command"         toml:"command,omitempty"`
	Args    []string          `json:"args,omitempty"  toml:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"   toml:"env,omitempty"`
}

func (dto *MCPServerConfigDTO) fromConfig(cfg mcp.ServerGatewayConfig) {
	dto.URL = cfg.HTTPGateway.URL
	dto.Token = cfg.HTTPGateway.Token
	dto.Command = cfg.CommandGateway.Command
	dto.Args = cfg.CommandGateway.Args
	dto.Env = cfg.CommandGateway.Env
}

func (dto *MCPServerConfigDTO) toConfig() mcp.ServerGatewayConfig {
	return mcp.ServerGatewayConfig{
		HTTPGateway: &mcp.HTTPGatewayConfig{
			URL:   dto.URL,
			Token: dto.Token,
		},
		CommandGateway: &mcp.CommandGatewayConfig{
			Command: dto.Command,
			Args:    dto.Args,
			Env:     dto.Env,
		},
	}
}

var _ mcp.ConfigRepo = (*MCPConfigFile)(nil)

type MCPConfigFile struct {
	*ConfigFile[MCPServerConfigFileDTO]

	mu sync.Mutex
}

func NewMCPConfigFile(storage *Storage) *MCPConfigFile {
	return &MCPConfigFile{
		ConfigFile: NewConfigFile[MCPServerConfigFileDTO](
			storage,
			ActivityConfigFilePath,
			activityConfigDoc,
			ActivityDirMode,
		),
	}
}

func (f *MCPConfigFile) Save(id mcp.ServerID, cfg mcp.ServerGatewayConfig) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	dto, err := f.LoadConfig()
	if err != nil {
		return err
	}

	d := &MCPServerConfigDTO{}
	d.fromConfig(cfg)
	dto[id] = d

	return f.SaveConfig(dto)
}

func (f *MCPConfigFile) Load() (map[mcp.ServerID]mcp.ServerGatewayConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	dto, err := f.LoadConfig()
	if err != nil {
		return nil, err
	}

	return dto.toConfigs(), nil
}

func (f *MCPConfigFile) Delete(id mcp.ServerID) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	dto, err := f.LoadConfig()
	if err != nil {
		return err
	}

	delete(dto, id)

	return f.SaveConfig(dto)
}

var _ mcp.FileSink = (*TMPFileSaver)(nil)

type TMPFileSaver struct {
	storage *Storage
}

func NewTMPFileSaver(storage *Storage) *TMPFileSaver {
	return &TMPFileSaver{
		storage: storage,
	}
}

func (s *TMPFileSaver) SaveFile(name string, data []byte) (string, error) {
	savePath := filepath.Join(TMPDir, name)
	if err := s.storage.Root().WriteFile(savePath, data, ModeFilePerm); err != nil {
		return "", err
	}
	return savePath, nil
}
