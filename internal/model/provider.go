package model

import (
	"ard/internal/agent"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"sync"
)

type ProviderService struct {
	modelSvc *Service
	repo     ProviderConfigRepo
	logger   *slog.Logger

	// technically service is already concurrent safe on memory level
	// mutex here for guarantee concurrent safe on business logic level
	// mutex must lock service on every operation even if is include I/O
	mu sync.RWMutex
}

func NewProviderService(
	modelSvc *Service,
	repo ProviderConfigRepo,
	logger *slog.Logger,
) *ProviderService {
	return &ProviderService{
		modelSvc: modelSvc,
		repo:     repo,
		logger:   logger.WithGroup("model_providers"),
	}
}

func (s *ProviderService) Run(ctx context.Context) error {
	if err := s.Reload(ctx); err != nil {
		s.logger.ErrorContext(ctx, "not loaded", "error", err)
		// this case is not return cause service can be reloaded
	}
	<-ctx.Done()
	return nil
}

func (s *ProviderService) Reload(ctx context.Context) error {
	providers, err := s.repo.All()
	if err != nil {
		return err
	}

	for _, p := range providers {
		for _, e := range s.loadModels(p) {
			s.logger.ErrorContext(ctx, "failed to load model",
				"provider", e.Provider,
				"model", e.ModelName,
				"error", e.Unwrap(),
			)
		}
	}

	s.logger.InfoContext(ctx, "reloaded")

	return nil
}

func (s *ProviderService) GetAll() ([]ProviderConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.repo.All()
}

func (s *ProviderService) GetProvider(id ProviderID) (ProviderConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.repo.Get(id)
}

func (s *ProviderService) AddProvider(cfg ProviderConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.repo.Get(cfg.Name)
	if err == nil {
		return ErrProviderExist
	}
	if !errors.Is(err, ErrProviderNotExist) {
		return err
	}

	return s.repo.Save(cfg)
}

func (s *ProviderService) UpdateProvider(id ProviderID, patch ProviderConfigPatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg, err := s.repo.Get(id)
	if err != nil {
		return err
	}

	for modelName := range cfg.Models {
		s.modelSvc.delete(resolveID(id, modelName))
	}

	// patching
	if patch.APIType != nil {
		cfg.APIType = *patch.APIType
	}

	if patch.BaseURL != nil {
		cfg.BaseURL = *patch.BaseURL
	}

	if patch.KeyReference != nil {
		cfg.KeyReference = *patch.KeyReference
	}

	if patch.Name != nil && *patch.Name != id {
		cfg.Name = *patch.Name

		if err := s.repo.Delete(id); err != nil {
			return err
		}
	}

	return s.repo.Save(cfg)
}

func (s *ProviderService) DeleteProvider(id ProviderID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	providerConf, err := s.repo.Get(id)
	if err != nil {
		return err
	}

	for modelName := range providerConf.Models {
		s.modelSvc.delete(resolveID(id, modelName))
	}

	return s.repo.Delete(id)
}

func (s *ProviderService) DeleteModel(providerID ProviderID, modelName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	providerConf, err := s.repo.Get(providerID)
	if err != nil {
		return err
	}

	delete(providerConf.Models, modelName)

	if err := s.repo.Save(providerConf); err != nil {
		return err
	}

	s.modelSvc.delete(resolveID(providerID, modelName))

	return nil
}

func (s *ProviderService) SetModel(providerID ProviderID, modelName string, modelCfg Config) error {
	// base validation
	if modelName == "" {
		return ErrEmptyModelName
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	providerConf, err := s.repo.Get(providerID)
	if err != nil {
		return err
	}

	if err := s.modelSvc.add(
		providerConf.APIType,
		providerConf.BaseURL,
		providerConf.KeyReference,
		resolveID(providerID, modelName),
		newModelSettings(modelName, modelCfg),
	); err != nil {
		return err
	}

	providerConf.Models[modelName] = modelCfg

	return s.repo.Save(providerConf)
}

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

func (s *ProviderService) loadModels(cfg ProviderConfig) []*LoadError {
	loadErrs := []*LoadError{}
	for modelName, modelCfg := range cfg.Models {
		if err := s.modelSvc.add(
			cfg.APIType,
			cfg.BaseURL,
			cfg.KeyReference,
			resolveID(cfg.Name, modelName),
			newModelSettings(modelName, modelCfg),
		); err != nil {
			loadErrs = append(loadErrs, &LoadError{
				Provider:  string(cfg.Name),
				ModelName: modelName,
				err:       err,
			})
		}
	}
	return loadErrs
}

func resolveID(providerName ProviderID, modelName string) ID {
	return ID(path.Join(string(providerName), modelName))
}

func newModelSettings(modelName string, cfg Config) agent.ModelSettings {
	modelSettings := agent.ModelSettings(cfg)
	modelSettings["model"] = modelName

	return modelSettings
}
