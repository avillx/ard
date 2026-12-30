package files

import (
	"ard/internal/agent"
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"time"
)

const (
	AgentLogFile              = "sys.log"
	maintenanceCronExpression = "0 12/2 * * *"
)

var _ io.Writer = (*MaintainedLogFile)(nil)

type MaintainedLogFile struct {
	storage              *Storage
	maintenanceScheduler agent.Cron
	maxLines             int

	// this logger is expected as core logger
	// over LogFile. That created for flush logs for files only
	logger *slog.Logger

	mu sync.Mutex
}

func NewMaintainedLogFile(
	storage *Storage,
	maxLines int,
	cronFactory agent.CronFactory,
	logger *slog.Logger,
) *MaintainedLogFile {
	return &MaintainedLogFile{
		storage:              storage,
		maintenanceScheduler: agent.MustCron(maintenanceCronExpression, cronFactory),
		maxLines:             maxLines,
		logger:               logger,
	}
}

func (s *MaintainedLogFile) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// To prevent access by agent
	tryChmod(s.storage.Root(), AgentLogFile, ModeARWX)
	defer tryChmod(s.storage.Root(), AgentLogFile, ModeARX)

	f, err := s.storage.Root().OpenFile(AgentLogFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, ModeARX)
	if err != nil {
		return 0, fmt.Errorf("open log file: %w", err)
	}
	defer f.Close()

	return f.Write(p)
}

func (s *MaintainedLogFile) Run(ctx context.Context) error {
	for {
		select {
		case <-time.After(s.maintenanceScheduler.NextTime()):
			if err := s.Trim(); err != nil {
				s.logger.ErrorContext(ctx, "log file", "error", err)
			}
		case <-ctx.Done():
			return nil
		}
	}
}

func (s *MaintainedLogFile) Trim() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// To prevent access by agent
	tryChmod(s.storage.Root(), AgentLogFile, ModeARWX)
	defer tryChmod(s.storage.Root(), AgentLogFile, ModeARX)

	f, err := s.storage.Root().OpenFile(AgentLogFile, os.O_CREATE|os.O_RDWR, ModeARX)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return err
	}

	linesCount := bytes.Count(data, []byte{'\n'})

	// no need to truncate
	if linesCount < s.maxLines {
		return nil
	}

	truncation := linesCount - s.maxLines
	idx := 0
	lines := bytes.SplitN(data, []byte{'\n'}, truncation+1)
	for _, line := range lines[:truncation] {
		// +1 for cut "\n"
		idx += len(line) + 1
	}

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}

	if _, err := f.Write(data[idx:]); err != nil {
		return err
	}

	return f.Truncate(int64(len(data) - idx))
}
