package files

import (
	"ard/internal/mcp"
	"ard/internal/sentinel"
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/fsnotify/fsnotify"
	toml "github.com/pelletier/go-toml/v2"
)

const (
	MCPConfigFileName          = "mcp.toml"
	MCPConfigFileMode FileMode = 0o755
	mcpConfigDoc               = `# MCP servers connections config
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
)

var MCPConfigFilePath = filepath.Join(ConfigDir, MCPConfigFileName) //nolint: gochecknoglobals // for os independet path

var _ mcp.ConfigRepo = (*MCPConfigFile)(nil)

type MCPConfigFile struct {
	storage FileStorage

	mu sync.Mutex
}

func NewMCPConfigFile(storage FileStorage) *MCPConfigFile {
	return &MCPConfigFile{storage: storage}
}

func (f *MCPConfigFile) Save(id mcp.ServerID, cfg mcp.ServerGatewayConfig) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	dtoMap, err := f.LoadDTO()
	if err != nil {
		return err
	}

	dtoMap[id] = cfg

	data, err := MarshalMCPConfig(dtoMap)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", MCPConfigFilePath, err)
	}

	return f.storage.WriteFile(MCPConfigFilePath, data, ModeFilePerm)
}

func (f *MCPConfigFile) Load() (map[mcp.ServerID]mcp.ServerGatewayConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	dto, err := f.LoadDTO()
	if err != nil {
		return nil, err
	}

	return dto, nil
}

func (f *MCPConfigFile) LoadDTO() (map[mcp.ServerID]mcp.ServerGatewayConfig, error) {
	data, err := f.storage.ReadFile(MCPConfigFilePath)
	if err != nil {
		return nil, err
	}

	return UnmarshalMCPConfig(data)
}

func (f *MCPConfigFile) Delete(mcpServerID mcp.ServerID) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	dtoMap, err := f.LoadDTO()
	if err != nil {
		return err
	}

	delete(dtoMap, mcpServerID)

	data, err := MarshalMCPConfig(dtoMap)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", MCPConfigFilePath, err)
	}

	return f.storage.WriteFile(MCPConfigFilePath, data, ModeFilePerm)
}

type ServerConfigDTO struct {
	URL     string            `json:"url"             toml:"url,omitempty"`
	Token   string            `json:"token,omitempty" toml:"token,omitempty"`
	Command string            `json:"command"         toml:"command,omitempty"`
	Args    []string          `json:"args,omitempty"  toml:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"   toml:"env,omitempty"`
}

func ValidateServerConfigDTO(cfg map[mcp.ServerID]ServerConfigDTO) error {
	for k, dto := range cfg {
		if dto.Command != "" && dto.URL != "" {
			return fmt.Errorf("%s: %w. expect 'url' or 'command'", k, mcp.ErrTwoGateways)
		}

		if dto.URL != "" {
			if dto.Args != nil {
				return fmt.Errorf("%s: field 'args' not allowed for http transport", k)
			}
			if dto.Env != nil {
				return fmt.Errorf("%s: table 'env' not allowed for http transport", k)
			}
		}

		if dto.Command != "" && dto.Token != "" {
			return fmt.Errorf("%s: field 'token' allowed only for 'http' transport, but used with 'command'", k)
		}
	}

	return nil
}

func MarshalMCPConfig(config map[mcp.ServerID]mcp.ServerGatewayConfig) ([]byte, error) {
	newMCPConfig := map[mcp.ServerID]ServerConfigDTO{}
	for k, v := range config {
		if v.CommandGateway == nil {
			v.CommandGateway = &mcp.CommandGatewayConfig{}
		}

		if v.HTTPGateway == nil {
			v.HTTPGateway = &mcp.HTTPGatewayConfig{}
		}

		newMCPConfig[k] = ServerConfigDTO{
			URL:     v.HTTPGateway.URL,
			Token:   v.HTTPGateway.Token,
			Command: v.CommandGateway.Command,
			Args:    v.CommandGateway.Args,
			Env:     v.CommandGateway.Env,
		}
	}

	data, err := toml.Marshal(newMCPConfig)
	if err != nil {
		return nil, err
	}

	return bytes.Join(
		[][]byte{[]byte(mcpConfigDoc), data},
		[]byte("\n\n"),
	), nil
}

func UnmarshalMCPConfig(data []byte) (map[mcp.ServerID]mcp.ServerGatewayConfig, error) {
	var dto map[mcp.ServerID]ServerConfigDTO
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&dto); err != nil {
		return nil, err
	}

	if err := ValidateServerConfigDTO(dto); err != nil {
		return nil, err
	}

	config := map[mcp.ServerID]mcp.ServerGatewayConfig{}
	for k, v := range dto {
		var commandGateway *mcp.CommandGatewayConfig
		if v.Command != "" {
			commandGateway = &mcp.CommandGatewayConfig{
				Command: v.Command,
				Args:    v.Args,
				Env:     v.Env,
			}
		}

		var httpGateway *mcp.HTTPGatewayConfig
		if v.URL != "" {
			httpGateway = &mcp.HTTPGatewayConfig{
				URL:   v.URL,
				Token: v.Token,
			}
		}

		config[k] = mcp.ServerGatewayConfig{
			HTTPGateway:    httpGateway,
			CommandGateway: commandGateway,
		}
	}

	return config, nil
}

func NewMCPReloader(mcpSvc *mcp.Service) sentinel.Action {
	return func(ctx context.Context, _ fsnotify.Event) error {
		return mcpSvc.Reload(ctx)
	}
}

var _ mcp.FileSink = (*TMPFileSaver)(nil)

type TMPFileSaver struct {
	storage FileStorage
}

func NewTMPFileSaver(storage FileStorage) *TMPFileSaver {
	return &TMPFileSaver{
		storage: storage,
	}
}

func (s *TMPFileSaver) SaveFile(name string, data []byte) (string, error) {
	savePath := filepath.Join(TMPDir, name)
	if err := s.storage.WriteFile(savePath, data, ModeFilePerm); err != nil {
		return "", err
	}
	return savePath, nil
}
