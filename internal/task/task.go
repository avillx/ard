package task

import (
	"ard/internal/agent"
	"ard/internal/profile"
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"
)

var (
	// ErrTaskNotExist is returned when task not found in repository.
	ErrTaskNotExist = errors.New("task does not exist")

	// ErrTaskExist is returned when creating an already existing task.
	ErrTaskExist = errors.New("task already exists")

	// ErrInvalidConfig is returned when config validation failed.
	ErrInvalidConfig = errors.New("invalid config")

	// ErrProfileNotFound is returned when created task contains a nonexistent profile.
	ErrProfileNotFound = errors.New("profile not found")
)

type Repo interface {
	All() (map[string]Config, error)
	Get(id string) (Config, error)
	Delete(id string) error
	Save(t Config) error
}

type Config struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Profile     profile.ID `json:"profile"`
	Reglament   string     `json:"schedule"`
	Request     string     `json:"request"`
	Oneshot     bool       `json:"oneshot"`
}

func (c Config) Equals(other Config) bool {
	return reflect.DeepEqual(c, other)
}

func (c Config) validate(cronFactory agent.CronFactory) error {
	if c.Name == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidConfig)
	}
	if c.Description == "" {
		return fmt.Errorf("%w: description is required", ErrInvalidConfig)
	}
	if c.Profile == "" {
		return fmt.Errorf("%w: profile required", ErrInvalidConfig)
	}
	if _, err := cronFactory(c.Reglament); err != nil {
		return fmt.Errorf("%w: invalid cron", ErrInvalidConfig)
	}
	if c.Request == "" {
		return fmt.Errorf("%w: request required", ErrInvalidConfig)
	}

	return nil
}

type Patch struct {
	Name        *string     `json:"name,omitempty"`
	Description *string     `json:"description,omitempty"`
	Profile     *profile.ID `json:"profile,omitempty"`
	Reglament   *string     `json:"schedule,omitempty"`
	Request     *string     `json:"request,omitempty"`
	Oneshot     *bool       `json:"oneshot,omitempty"`
}

func applyPatch(cfg Config, patch Patch) Config {
	if patch.Name != nil {
		cfg.Name = *patch.Name
	}

	if patch.Description != nil {
		cfg.Description = *patch.Description
	}

	if patch.Profile != nil {
		cfg.Profile = *patch.Profile
	}

	if patch.Reglament != nil {
		cfg.Reglament = *patch.Reglament
	}

	if patch.Request != nil {
		cfg.Request = *patch.Request
	}

	if patch.Oneshot != nil {
		cfg.Oneshot = *patch.Oneshot
	}

	return cfg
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
