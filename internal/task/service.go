package task

import (
	"ard/internal/agent"
	"ard/internal/profile"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
)

type Executor interface {
	Execute(ctx context.Context, t Config)
}

type taskRuntime struct {
	cancel  context.CancelFunc
	stopped chan struct{}
	config  Config
}

type Service struct {
	runtimes map[string]*taskRuntime

	repo                Repo
	executor            Executor
	cronFactory         agent.CronFactory
	profileExistChecker profile.ExistChecker

	logger *slog.Logger

	mu sync.Mutex
}

func NewService(
	repo Repo,
	executor Executor,
	cronFactory agent.CronFactory,
	profileExistChecker profile.ExistChecker,
	profileSourceOfTruth profile.SourceOfTruth,
	logger *slog.Logger,
) *Service {
	svc := &Service{
		repo:                repo,
		runtimes:            map[string]*taskRuntime{},
		cronFactory:         cronFactory,
		executor:            executor,
		profileExistChecker: profileExistChecker,
		logger:              logger.WithGroup("tasks"),
	}
	profileSourceOfTruth.AttachSyncer(svc)
	return svc
}

func (s *Service) Run(ctx context.Context) error {
	tasks, err := s.repo.All()
	if err != nil {
		s.logger.ErrorContext(ctx, "tasks not loaded", "error", err)
	} else {
		s.startTasks(tasks)
	}
	<-ctx.Done()
	return nil
}

func (s *Service) Reload(ctx context.Context) error {
	tasks, err := s.repo.All()
	if err != nil {
		return err
	}

	loadCandidates := map[string]Config{}

	s.mu.Lock()
	defer s.mu.Unlock()

	// stop deleted tasks
	for name, rt := range s.runtimes {
		if _, ok := tasks[rt.config.Name]; !ok {
			s.logger.InfoContext(ctx, "task deleted", "task", name)
			s.stopRuntime(name)
		}
	}

	for name, taskCfg := range tasks {
		rt, ok := s.runtimes[name]
		// new task
		if !ok {
			loadCandidates[name] = taskCfg
			continue
		}

		if taskCfg.Equals(rt.config) {
			continue
		}

		s.stopRuntime(name)
		loadCandidates[name] = taskCfg
	}

	s.startTasks(loadCandidates)

	s.logger.InfoContext(ctx, "reloaded")

	return nil
}

// run all tasks from config.
func (s *Service) startTasks(cfgs map[string]Config) {
	for _, t := range cfgs {
		if err := s.startTask(t); err != nil {
			s.logger.Error("start up", "task", t.Name, "error", err)
		}
	}
}

func (s *Service) stopRuntime(name string) {
	rt, ok := s.runtimes[name]
	if !ok {
		return
	}
	rt.cancel()
	<-rt.stopped
	delete(s.runtimes, name)
}

func (s *Service) startTask(cfg Config) error {
	cron, err := s.cronFactory(cfg.Reglament)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	rt := &taskRuntime{
		config:  cfg,
		cancel:  cancel,
		stopped: stopped,
	}
	s.runtimes[cfg.Name] = rt

	go func() {
		runLoop(ctx, cron, cfg, s.executor.Execute)
		close(stopped)

		s.mu.Lock()
		defer s.mu.Unlock()

		// if task was stopped external (stop invoked not by task itself) then
		// in runtimes, rt pointer not the same.
		// external stopper must:
		// - take lock
		// - eliminate rt pointer from runtimes or shift it to actual
		if s.runtimes[cfg.Name] != rt {
			return
		}

		s.logger.Info("disabling", "task", cfg.Name)

		// no need to delete runtime pointer from s.runtimes.
		// Because Reload() does this anyway.
		if err := s.repo.Delete(cfg.Name); err != nil {
			s.logger.Error("disabling", "task", cfg.Name, "error", err)
			// to prevent dead task leak on failed delete task.
			// at this point delete it from runtimes
			delete(s.runtimes, cfg.Name)
		}
	}()

	s.logger.Info("activated", "task", cfg.Name)

	return nil
}

func (s *Service) List() ([]Config, error) {
	taskMap, err := s.repo.All()
	if err != nil {
		return nil, err
	}

	taskConfigs := slices.Collect(maps.Values(taskMap))
	if taskConfigs == nil {
		taskConfigs = []Config{}
	}

	return taskConfigs, nil
}

func (s *Service) Add(cfg Config) error {
	if err := cfg.validate(s.cronFactory); err != nil {
		return err
	}

	if err := s.validateProfile(cfg.Profile); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.validateIdentity(cfg.Name); err != nil {
		return err
	}

	return s.repo.Save(cfg)
}

func (s *Service) Patch(name string, patch Patch) error {
	if patch.Profile != nil {
		if err := s.validateProfile(*patch.Profile); err != nil {
			return err
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	cfg, err := s.repo.Get(name)
	if err != nil {
		return err
	}

	next := applyPatch(cfg, patch)

	if next.Equals(cfg) {
		// no need to update
		return nil
	}

	if err := next.validate(s.cronFactory); err != nil {
		return err
	}

	if patch.Name != nil && *patch.Name != cfg.Name {
		if err := s.validateIdentity(*patch.Name); err != nil {
			return err
		}

		// delete deprecated task from repo
		if err := s.repo.Delete(cfg.Name); err != nil {
			return err
		}
	}

	return s.repo.Save(next)
}

func (s *Service) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.repo.Delete(name)
}

func (s *Service) validateProfile(profileID profile.ID) error {
	exist, err := s.profileExistChecker.IsExist(profileID)
	if err != nil {
		return err
	}

	if !exist {
		return fmt.Errorf("profile %s: %w", profileID, ErrProfileNotFound)
	}
	return nil
}

func (s *Service) validateIdentity(id string) error {
	if _, err := s.repo.Get(id); err != nil {
		if errors.Is(err, ErrTaskNotExist) {
			return nil
		}
		return err
	}
	return fmt.Errorf("task %s: %w", id, ErrTaskExist)
}

var _ profile.Syncer = (*Service)(nil)

// DeleteProfile implements profile.Syncer to delete tasks that use an already deleted profile.
func (s *Service) DeleteProfile(deletedProfileID profile.ID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tasks, err := s.repo.All()
	if err != nil {
		return err
	}

	var errs []error
	for taskName, task := range tasks {
		if task.Profile != deletedProfileID {
			continue
		}
		if err := s.repo.Delete(taskName); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
