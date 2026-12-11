package logging

import (
	"ard/internal/agent"
	"io"
	"log/slog"
	"os"
	"strconv"
)

type LoggerConfig struct {
	LogJSON   bool
	Level     slog.Level
	AddSource bool
	Indented  bool
}

func NewHandler(cfg LoggerConfig) slog.Handler {
	opts := &slog.HandlerOptions{
		ReplaceAttr: replaceAttrs,
		AddSource:   cfg.AddSource,
		Level:       cfg.Level,
	}

	if cfg.LogJSON {
		return slog.NewJSONHandler(os.Stdout, opts)
	}

	return slog.NewTextHandler(os.Stdout, opts)
}

func WithAgentLog(h slog.Handler, w io.Writer) slog.Handler {
	simpleHandler := NewSimpleHandler(
		w,
		slog.LevelInfo,
	)

	return newMultiHandler([]slog.Handler{h, simpleHandler})
}

func replaceAttrs(_ []string, a slog.Attr) slog.Attr {
	switch v := a.Value.Any().(type) {
	// message
	case []agent.Message:
		attrs := []slog.Attr{}
		for i, m := range v {
			attrs = append(attrs, contentPartsToAtts(strconv.Itoa(i), m.Content()))
		}
		return slog.GroupAttrs(a.Key, attrs...)

	// contentPart
	case []agent.ContentPart:
		return contentPartsToAtts(a.Key, v)
	default:
		return a
	}
}

func contentPartsToAtts(key string, parts []agent.ContentPart) slog.Attr {
	items := make([]any, len(parts))
	for i, p := range parts {
		items[i] = map[string]any{
			"Text":         p.Text,
			"ContainImage": p.ImageURL != "",
		}
	}
	return slog.Attr{
		Key:   key,
		Value: slog.AnyValue(items),
	}
}
