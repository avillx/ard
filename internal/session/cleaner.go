package session

import (
	"ard/internal/agent"
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

const maintenceCronExpression = "0 12/2 * * *"

type SessionsCleaner struct {
	sessRepo           SessionsRepo
	sessRetention      time.Duration
	logger             *slog.Logger
	maintenceScheduler agent.Cron

	mu sync.Mutex
}

func NewSessionsCleaner(
	sessRepo SessionsRepo,
	sessRetention time.Duration,
	cronFactory agent.CronFactory,

	logger *slog.Logger,
) (*SessionsCleaner, error) {
	scheduler, err := cronFactory(maintenceCronExpression)
	if err != nil {
		return nil, err
	}

	return &SessionsCleaner{
		sessRepo:           sessRepo,
		maintenceScheduler: scheduler,
		sessRetention:      sessRetention,
		logger:             logger.WithGroup("session_cleaner"),
	}, nil
}

func (c *SessionsCleaner) Clean(retention time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	headers, err := c.sessRepo.Headers()
	if err != nil {
		if brokenHeadersErr, ok := errors.AsType[*BrokenHeadersError](err); ok {
			c.logger.Info("broken sessions finded")
			c.handleBrokenSessions(brokenHeadersErr)
		}

		// attempt to get headers after broken session elemination
		headers, err = c.sessRepo.Headers()
		if err != nil {
			return err
		}
	}
	c.eliminateDepricatedSessions(retention, headers)
	return nil
}

func (c *SessionsCleaner) handleBrokenSessions(brokenHeadersErr *BrokenHeadersError) {
	for _, brokenHeaderErr := range brokenHeadersErr.Errors {
		logger := c.logger.With(
			"session", brokenHeaderErr.SessID,
			"cause", brokenHeaderErr.Unwrap(),
		)

		if err := c.sessRepo.Delete(brokenHeaderErr.SessID); err != nil {
			logger.Error("deletion broken session", "error", err)
			continue
		}

		logger.Warn("broken session deleted")
	}
}

func (c *SessionsCleaner) eliminateDepricatedSessions(
	retention time.Duration,
	headers []Header,
) {
	cutDate := time.Now().Add(-retention)
	for _, h := range headers {
		if h.UpdatedAt().After(cutDate) {
			continue
		}

		logger := c.logger.With("session", h.ID())

		if err := c.sessRepo.Delete(h.ID()); err != nil {
			logger.Error("deletion deprecated session", "error", err)
			continue
		}
		logger.Info("deprecated session deleted")
	}
}

func (c *SessionsCleaner) Run(ctx context.Context) error {
	for {
		select {
		case <-time.After(c.maintenceScheduler.NextTime()):
			if err := c.Clean(c.sessRetention); err != nil {
				c.logger.ErrorContext(ctx, "clean session", "error", err)
			}
		case <-ctx.Done():
			return nil
		}
	}
}
