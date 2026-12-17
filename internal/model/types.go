package model

import (
	"ard/internal/agent"
	"context"
	"errors"
	"fmt"
)

type (
	APIType string
	ID      string
)

const APITypeOpenAI APIType = "openai"

var (
	ErrUnsupportedAPI   = errors.New("this api is not supported")
	ErrEmptyModelName   = errors.New("model name is required")
	ErrProviderNotExist = errors.New("provider is not exist")
	ErrProviderExist    = errors.New("provider already exist")
	ErrModelNotExist    = errors.New("model is not exist")
)

type TypedFactory interface {
	APIType() APIType
	Factory
}

type Factory interface {
	CreateModel(
		BaseURL string,
		KeyReference string,
		modelSettings agent.ModelSettings,
	) (agent.Model, error)
}

type ProviderID string

type Config map[string]any

type ProviderConfig struct {
	Name         ProviderID        `json:"name"`
	BaseURL      string            `json:"base_url"`
	KeyReference string            `json:"key_ref"`
	APIType      APIType           `json:"api_type"`
	Models       map[string]Config `json:"models"`
}

func (c ProviderConfig) Validate(_ context.Context) error {
	if c.APIType != APITypeOpenAI {
		return ErrUnsupportedAPI
	}

	if c.Name == "" {
		return fmt.Errorf("name must be not empty")
	}

	if c.BaseURL == "" {
		return fmt.Errorf("base_url must be not empty")
	}

	return nil
}

type ProviderConfigRepo interface {
	All() ([]ProviderConfig, error)
	Get(ProviderID) (ProviderConfig, error)
	Save(ProviderConfig) error
	Delete(ProviderID) error
}

type ProviderConfigPatch struct {
	Name         *ProviderID `json:"name"`
	BaseURL      *string     `json:"base_url"`
	KeyReference *string     `json:"key_ref"`
	APIType      *APIType    `json:"api_type"`
}

func (c ProviderConfigPatch) Validate(_ context.Context) error {
	if c.APIType != nil && *c.APIType != APITypeOpenAI {
		return ErrUnsupportedAPI
	}

	if c.Name != nil && *c.Name == "" {
		return fmt.Errorf("name must be not empty")
	}

	if c.BaseURL != nil && *c.BaseURL == "" {
		return fmt.Errorf("base_url must be not empty")
	}

	return nil
}
