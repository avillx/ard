package tools

import (
	"ard/internal/agent"
	"errors"
	"fmt"
	"maps"
	"sync"
)

var ErrToolServerAlreadyConnected = errors.New("tool server already connected")

var _ agent.ToolRegistry = (*Service)(nil)

type Service struct {
	servers map[string]agent.ToolServer

	mu sync.RWMutex
}

func NewService() *Service {
	return &Service{
		servers: make(map[string]agent.ToolServer),
	}
}

func (s *Service) AllToolServers() map[string]agent.ToolServer {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return maps.Clone(s.servers)
}

func (s *Service) ToolServers(names ...string) ([]agent.ToolServer, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// validate existence
	errs := []error{}
	servers := []agent.ToolServer{}
	for _, n := range names {
		if srv, ok := s.servers[n]; ok {
			servers = append(servers, srv)
			continue
		}
		errs = append(errs, fmt.Errorf("tool server %s: %w", n, agent.ErrToolServerIsNotExist))
	}

	return servers, errors.Join(errs...)
}

func (s *Service) Connect(serverName string, server agent.ToolServer) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.servers[serverName]; exists {
		return fmt.Errorf("tool server %s: %w", serverName, ErrToolServerAlreadyConnected)
	}
	s.servers[serverName] = server

	return nil
}

func (s *Service) Disconnect(serverName string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.servers, serverName)
}

func MustConnect(s *Service, name string, ts agent.ToolServer) {
	if err := s.Connect(name, ts); err != nil {
		panic(err)
	}
}
