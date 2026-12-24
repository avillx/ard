package main

import (
	"ard/internal/logging"
	"ard/internal/migrations"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

var (
	// ErrDataPathRequired returned when datapath flag is not provided.
	ErrDataPathRequired = errors.New("data path is required")

	// ErrDataPathNotFound returned when can't open path as fs root.
	ErrDataPathUnreachible = errors.New("can't open data path")
)

// DataPath is path to agent data folder where stored data for migration.
var DataPath = flag.String("datapath", "", "path to agent folder") //nolint: gochecknoglobals // i know what i do mf

func main() {
	ctx := context.Background()
	if err := run(ctx); err != nil {
		slog.Error("run error", "error", err) //nolint: sloglint // app can die before logging configured
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	// create context
	ctx, stop := signal.NotifyContext(
		ctx,
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	logger := slog.New(logging.NewHandler(false, slog.LevelInfo, true))
	slog.SetDefault(logger)

	flag.Parse()
	if *DataPath == "" {
		return ErrDataPathRequired
	}
	logger.InfoContext(ctx, "Migrate", "path", *DataPath)

	rootDir, err := os.OpenRoot(*DataPath)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDataPathUnreachible, err)
	}

	return migrations.Apply(rootDir, logger)
}
