package files_test

import (
	"ard/internal/files"
	"ard/internal/mcp"
	"context"
	"reflect"
	"testing"
)

// toConfig always materializes both gateways, so the fixture mirrors that shape.
func mcpServersFixture() map[mcp.ServerID]mcp.ServerGatewayConfig {
	return map[mcp.ServerID]mcp.ServerGatewayConfig{
		"http-mcp": {
			HTTPGateway: &mcp.HTTPGatewayConfig{
				URL:   "https://example.com/mcp",
				Token: "secret-token",
			},
			CommandGateway: &mcp.CommandGatewayConfig{},
		},
		"stdio-mcp": {
			HTTPGateway: &mcp.HTTPGatewayConfig{},
			CommandGateway: &mcp.CommandGatewayConfig{
				Command: "uvx",
				Args:    []string{"my-mcp", "--verbose"},
				Env:     map[string]string{"MY_ENV": "1"},
			},
		},
	}
}

func newMCPConfigFileRepo(t *testing.T) *files.MCPConfigFile {
	t.Helper()

	dir := t.TempDir()

	storage := files.NewStorage()
	if err := storage.Init(context.Background(), dir); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	SetRecursiveChmod(storage, t)

	return files.NewMCPConfigFile(storage)
}

func TestConfigMcp_LoadReturnsSavedFixture(t *testing.T) {
	repo := newMCPConfigFileRepo(t)

	fixture := mcpServersFixture()
	for id, cfg := range fixture {
		if err := repo.Save(id, cfg); err != nil {
			t.Fatalf("Save(%q) error = %v", id, err)
		}
	}

	loaded, err := repo.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if !reflect.DeepEqual(loaded, fixture) {
		t.Fatalf("Load() = %#v, want %#v", loaded, fixture)
	}
}

func TestConfigMcp_DeleteRemovesServerById(t *testing.T) {
	repo := newMCPConfigFileRepo(t)

	fixture := mcpServersFixture()
	const targetID = "stdio-mcp"

	target, ok := fixture[targetID]
	if !ok {
		t.Fatalf("fixture has no %q", targetID)
	}

	if err := repo.Save(targetID, target); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	if err := repo.Delete(targetID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	loaded, err := repo.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if len(loaded) != 0 {
		t.Fatalf("Load() = %#v, want empty map", loaded)
	}
}
