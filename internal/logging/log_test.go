package logging_test

import (
	"ard/internal/logging"
	"context"
	"log/slog"
	"testing"
)

type countingWriter struct {
	count int
}

func (w *countingWriter) Write(p []byte) (int, error) {
	w.count++
	return len(p), nil
}

type countingHandler struct {
	count int
}

func (h *countingHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *countingHandler) Handle(context.Context, slog.Record) error {
	h.count++
	return nil
}

func (h *countingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h *countingHandler) WithGroup(string) slog.Handler { return h }

func TestWrapForAgentLogHandlerWritesToBoth(t *testing.T) {
	writer := &countingWriter{}
	handler := &countingHandler{}

	logger := slog.New(logging.WrapForAgentLogHandler(handler, writer))
	logger.Info("hello")

	if handler.count != writer.count {
		t.Fatalf("handler count = %d, want %d", handler.count, writer.count)
	}
}
