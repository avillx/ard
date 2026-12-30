package secrets

import (
	"context"
	"log/slog"
	"maps"
	"sync"
)

type Repo interface {
	Load() (map[string]string, error)
	Save(map[string]string) error
}

type Subscriber interface {
	UpdateSecrets(map[string]string) error
}

type Service struct {
	secrets    map[string]string
	repo       Repo
	logger     *slog.Logger
	subscribes []Subscriber

	mu sync.RWMutex
}

func New(repo Repo, subs []Subscriber, logger *slog.Logger) *Service {
	return &Service{
		secrets:    map[string]string{},
		repo:       repo,
		subscribes: subs,
		logger:     logger.WithGroup("secrets"),
	}
}

func (s *Service) Run(ctx context.Context) error {
	if err := s.Reload(ctx); err != nil {
		s.logger.ErrorContext(ctx, "not loaded", "error", err)
		// this case does not return because the service can be reloaded
	}
	<-ctx.Done()
	return nil
}

func (s *Service) Reload(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	secrets, err := s.repo.Load()
	if err != nil {
		return nil
	}

	s.secrets = secrets

	s.logger.InfoContext(ctx, "reloaded")

	for _, s := range s.subscribes {
		if err := s.UpdateSecrets(secrets); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) Get(name string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	secret, ok := s.secrets[name]
	return secret, ok
}

func (s *Service) All() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	secrets := maps.Clone(s.secrets)
	return secrets
}

func (s *Service) Put(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.secrets[key] = value

	if err := s.repo.Save(s.secrets); err != nil {
		return err
	}

	s.logger.Info("updated", "secret", key)

	return nil
}

func (s *Service) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.secrets, key)

	if err := s.repo.Save(s.secrets); err != nil {
		return err
	}

	s.logger.Info("deleted", "secret", key)

	return nil
}
