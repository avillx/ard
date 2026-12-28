package mcp

import (
	"ard/internal/agent"
	"context"
	"fmt"
	"sync"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const HealthCheckInterval = 30 * time.Second

type ServerID string

var _ agent.ToolServer = Server(nil)

type Server interface {
	ID() ServerID
	Config() ServerGatewayConfig
	Run(context.Context, chan error) error
	Shutdown()
	agent.ToolServer
}

var _ Server = (*mcpServer)(nil)

type mcpServer struct {
	id ServerID

	tools       []agent.Tool
	cfg         ServerGatewayConfig
	instruction string

	sess *mcpsdk.ClientSession

	fileSink FileSink

	mu sync.RWMutex
}

func NewServer(id ServerID, cfg ServerGatewayConfig, fileSink FileSink) *mcpServer {
	return &mcpServer{
		id:       id,
		cfg:      cfg,
		fileSink: fileSink,
	}
}

func (s *mcpServer) Run(ctx context.Context, initErrCh chan error) error {
	initCtx, initCancel := context.WithTimeout(ctx, serverConnectTimeout)
	defer initCancel()

	if err := s.initWithCh(initCtx, initErrCh); err != nil {
		return err
	}

	monitoringCtx, monitoringCancel := context.WithCancel(ctx)
	defer monitoringCancel()

	go s.monitorSession(monitoringCtx)

	return s.sess.Wait()
}

func (s *mcpServer) ID() ServerID {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.id
}

func (s *mcpServer) Config() ServerGatewayConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.cfg
}

func (s *mcpServer) Tools() []agent.Tool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.tools
}

func (s *mcpServer) Instruction() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.instruction == "" {
		return ""
	}
	return fmt.Sprintf("## %s\n%s", s.id, s.instruction)
}

func (s *mcpServer) Shutdown() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.sess != nil {
		// always context canelled err
		_ = s.sess.Close()
	}
}

func (s *mcpServer) initWithCh(ctx context.Context, initErrCh chan error) error {
	defer close(initErrCh)
	if err := s.init(ctx); err != nil {
		initErrCh <- err
		return err
	}
	return nil
}

func (s *mcpServer) init(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	g, err := NewGateway(s.cfg)
	if err != nil {
		return err
	}

	sess, err := g.CreateSession(ctx)
	if err != nil {
		return err
	}

	initResult := sess.InitializeResult()
	if initResult == nil {
		return fmt.Errorf("has no initial result")
	}

	serverInfo := initResult.ServerInfo
	if serverInfo == nil {
		return fmt.Errorf("has no server info")
	}

	t, err := s.extractTools(ctx, sess)
	if err != nil {
		return err
	}

	s.instruction = initResult.Instructions
	s.tools = t
	s.sess = sess

	return nil
}

func (s *mcpServer) monitorSession(ctx context.Context) {
	ticker := time.NewTicker(HealthCheckInterval)
	defer func() {
		ticker.Stop()
		s.Shutdown()
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.sess.Ping(ctx, &mcpsdk.PingParams{}); err != nil {
				// swallow ping error. cause it always dissconeciton
				return
			}
		}
	}
}

func (s *mcpServer) extractTools(ctx context.Context, session *mcpsdk.ClientSession) ([]agent.Tool, error) {
	toolsResult, err := session.ListTools(ctx, &mcpsdk.ListToolsParams{})
	if err != nil {
		return nil, fmt.Errorf("list tools: %w", err)
	}

	agtTools := make([]agent.Tool, len(toolsResult.Tools))
	for i, t := range toolsResult.Tools {
		agtTools[i] = NewMCPTool(s.fileSink, t, session)
	}

	return agtTools, nil
}
