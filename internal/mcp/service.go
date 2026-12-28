package mcp

import (
	"ard/internal/agent"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"
)

type ConfigRepo interface {
	Load() (map[ServerID]ServerGatewayConfig, error)
	Save(ServerID, ServerGatewayConfig) error
	Delete(ServerID) error
}

// how long a single MCP server is given to establish a connection.
const (
	serverConnectTimeout = 10 * time.Minute
	initChanCopacity     = 8
)

type Service struct {
	toolRegestry agent.ToolRegistry
	configRepo   ConfigRepo
	logger       *slog.Logger
	fileSink     FileSink

	initServerCh chan func(context.Context)
	servers      map[ServerID]Server
	mu           sync.RWMutex
}

func NewService(
	toolRegestry agent.ToolRegistry,
	repo ConfigRepo,
	fileSink FileSink,
	logger *slog.Logger,
) *Service {
	return &Service{
		toolRegestry: toolRegestry,
		configRepo:   repo,
		logger:       logger.WithGroup("mcp"),
		servers:      make(map[ServerID]Server),
		initServerCh: make(chan func(context.Context), initChanCopacity),
		fileSink:     fileSink,
	}
}

func (s *Service) Run(ctx context.Context) error {
	cfgs, err := s.configRepo.Load()
	if err != nil {
		// is logged only and not return error because config can be fixed and
		// then service reload fix this issue.
		s.logger.ErrorContext(ctx, "mcp servers is not loaded", "error", err)
	} else {
		s.connectServers(ctx, cfgs)
	}

	for {
		select {
		// run server.Run with root app context
		case initSrv := <-s.initServerCh:
			go initSrv(ctx)
		case <-ctx.Done():
			return nil
		}
	}
}

func (s *Service) List() []Server {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return slices.Collect(maps.Values(s.servers))
}

func (s *Service) Reload(ctx context.Context) error {
	cfgs, err := s.configRepo.Load()
	if err != nil {
		return err
	}

	loadCandidates := map[ServerID]ServerGatewayConfig{}

	func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		// shutdown deleted servers
		for id, srv := range s.servers {
			if _, ok := cfgs[id]; !ok {
				srv.Shutdown()
				delete(s.servers, id)
			}
		}

		// gather load candidates
		for id, cfg := range cfgs {
			srv, ok := s.servers[id]
			// new added servers
			if !ok {
				loadCandidates[id] = cfg
				continue
			}

			// if config has updated
			if !cfg.Equals(srv.Config()) {
				srv.Shutdown()
				delete(s.servers, id)
				loadCandidates[id] = cfg
			}
		}
	}()

	s.connectServers(ctx, loadCandidates)
	s.logger.InfoContext(ctx, "reloaded")

	return nil
}

func (s *Service) connectServers(ctx context.Context, cfgs map[ServerID]ServerGatewayConfig) {
	var wg sync.WaitGroup

	for id, cfg := range cfgs {
		wg.Go(func() {
			if err := s.connectServer(ctx, id, cfg); err != nil {
				s.logger.ErrorContext(ctx, "connect server", "server", id, "error", err)
			}
		})
	}

	wg.Wait()
}

func (s *Service) connectServer(ctx context.Context, id ServerID, cfg ServerGatewayConfig) error {
	if err := cfg.Validate(ctx); err != nil {
		return err
	}

	srv := NewServer(id, cfg, s.fileSink)

	initResultCh := make(chan error)

	s.initServerCh <- func(runCtx context.Context) {
		if err := srv.Run(runCtx, initResultCh); err != nil {
			s.logger.ErrorContext(runCtx, "run error", "server", srv.ID(), "error", err)
		}

		s.mu.Lock()
		defer s.mu.Unlock()
		allToolServers := s.toolRegestry.AllToolServers()
		if actual, ok := allToolServers[string(srv.ID())]; ok && srv == actual {
			s.toolRegestry.Disconnect(string(srv.ID()))
		}
	}

	var err error
	select {
	case initErr := <-initResultCh:
		err = initErr
	case <-ctx.Done():
		return ctx.Err()
	}

	if err != nil {
		return err
	}

	s.toolRegestry.Disconnect(string(srv.ID()))

	s.mu.Lock()
	defer s.mu.Unlock()
	if previous, ok := s.servers[srv.ID()]; ok {
		previous.Shutdown()
	}
	s.servers[srv.ID()] = srv

	// connect to tool service
	if err := s.toolRegestry.Connect(string(srv.ID()), srv); err != nil {
		srv.Shutdown()
		return fmt.Errorf("mcp: register tools: %w", err)
	}

	s.logger.InfoContext(ctx, "connected", "server", srv.ID())

	return nil
}

func (s *Service) DeleteServer(id ServerID) error {
	return s.configRepo.Delete(id)
}

func (s *Service) SetServer(ctx context.Context, id ServerID, cfg ServerGatewayConfig) error {
	var depricatedSrv Server
	func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		if srv, ok := s.servers[id]; ok {
			depricatedSrv = srv
		}
	}()

	ctx, cancel := context.WithTimeout(ctx, serverConnectTimeout)
	defer cancel()

	// NOTE: mcp service has detect of already connected servers
	// and not trying to override succecceful working servers
	// thaths the reason to connect it here directly.
	// Cause if something going wrong func return error and not
	// trying to swallow it on reload attempt. Reload leaves
	// this connection untouched
	if err := s.connectServer(ctx, id, cfg); err != nil {
		return err
	}

	// NOTE: if something goes worng on edit server config then it
	// never set on s.servers a new bad server
	// connectServer can't return error after server is setted. if behaviour
	// has been changed then this solutuin should changed too
	// To prvent gorutine leak it shutdown's here
	if depricatedSrv != nil {
		depricatedSrv.Shutdown()
	}

	return s.configRepo.Save(id, cfg)
}
