package task

import (
	"ard/internal/agent"
	"ard/internal/profile"
	"ard/internal/types"
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"
)

type Executor interface {
	Execute(ctx context.Context, t Config)
}

type taskRuntime struct {
	cancel  context.CancelFunc
	stopped chan struct{}
	config  Config
}

var _ profile.Sync = (*Service)(nil)

type Service struct {
	mu          sync.Mutex
	repo        Repo
	runtimes    map[string]*taskRuntime
	executor    Executor
	cronFactory agent.CronFactory
	profilesSvc *profile.Service
	logger      *slog.Logger
}

func NewService(
	repo Repo,
	executor Executor,
	cronFactory agent.CronFactory,
	profilesSvc *profile.Service,
	logger *slog.Logger,
) (*Service, error) {
	svc := &Service{
		repo:        repo,
		runtimes:    map[string]*taskRuntime{},
		cronFactory: cronFactory,
		executor:    executor,
		profilesSvc: profilesSvc,
		logger:      logger.WithGroup("tasks"),
	}

	profilesSvc.AttachSyncer(svc)

	tasks, err := repo.All()
	if err != nil {
		return nil, err
	}

	// TODO: this stuff should run in runtime. not in constuctor
	svc.runTasks(tasks)

	return svc, nil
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

	s.runTasks(loadCandidates)

	s.logger.InfoContext(ctx, "reloaded")

	return nil
}

// run all tasks from config.
func (s *Service) runTasks(cfgs map[string]Config) {
	for _, t := range cfgs {
		if err := s.start(t); err != nil {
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

func (s *Service) start(cfg Config) error {
	cron, err := s.cronFactory(cfg.Reglament)
	if err != nil {
		return ErrCron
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

		// if task was stoped external (stop invoked not by task itself) then
		// in runtimes, rt pointer not the same.
		// external stopper must:
		// - take lock
		// - eliminate rt pointer from runtimes or shift it to actual
		if s.runtimes[cfg.Name] != rt {
			return
		}

		s.logger.Info("disabling", "task", cfg.Name)

		// no need to delete runtime pointer from s.runtimes.
		// Because Reload() any way do this.
		if err := s.repo.Delete(cfg.Name); err != nil {
			s.logger.Error("disabling", "task", cfg.Name, "error", err)
			// to prevent died task leak on failed delete task.
			// this point delete it form runtimes
			delete(s.runtimes, cfg.Name)
		}
	}()

	s.logger.Info("activated", "task", cfg.Name)

	return nil
}

func runLoop(ctx context.Context, cron agent.Cron, cfg Config, onExecute func(context.Context, Config)) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(cron.NextTime()):
			onExecute(ctx, cfg)
			if cfg.Oneshot {
				return
			}
		}
	}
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
	if err := validateConfig(cfg, s.cronFactory); err != nil {
		return err
	}

	if err := s.validateRecipients(cfg.Recipients); err != nil {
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
	if patch.Recipients != nil {
		if err := s.validateRecipients(*patch.Recipients); err != nil {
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

	if err := validateConfig(next, s.cronFactory); err != nil {
		return err
	}

	if patch.Name != nil && *patch.Name != cfg.Name {
		if err := s.validateIdentity(*patch.Name); err != nil {
			return err
		}

		// delete depricated task from repo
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

func (s *Service) DeleteProfile(id profile.ID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tasks, err := s.repo.All()
	if err != nil {
		return err
	}

	var errs []error
	for taskName, task := range tasks {
		task.Recipients = slices.DeleteFunc(task.Recipients, func(recipientID profile.ID) bool {
			return recipientID == id
		})
		if len(task.Recipients) == 0 {
			if err := s.repo.Delete(taskName); err != nil {
				errs = append(errs, err)
			}
			continue
		}
		if err := s.repo.Save(task); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) validateRecipients(recipients []profile.ID) error {
	problems := map[string]string{}
	for _, r := range recipients {
		exist, err := s.profilesSvc.IsExist(r)
		if err != nil {
			return err
		}

		if !exist {
			problems[string(r)] = "is not exist"
		}
	}

	if len(problems) > 0 {
		return types.NewValidationError(problems)
	}

	return nil
}

func (s *Service) validateIdentity(id string) error {
	_, err := s.repo.Get(id)
	if err != nil {
		if errors.Is(err, ErrIsNotExist) {
			return nil
		}
		return err
	}
	return types.NewValidationError(map[string]string{id: "already exist"})
}
