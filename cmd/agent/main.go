package main

import (
	"ard/internal/api"
	"ard/internal/config"
	"ard/internal/logging"
	"ard/internal/server"
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const (
	ShutdownTimeoutDuration = 10 * time.Second
	ReadRequestTimeout      = 1 * time.Second
)

func main() {
	ctx := context.Background()
	if err := run(ctx, os.Environ()); err != nil {
		log.Fatalf("run error: %v", err)
	}
}

func run(ctx context.Context, envs []string) error {
	ctx, stop := signal.NotifyContext(
		ctx,
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	cfg, err := config.NewConfig(envs)
	if err != nil {
		return fmt.Errorf("config error: %w", err)
	}

	// Logging
	logHandler := logging.NewHandler(logging.LoggerConfig{
		LogJSON:   cfg.LogJSON.Value,
		Level:     cfg.LogLevel.Value,
		AddSource: cfg.LogSource.Value,
		Indented:  cfg.LogIndented.Value,
	})
	logger := slog.New(logHandler)
	slog.SetDefault(logger)

	logger.WarnContext(ctx, "Run with config", "config", cfg)

	// App composing
	srv, err := server.New(ctx,
		cfg.Datapath.Value, int(cfg.MaxLogLines.Value), cfg.SessRetention.Value,
		cfg.CleanupInterval.Value, cfg.AgentShell.Value, cfg.AgentShellAttributes.Value,
		logger,
	)
	if err != nil {
		return err
	}

	// Orchestrated run all services that should working in runtime
	srv.Run(ctx)

	httpServer := http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port.Value),
		Handler:           api.NewHTTPHandler(logger, srv),
		ReadHeaderTimeout: ReadRequestTimeout,
		ReadTimeout:       ReadRequestTimeout,
	}

	logger.WarnContext(ctx, "start system")

	go func() {
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.ErrorContext(ctx, "server", "error", err)
		}
		stop()
		logger.WarnContext(ctx, "system shutdown")
	}()

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), ShutdownTimeoutDuration)
	defer cancel()

	return httpServer.Shutdown(shutdownCtx)
}
