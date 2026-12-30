package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

const (
	ShutdownTimeoutDuration = 10 * time.Second
	ReadRequestTimeout      = 1 * time.Second
)

type Server struct {
	httpServer http.Server
	logger     *slog.Logger
}

func NewServer(httpHandler http.Handler, port int, logger *slog.Logger) *Server {
	srv := &Server{
		logger: logger,
		httpServer: http.Server{
			Addr:              fmt.Sprintf(":%d", port),
			Handler:           httpHandler,
			ReadHeaderTimeout: ReadRequestTimeout,
			ReadTimeout:       ReadRequestTimeout,
		},
	}
	srv.httpServer.RegisterOnShutdown(func() {
		srv.logger.Info("ARD server shutting down")
	})
	return srv
}

func (s *Server) Run(ctx context.Context) error {
	errCh := make(chan error, 1)
	go func() {
		s.logger.InfoContext(
			ctx,
			"ARD server is running",
			"address",
			fmt.Sprintf("http://0.0.0.0%s", s.httpServer.Addr),
		)
		if err := s.httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), ShutdownTimeoutDuration)
		defer cancel()
		return s.httpServer.Shutdown(shutdownCtx)
	}
}
