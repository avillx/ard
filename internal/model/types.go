package model

import (
	"ard/internal/agent"
	"context"
	"errors"
	"fmt"
	"path"
)

var (
	// ErrUnsupportedAPI is returned when api type of provider is not supported.
	ErrUnsupportedAPI = errors.New("this api is not supported")

	// ErrEmptyModelName is returned when model has no model name.
	ErrEmptyModelName = errors.New("model name is required")

	// ErrEmptyProviderName is returned when created profile has no name.
	ErrEmptyProviderName = errors.New("provider name must be not empty")

	// ErrBaseURLRequired is returned when created profile has no base url.
	ErrBaseURLRequired = errors.New("base URL is required")

	// ErrProviderNotExist is returned when profile is not found.
	ErrProviderNotExist = errors.New("provider does not exist")

	// ErrProviderExist is returned when adding a new provider whose name already exists.
	ErrProviderExist = errors.New("provider already exists")

	// ErrModelNotExist is returned when getting a nonexistent model.
	ErrModelNotExist = errors.New("model does not exist")
)

// LoadError is returned when load model is failed.
type LoadError struct {
	Provider  string
	ModelName string
	err       error
}

func (e *LoadError) Unwrap() error {
	return e.err
}

func (e *LoadError) Error() string {
	return fmt.Sprintf(
		"model '%s' of '%s' provider is not loaded",
		e.ModelName,
		e.Provider,
	)
}

func resolveID(providerName ProviderID, modelName string) ID {
	return ID(path.Join(string(providerName), modelName))
}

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
	if c.Name == "" {
		return ErrEmptyProviderName
	}

	if c.BaseURL == "" {
		return ErrBaseURLRequired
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
	if c.Name != nil && *c.Name == "" {
		return ErrEmptyProviderName
	}

	if c.BaseURL != nil && *c.BaseURL == "" {
		return fmt.Errorf("provider base url is blank: %w", ErrBaseURLRequired)
	}

	return nil
}
