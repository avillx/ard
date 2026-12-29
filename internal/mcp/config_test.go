package mcp_test

import (
	"ard/internal/mcp"
	"context"
	"errors"
	"testing"
)

func TestServerGatewayConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     mcp.ServerGatewayConfig
		wantErr error
	}{
		{
			name:    "empty config",
			cfg:     mcp.ServerGatewayConfig{},
			wantErr: mcp.ErrEmptyConfig,
		},
		{
			name: "both gateways",
			cfg: mcp.ServerGatewayConfig{
				HTTPGateway:    &mcp.HTTPGatewayConfig{URL: "http://example.com"},
				CommandGateway: &mcp.CommandGatewayConfig{Command: "npm"},
			},
			wantErr: mcp.ErrTwoGateways,
		},
		{
			name:    "http url empty",
			cfg:     mcp.ServerGatewayConfig{HTTPGateway: &mcp.HTTPGatewayConfig{}},
			wantErr: mcp.ErrHTTPGatewayRequireURL,
		},
		{
			name:    "command empty",
			cfg:     mcp.ServerGatewayConfig{CommandGateway: &mcp.CommandGatewayConfig{}},
			wantErr: mcp.ErrCommandGatewayRequireCommand,
		},
		{
			name: "http valid",
			cfg:  mcp.ServerGatewayConfig{HTTPGateway: &mcp.HTTPGatewayConfig{URL: "http://example.com"}},
		},
		{
			name: "command valid",
			cfg:  mcp.ServerGatewayConfig{CommandGateway: &mcp.CommandGatewayConfig{Command: "npm"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate(context.Background())
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Validate() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestServerGatewayConfigEquals(t *testing.T) {
	http := &mcp.HTTPGatewayConfig{URL: "http://example.com", Token: "token"}
	httpSame := &mcp.HTTPGatewayConfig{URL: "http://example.com", Token: "token"}
	httpOtherToken := &mcp.HTTPGatewayConfig{URL: "http://example.com", Token: "other"}
	httpOtherURL := &mcp.HTTPGatewayConfig{URL: "http://other.com", Token: "token"}
	httpEmptyToken := &mcp.HTTPGatewayConfig{URL: "http://example.com"}

	command := &mcp.CommandGatewayConfig{
		Command: "npm",
		Args:    []string{"run", "stdio"},
		Env:     map[string]string{"KEY": "value"},
	}
	commandSame := &mcp.CommandGatewayConfig{
		Command: "npm",
		Args:    []string{"run", "stdio"},
		Env:     map[string]string{"KEY": "value"},
	}
	commandOtherArgs := &mcp.CommandGatewayConfig{
		Command: "npm",
		Args:    []string{"run"},
		Env:     map[string]string{"KEY": "value"},
	}
	commandOtherEnv := &mcp.CommandGatewayConfig{
		Command: "npm",
		Args:    []string{"run", "stdio"},
		Env:     map[string]string{"KEY": "other"},
	}
	commandOtherName := &mcp.CommandGatewayConfig{
		Command: "other",
		Args:    []string{"run", "stdio"},
		Env:     map[string]string{"KEY": "value"},
	}

	tests := []struct {
		name string
		a    mcp.ServerGatewayConfig
		b    mcp.ServerGatewayConfig
		want bool
	}{
		{
			name: "empty",
			a:    mcp.ServerGatewayConfig{},
			b:    mcp.ServerGatewayConfig{},
			want: true,
		},
		{
			name: "same http",
			a:    mcp.ServerGatewayConfig{HTTPGateway: http},
			b:    mcp.ServerGatewayConfig{HTTPGateway: httpSame},
			want: true,
		},
		{
			name: "different http token",
			a:    mcp.ServerGatewayConfig{HTTPGateway: http},
			b:    mcp.ServerGatewayConfig{HTTPGateway: httpOtherToken},
		},
		{
			name: "different http url",
			a:    mcp.ServerGatewayConfig{HTTPGateway: http},
			b:    mcp.ServerGatewayConfig{HTTPGateway: httpOtherURL},
		},
		{
			name: "set token vs empty token",
			a:    mcp.ServerGatewayConfig{HTTPGateway: http},
			b:    mcp.ServerGatewayConfig{HTTPGateway: httpEmptyToken},
		},
		{
			name: "same command",
			a:    mcp.ServerGatewayConfig{CommandGateway: command},
			b:    mcp.ServerGatewayConfig{CommandGateway: commandSame},
			want: true,
		},
		{
			name: "different command args",
			a:    mcp.ServerGatewayConfig{CommandGateway: command},
			b:    mcp.ServerGatewayConfig{CommandGateway: commandOtherArgs},
		},
		{
			name: "different command env",
			a:    mcp.ServerGatewayConfig{CommandGateway: command},
			b:    mcp.ServerGatewayConfig{CommandGateway: commandOtherEnv},
		},
		{
			name: "different command name",
			a:    mcp.ServerGatewayConfig{CommandGateway: command},
			b:    mcp.ServerGatewayConfig{CommandGateway: commandOtherName},
		},
		{
			name: "http vs command",
			a:    mcp.ServerGatewayConfig{HTTPGateway: http},
			b:    mcp.ServerGatewayConfig{CommandGateway: command},
		},
		{
			name: "nil http vs set http",
			a:    mcp.ServerGatewayConfig{},
			b:    mcp.ServerGatewayConfig{HTTPGateway: http},
		},
		{
			name: "nil command vs set command",
			a:    mcp.ServerGatewayConfig{},
			b:    mcp.ServerGatewayConfig{CommandGateway: command},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.a.Equals(tt.b); got != tt.want {
				t.Fatalf("Equals() = %v, want %v", got, tt.want)
			}
		})
	}
}
