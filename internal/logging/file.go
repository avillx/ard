package logging

import (
	"ard/internal/agent"
	"ard/internal/files"
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"
)

const (
	AgentLogFile            = "sys.log"
	logFilePerm             = 0o640
	maintenceCronExpression = "0 12/2 * * *"
)

var _ io.Writer = (*MaintainedLogFile)(nil)

type MaintainedLogFile struct {
	storage            files.OpenFileStorage
	fileName           string
	maintenceScheduler agent.Cron
	maxLines           int

	// this logger is expected as core logger
	// over LogFile. That created for flush logs for files only
	logger *slog.Logger

	mu sync.Mutex
}

func NewMaintainedLogFile(
	storage files.OpenFileStorage,
	maxLines int,
	cronFactory agent.CronFactory,
	logger *slog.Logger,
) (*MaintainedLogFile, error) {
	schedulder, err := cronFactory(maintenceCronExpression)
	if err != nil {
		return nil, err
	}

	return &MaintainedLogFile{
		storage:            storage,
		fileName:           AgentLogFile,
		maintenceScheduler: schedulder,
		maxLines:           maxLines,
		logger:             logger,
	}, nil
}

func (s *MaintainedLogFile) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := s.storage.OpenFile(s.fileName, files.O_APPEND|files.O_CREATE|files.O_WRONLY, logFilePerm)
	if err != nil {
		return 0, fmt.Errorf("open log file: %w", err)
	}
	defer f.Close()

	return f.Write(p)
}

func (s *MaintainedLogFile) Run(ctx context.Context) {
	for {
		select {
		case <-time.After(s.maintenceScheduler.NextTime()):
			if err := s.Trim(); err != nil {
				s.logger.ErrorContext(ctx, "log file", "error", err)
			}
		case <-ctx.Done():
			return
		}
	}
}

func (s *MaintainedLogFile) Trim() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := s.storage.OpenFile(s.fileName, files.O_CREATE|files.O_RDWR, logFilePerm)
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
		// +1 for cutted "\n"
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
