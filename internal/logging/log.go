package logging

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
)

func NewHandler(
	logJSON bool,
	level slog.Level,
	addSource bool,
) slog.Handler {
	opts := &slog.HandlerOptions{
		AddSource: addSource,
		Level:     level,
	}

	if logJSON {
		return slog.NewJSONHandler(os.Stdout, opts)
	}

	return slog.NewTextHandler(os.Stdout, opts)
}

func WrapForAgentLogHanlder(h slog.Handler, w io.Writer) slog.Handler {
	secondHanlder := slog.NewTextHandler(
		w,
		&slog.HandlerOptions{
			AddSource: false,
			Level:     slog.LevelInfo,
		},
	)

	return newMultiHandler([]slog.Handler{h, secondHanlder})
}

var _ slog.Handler = (*multiHandler)(nil)

type multiHandler struct {
	handlers []slog.Handler
}

func newMultiHandler(hanlders []slog.Handler) *multiHandler {
	return &multiHandler{handlers: hanlders}
}

func (m *multiHandler) Enabled(ctx context.Context, lvl slog.Level) bool {
	for _, h := range m.handlers {
		if h.Enabled(ctx, lvl) {
			return true
		}
	}
	return false
}

func (m *multiHandler) Handle(ctx context.Context, r slog.Record) error {
	var errs []error
	for _, h := range m.handlers {
		if h.Enabled(ctx, r.Level) {
			errs = append(errs, h.Handle(ctx, r.Clone()))
		}
	}
	return errors.Join(errs...)
}

func (m *multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	hs := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		hs[i] = h.WithAttrs(attrs)
	}
	return &multiHandler{handlers: hs}
}

func (m *multiHandler) WithGroup(name string) slog.Handler {
	hs := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		hs[i] = h.WithGroup(name)
	}
	return &multiHandler{handlers: hs}
}
