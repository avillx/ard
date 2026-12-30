package session

import (
	"ard/internal/agent"
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

const maintenanceCronExpression = "0 12/2 * * *"

type SessionsCleaner struct {
	sessRepo             SessionsRepo
	sessRetention        time.Duration
	logger               *slog.Logger
	maintenanceScheduler agent.Cron

	mu sync.Mutex
}

func NewSessionsCleaner(
	sessRepo SessionsRepo,
	sessRetention time.Duration,
	cronFactory agent.CronFactory,

	logger *slog.Logger,
) *SessionsCleaner {
	return &SessionsCleaner{
		sessRepo:             sessRepo,
		maintenanceScheduler: agent.MustCron(maintenanceCronExpression, cronFactory),
		sessRetention:        sessRetention,
		logger:               logger.WithGroup("session_cleaner"),
	}
}

func (c *SessionsCleaner) Clean(retention time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	headers, err := c.sessRepo.Headers()
	if err != nil {
		if brokenHeadersErr, ok := errors.AsType[*BrokenHeadersError](err); ok {
			c.logger.Info("broken sessions found")
			c.handleBrokenSessions(brokenHeadersErr)
		}

		// attempt to get headers after broken session elimination
		headers, err = c.sessRepo.Headers()
		if err != nil {
			return err
		}
	}
	c.eliminateDeprecatedSessions(retention, headers)
	return nil
}

func (c *SessionsCleaner) handleBrokenSessions(brokenHeadersErr *BrokenHeadersError) {
	for _, brokenHeaderErr := range brokenHeadersErr.Errors {
		logger := c.logger.With(
			"session", brokenHeaderErr.SessID,
			"cause", brokenHeaderErr.Unwrap(),
		)

		if err := c.sessRepo.Delete(brokenHeaderErr.SessID); err != nil {
			logger.Error("deleting broken session", "error", err)
			continue
		}

		logger.Warn("broken session deleted")
	}
}

func (c *SessionsCleaner) eliminateDeprecatedSessions(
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
			logger.Error("deleting deprecated session", "error", err)
			continue
		}
		logger.Info("deprecated session deleted")
	}
}

func (c *SessionsCleaner) Run(ctx context.Context) error {
	for {
		select {
		case <-time.After(c.maintenanceScheduler.NextTime()):
			if err := c.Clean(c.sessRetention); err != nil {
				c.logger.ErrorContext(ctx, "clean session", "error", err)
			}
		case <-ctx.Done():
			return nil
		}
	}
}
