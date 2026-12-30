package files_test

import (
	"ard/internal/agent"
	"ard/internal/files"
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"testing/synctest"
	"time"
)

const testMaxLines = 10

type stubCron struct {
	next time.Duration
	expr string
}

func (c *stubCron) NextTime() time.Duration { return c.next }

func (c *stubCron) Expression() string { return c.expr }

func fixedCronFactory(d time.Duration) agent.CronFactory {
	return func(expr string) (agent.Cron, error) {
		return &stubCron{next: d, expr: expr}, nil
	}
}

func TestMaintainedLogFile_RunTrimsExcessLines(t *testing.T) {
	storage := files.NewStorage()
	if err := storage.Init(context.Background(), t.TempDir()); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	SetRecursiveChmod(storage, t)

	logFile := files.NewMaintainedLogFile(
		storage,
		testMaxLines,
		fixedCronFactory(time.Second),
		slog.New(slog.DiscardHandler),
	)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	synctest.Test(t, func(t *testing.T) {
		go func() {
			done <- logFile.Run(ctx)
		}()

		for range testMaxLines + 1 {
			if _, err := logFile.Write([]byte("line\n")); err != nil {
				t.Fatalf("Write() error = %v", err)
			}
		}

		time.Sleep(time.Second) // cron fires instantly inside the bubble
		synctest.Wait()         // let Run finish Trim before inspecting the file

		cancel()
		if err := <-done; err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	})

	f, err := storage.Root().OpenFile(files.AgentLogFile, os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("open log file: %v", err)
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		t.Fatalf("read log file: %v", err)
	}

	if got := bytes.Count(data, []byte{'\n'}); got != testMaxLines {
		t.Fatalf("expected %d lines after trim, got %d", testMaxLines, got)
	}
}
