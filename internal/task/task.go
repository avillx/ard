package task

import (
	"ard/internal/agent"
	"ard/internal/profile"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

var (
	ErrTaskNotExist      = errors.New("task is not exist")
	ErrTaskExist         = errors.New("task already exist")
	ErrRecipientNotExist = errors.New("recipient is not exist")
	ErrInvalidConfig     = errors.New("invalid config")
)

type Repo interface {
	All() (map[string]Config, error)
	Get(id string) (Config, error)
	Delete(id string) error
	Save(t Config) error
}

type Config struct {
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Recipients  []profile.ID `json:"recipients"`
	Reglament   string       `json:"schedule"`
	Request     string       `json:"request"`
	Oneshot     bool         `json:"oneshot"`
}

func (t Config) Equals(other Config) bool {
	return slices.Equal(t.Recipients, other.Recipients) &&
		t.Name == other.Name &&
		t.Description == other.Description &&
		t.Reglament == other.Reglament &&
		t.Request == other.Request &&
		t.Oneshot == other.Oneshot
}

type Patch struct {
	Name        *string       `json:"name,omitempty"`
	Description *string       `json:"description,omitempty"`
	Recipients  *[]profile.ID `json:"recipients,omitempty"`
	Reglament   *string       `json:"schedule,omitempty"`
	Request     *string       `json:"request,omitempty"`
	Oneshot     *bool         `json:"oneshot,omitempty"`
}

func applyPatch(cfg Config, patch Patch) Config {
	if patch.Name != nil {
		cfg.Name = *patch.Name
	}

	if patch.Description != nil {
		cfg.Description = *patch.Description
	}

	if patch.Recipients != nil {
		cfg.Recipients = append([]profile.ID{}, (*patch.Recipients)...)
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

func validateConfig(cfg Config, cronFactory func(string) (agent.Cron, error)) error {
	if cfg.Name == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidConfig)
	}
	if cfg.Description == "" {
		return fmt.Errorf("%w: description is required", ErrInvalidConfig)
	}
	if len(cfg.Recipients) == 0 {
		return fmt.Errorf("%w: must contain at least one recipient", ErrInvalidConfig)
	}
	if _, err := cronFactory(cfg.Reglament); err != nil {
		return fmt.Errorf("%w: invalid cron", ErrInvalidConfig)
	}
	if cfg.Request == "" {
		return fmt.Errorf("%w: request required", ErrInvalidConfig)
	}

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
