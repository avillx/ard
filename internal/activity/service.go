package activity

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/session"
	"context"
	"log/slog"
	"sync"
	"time"
)

var _ chat.ActivityLogger = (*Service)(nil)

type Service struct {
	modelName string
	enabled   bool

	aggregator *Aggregator

	cfgRepo   ConfigRepo
	modelRepo agent.ModelRegistry
	mu        sync.RWMutex

	logger *slog.Logger
}

func NewService(
	aggregator *Aggregator,
	modelRepo agent.ModelRegistry,
	cfgRepo ConfigRepo,
	logger *slog.Logger,
) *Service {
	return &Service{
		aggregator: aggregator,
		cfgRepo:    cfgRepo,
		modelRepo:  modelRepo,
		logger:     logger.WithGroup("activity"),
	}
}

func (s *Service) Run(ctx context.Context) error {
	if err := s.Reload(ctx); err != nil {
		s.logger.ErrorContext(ctx, "service is not loaded", "error", err)
		// this case does not return because the service can be reloaded
	}
	<-ctx.Done()
	return nil
}

func (s *Service) Commit(sessID session.ID, msgs []agent.Message) {
	if !s.Config().Enabled {
		// if service disabled then drop commits silently
		return
	}
	s.aggregator.Aggregate(sessID, msgs)
}

func (s *Service) Reload(ctx context.Context) error {
	cfg, err := s.cfgRepo.Load()
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if cfg.IsZero() {
		s.logger.WarnContext(ctx, "config is not specified, activity logging is disabled")
		return nil
	}

	model, err := s.modelRepo.Get(cfg.ModelName)
	if err != nil {
		return err
	}

	interval := time.Duration(cfg.Interval) * time.Second

	s.aggregator.SetModel(model)
	s.modelName = cfg.ModelName
	s.aggregator.SetInterval(interval)
	s.enabled = cfg.Enabled

	s.logger.InfoContext(ctx, "reloaded")

	return nil
}

func (s *Service) SaveConfig(cfg Config) error {
	_, err := s.modelRepo.Get(cfg.ModelName)
	if err != nil {
		return err
	}

	return s.cfgRepo.Save(cfg)
}

func (s *Service) Config() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return Config{
		Interval:  int64(s.aggregator.GetInterval() / time.Second),
		ModelName: s.modelName,
		Enabled:   s.enabled,
	}
}
