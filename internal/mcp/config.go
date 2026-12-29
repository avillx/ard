package mcp

import (
	"context"
	"errors"
	"reflect"
)

var (
	// ErrEmptyConfig is returned when no gateway is specified.
	ErrEmptyConfig = errors.New("config is empty. At least one gateway must be specified")

	// ErrTwoGateways is returned when both HTTP and command gateways are specified.
	ErrTwoGateways = errors.New("expected only one gateway, specified both")

	// ErrHTTPGatewayRequireURL is returned when the HTTP gateway has an empty URL.
	ErrHTTPGatewayRequireURL = errors.New("http_gateway require url")

	// ErrCommandGatewayRequireCommand is returned when the command gateway has an empty command.
	ErrCommandGatewayRequireCommand = errors.New("command_gateway require command")
)

type HTTPGatewayConfig struct {
	URL   string `json:"url"`
	Token string `json:"token,omitempty"`
}

type CommandGatewayConfig struct {
	Command string            `json:"command"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

type ServerGatewayConfig struct {
	HTTPGateway    *HTTPGatewayConfig    `json:"http_gateway,omitempty"`
	CommandGateway *CommandGatewayConfig `json:"command_gateway,omitempty"`
}

func (c ServerGatewayConfig) Validate(_ context.Context) error {
	if c.CommandGateway == nil && c.HTTPGateway == nil {
		return ErrEmptyConfig
	}

	if c.CommandGateway != nil && c.HTTPGateway != nil {
		return ErrTwoGateways
	}

	if c.HTTPGateway != nil && c.HTTPGateway.URL == "" {
		return ErrHTTPGatewayRequireURL
	}

	if c.CommandGateway != nil && c.CommandGateway.Command == "" {
		return ErrCommandGatewayRequireCommand
	}

	return nil
}

func (c ServerGatewayConfig) Equals(other ServerGatewayConfig) bool {
	return reflect.DeepEqual(c, other)
}
