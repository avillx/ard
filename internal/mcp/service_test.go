package mcp

import (
	"ard/internal/agent"
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// unreachableURL refuses connections immediately, making init failures deterministic.
const unreachableURL = "http://127.0.0.1:1/mcp"

type mockConfigRepo struct {
	mu      sync.Mutex
	cfgs    map[ServerID]ServerGatewayConfig
	loadErr error

	saveCalls   map[ServerID]ServerGatewayConfig
	saveErr     error
	deleteCalls []ServerID
	deleteErr   error
}

func newMockConfigRepo(cfgs map[ServerID]ServerGatewayConfig) *mockConfigRepo {
	return &mockConfigRepo{
		cfgs:      cfgs,
		saveCalls: make(map[ServerID]ServerGatewayConfig),
	}
}

func (r *mockConfigRepo) Load() (map[ServerID]ServerGatewayConfig, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.loadErr != nil {
		return nil, r.loadErr
	}
	return maps.Clone(r.cfgs), nil
}

func (r *mockConfigRepo) Save(id ServerID, cfg ServerGatewayConfig) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.saveCalls[id] = cfg
	if r.saveErr != nil {
		return r.saveErr
	}
	r.cfgs[id] = cfg
	return nil
}

func (r *mockConfigRepo) Delete(id ServerID) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.deleteCalls = append(r.deleteCalls, id)
	if r.deleteErr != nil {
		return r.deleteErr
	}
	delete(r.cfgs, id)
	return nil
}

func (r *mockConfigRepo) set(id ServerID, cfg ServerGatewayConfig) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.cfgs[id] = cfg
}

func (r *mockConfigRepo) get(id ServerID) (ServerGatewayConfig, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	cfg, ok := r.cfgs[id]
	return cfg, ok
}

func (r *mockConfigRepo) savedCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.saveCalls)
}

func (r *mockConfigRepo) deletedCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.deleteCalls)
}

// mockServer stands in for a previously connected server: it is injected into
// Service.servers directly to exercise shutdown accounting in Reload/SetServer.
type mockServer struct {
	id  ServerID
	cfg ServerGatewayConfig

	runStop      chan struct{}
	shutdownOnce sync.Once

	mu            sync.Mutex
	shutdownCalls int
	runErr        error
}

func newMockServer(id ServerID, cfg ServerGatewayConfig) *mockServer {
	return &mockServer{
		id:      id,
		cfg:     cfg,
		runStop: make(chan struct{}),
	}
}

func (m *mockServer) ID() ServerID                { return m.id }
func (m *mockServer) Config() ServerGatewayConfig { return m.cfg }
func (m *mockServer) Tools() []agent.Tool         { return nil }

func (m *mockServer) Run(_ context.Context, initErrCh chan error) error {
	close(initErrCh)
	<-m.runStop

	m.mu.Lock()
	defer m.mu.Unlock()
	return m.runErr
}

func (m *mockServer) Shutdown() {
	m.shutdownOnce.Do(func() {
		m.mu.Lock()
		m.shutdownCalls++
		m.mu.Unlock()
		close(m.runStop)
	})
}

func (m *mockServer) shutdownCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.shutdownCalls
}

// mockToolRegistry implements agent.ToolRegistry.
type mockToolRegistry struct {
	mu         sync.Mutex
	servers    map[string]agent.ToolServer
	connectErr error
}

func newMockToolRegistry() *mockToolRegistry {
	return &mockToolRegistry{servers: make(map[string]agent.ToolServer)}
}

func (m *mockToolRegistry) ToolServers(names ...string) ([]agent.ToolServer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	servers := make([]agent.ToolServer, 0, len(names))
	for _, name := range names {
		server, ok := m.servers[name]
		if !ok {
			return nil, agent.ErrToolServerIsNotExist
		}
		servers = append(servers, server)
	}
	return servers, nil
}

func (m *mockToolRegistry) AllToolServers() map[string]agent.ToolServer {
	m.mu.Lock()
	defer m.mu.Unlock()

	return maps.Clone(m.servers)
}

func (m *mockToolRegistry) Connect(name string, server agent.ToolServer) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.connectErr != nil {
		return m.connectErr
	}
	if _, ok := m.servers[name]; ok {
		return errors.New("tool server already connected")
	}
	m.servers[name] = server
	return nil
}

func (m *mockToolRegistry) Disconnect(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.servers, name)
}

func (m *mockToolRegistry) isConnected(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	_, ok := m.servers[name]
	return ok
}

func httpConfig(url string) ServerGatewayConfig {
	return ServerGatewayConfig{HTTPGateway: &HTTPGatewayConfig{URL: url}}
}

// startTestMCPServer serves a real MCP server over loopback HTTP so that
// mcpServer.init can succeed against it without external dependencies.
// It must be started before startServiceLoop: t.Cleanup runs LIFO, so the
// service cancel must be registered after ts.Close, otherwise Close blocks
// on a live session that only the service cancel can release.
func startTestMCPServer(t *testing.T) string {
	t.Helper()

	server := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "test-mcp", Version: "1.0.0"}, nil)
	server.AddTool(&mcpsdk.Tool{
		Name:        "echo",
		InputSchema: map[string]any{"type": "object"},
	}, func(context.Context, *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
		return &mcpsdk.CallToolResult{}, nil
	})

	handler := mcpsdk.NewStreamableHTTPHandler(
		func(*http.Request) *mcpsdk.Server { return server },
		nil,
	)
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	return ts.URL
}

func newTestService(repo ConfigRepo) (*Service, *mockToolRegistry) {
	reg := newMockToolRegistry()
	svc := NewService(reg, repo, mockFileSink{}, slog.New(slog.DiscardHandler))
	return svc, reg
}

// startServiceLoop runs the service dispatch loop in the background and
// returns its cancel func. Tests must call waitServiceReady before relying on
// connectServer, otherwise init closures are never executed.
func startServiceLoop(t *testing.T, svc *Service) context.CancelFunc {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = svc.Run(ctx) }()
	t.Cleanup(cancel)
	return cancel
}

// waitServiceReady blocks until the dispatch loop is consuming initServerCh,
// proven by executing a probe closure through it.
func waitServiceReady(t *testing.T, svc *Service) {
	t.Helper()

	done := make(chan struct{})
	svc.initServerCh <- func(context.Context) { close(done) }

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("service dispatch loop not ready")
	}
}

func serverByID(svc *Service, id ServerID) (Server, bool) {
	for _, s := range svc.List() {
		if s.ID() == id {
			return s, true
		}
	}
	return nil, false
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met within timeout")
}

func TestRunEmptyRepo(t *testing.T) {
	svc, _ := newTestService(newMockConfigRepo(map[ServerID]ServerGatewayConfig{}))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := svc.Run(ctx); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := len(svc.List()); got != 0 {
		t.Fatalf("expected no servers, got %d", got)
	}
}

// A failed initial load is logged, not returned: Run still yields a usable service with no servers.
func TestRunIgnoresLoadError(t *testing.T) {
	repo := newMockConfigRepo(nil)
	repo.loadErr = errors.New("load failed")

	svc, _ := newTestService(repo)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := svc.Run(ctx); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := len(svc.List()); got != 0 {
		t.Fatalf("expected no servers, got %d", got)
	}
}

func TestConnectServerRegistersAndDisconnects(t *testing.T) {
	svc, reg := newTestService(newMockConfigRepo(map[ServerID]ServerGatewayConfig{}))
	url := startTestMCPServer(t)
	cancelSvc := startServiceLoop(t, svc)
	waitServiceReady(t, svc)

	cfg := httpConfig(url)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := svc.connectServer(ctx, "srv", cfg); err != nil {
		t.Fatalf("connectServer() error = %v", err)
	}

	if !reg.isConnected("srv") {
		t.Fatal("expected server to be connected to tool service")
	}
	listed, ok := serverByID(svc, "srv")
	if !ok {
		t.Fatal("expected server in service list")
	}
	registered, ok := reg.AllToolServers()["srv"]
	if !ok {
		t.Fatal("expected server registered in tool registry")
	}
	if registered != listed {
		t.Fatal("tool registry holds a different server than the service list")
	}

	cancelSvc()
	waitFor(t, func() bool { return !reg.isConnected("srv") })
}

func TestConnectServerInitError(t *testing.T) {
	svc, reg := newTestService(newMockConfigRepo(map[ServerID]ServerGatewayConfig{}))
	startServiceLoop(t, svc)
	waitServiceReady(t, svc)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := svc.connectServer(ctx, "srv", httpConfig(unreachableURL))
	if err == nil {
		t.Fatal("expected init error")
	}
	if reg.isConnected("srv") {
		t.Fatal("expected no tool registry connection on init error")
	}
	if got := len(svc.List()); got != 0 {
		t.Fatalf("expected no servers, got %d", got)
	}
}

// connectServer disconnects any previous registration before connecting, so a
// stale entry under the same id is replaced rather than conflicting.
func TestConnectServerReplacesExistingRegistration(t *testing.T) {
	svc, reg := newTestService(newMockConfigRepo(map[ServerID]ServerGatewayConfig{}))

	url := startTestMCPServer(t)
	startServiceLoop(t, svc)
	waitServiceReady(t, svc)

	stale := newMockServer("srv", httpConfig(unreachableURL))
	if err := reg.Connect("srv", stale); err != nil {
		t.Fatalf("prepare tool registry: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := svc.connectServer(ctx, "srv", httpConfig(url)); err != nil {
		t.Fatalf("connectServer() error = %v", err)
	}

	registered, ok := reg.AllToolServers()["srv"]
	if !ok {
		t.Fatal("expected server registered in tool registry")
	}
	if registered == agent.ToolServer(stale) {
		t.Fatal("expected stale registration to be replaced")
	}
}

func TestConnectServerRegistryError(t *testing.T) {
	svc, reg := newTestService(newMockConfigRepo(map[ServerID]ServerGatewayConfig{}))

	url := startTestMCPServer(t)
	startServiceLoop(t, svc)
	waitServiceReady(t, svc)

	wantErr := errors.New("registry full")
	reg.connectErr = wantErr

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := svc.connectServer(ctx, "srv", httpConfig(url))
	if !errors.Is(err, wantErr) {
		t.Fatalf("connectServer() error = %v, want %v", err, wantErr)
	}
	if reg.isConnected("srv") {
		t.Fatal("expected no tool registry connection on registry error")
	}
}

func TestReloadAddsNewServers(t *testing.T) {
	repo := newMockConfigRepo(map[ServerID]ServerGatewayConfig{})
	svc, reg := newTestService(repo)

	url := startTestMCPServer(t)
	startServiceLoop(t, svc)
	waitServiceReady(t, svc)

	repo.set("srv", httpConfig(url))

	if err := svc.Reload(context.Background()); err != nil {
		t.Fatalf("Reload() error = %v", err)
	}

	if !reg.isConnected("srv") {
		t.Fatal("expected server to be connected to tool service")
	}
	if got := len(svc.List()); got != 1 {
		t.Fatalf("expected 1 server in list, got %d", got)
	}
}

func TestReloadRemovesDeletedServers(t *testing.T) {
	oldSrv := newMockServer("srv", httpConfig(unreachableURL))

	svc, _ := newTestService(newMockConfigRepo(map[ServerID]ServerGatewayConfig{}))
	svc.servers["srv"] = oldSrv

	if err := svc.Reload(context.Background()); err != nil {
		t.Fatalf("Reload() error = %v", err)
	}

	if oldSrv.shutdownCount() != 1 {
		t.Fatalf("expected one shutdown, got %d", oldSrv.shutdownCount())
	}
	if got := len(svc.List()); got != 0 {
		t.Fatalf("expected no servers, got %d", got)
	}
}

func TestReloadUpdatesChangedConfig(t *testing.T) {
	oldSrv := newMockServer("srv", httpConfig(unreachableURL))

	repo := newMockConfigRepo(map[ServerID]ServerGatewayConfig{})
	svc, reg := newTestService(repo)
	svc.servers["srv"] = oldSrv

	url := startTestMCPServer(t)
	startServiceLoop(t, svc)
	waitServiceReady(t, svc)

	repo.set("srv", httpConfig(url))

	if err := svc.Reload(context.Background()); err != nil {
		t.Fatalf("Reload() error = %v", err)
	}

	if oldSrv.shutdownCount() != 1 {
		t.Fatalf("expected old server shutdown once, got %d", oldSrv.shutdownCount())
	}
	if !reg.isConnected("srv") {
		t.Fatal("expected new server to be connected to tool service")
	}
	if _, ok := serverByID(svc, "srv"); !ok {
		t.Fatalf("expected new server in list, got %v", svc.List())
	}
	if got := len(svc.List()); got != 1 {
		t.Fatalf("expected exactly 1 server in list, got %d", got)
	}
}

func TestReloadKeepsUnchangedConfig(t *testing.T) {
	cfg := httpConfig(unreachableURL)
	srv := newMockServer("srv", cfg)

	repo := newMockConfigRepo(map[ServerID]ServerGatewayConfig{"srv": cfg})
	svc, _ := newTestService(repo)
	svc.servers["srv"] = srv

	if err := svc.Reload(context.Background()); err != nil {
		t.Fatalf("Reload() error = %v", err)
	}

	if srv.shutdownCount() != 0 {
		t.Fatalf("expected no shutdown, got %d", srv.shutdownCount())
	}
	if _, ok := serverByID(svc, "srv"); !ok {
		t.Fatalf("expected server to stay in list, got %v", svc.List())
	}
}

func TestReloadLoadError(t *testing.T) {
	wantErr := errors.New("load failed")
	repo := newMockConfigRepo(map[ServerID]ServerGatewayConfig{
		"srv": httpConfig(unreachableURL),
	})
	repo.loadErr = wantErr

	svc, _ := newTestService(repo)

	err := svc.Reload(context.Background())
	if !errors.Is(err, wantErr) {
		t.Fatalf("Reload() error = %v, want %v", err, wantErr)
	}
	if got := len(svc.List()); got != 0 {
		t.Fatalf("expected no servers, got %d", got)
	}
}

func TestReloadConnectsAllServers(t *testing.T) {
	repo := newMockConfigRepo(map[ServerID]ServerGatewayConfig{})
	svc, reg := newTestService(repo)

	urlA := startTestMCPServer(t)
	urlB := startTestMCPServer(t)
	startServiceLoop(t, svc)
	waitServiceReady(t, svc)

	repo.set("a", httpConfig(urlA))
	repo.set("b", httpConfig(urlB))

	if err := svc.Reload(context.Background()); err != nil {
		t.Fatalf("Reload() error = %v", err)
	}

	if got := len(svc.List()); got != 2 {
		t.Fatalf("expected 2 servers, got %d", got)
	}
	if !reg.isConnected("a") || !reg.isConnected("b") {
		t.Fatalf("expected both servers connected, got a=%v b=%v",
			reg.isConnected("a"), reg.isConnected("b"))
	}
}

func TestSetServerReplacesExisting(t *testing.T) {
	oldSrv := newMockServer("srv", httpConfig(unreachableURL))

	repo := newMockConfigRepo(map[ServerID]ServerGatewayConfig{})
	svc, reg := newTestService(repo)
	svc.servers["srv"] = oldSrv

	url := startTestMCPServer(t)
	startServiceLoop(t, svc)
	waitServiceReady(t, svc)

	newCfg := httpConfig(url)
	if err := svc.SetServer(context.Background(), "srv", newCfg); err != nil {
		t.Fatalf("SetServer() error = %v", err)
	}

	if oldSrv.shutdownCount() != 1 {
		t.Fatalf("expected old server shutdown once, got %d", oldSrv.shutdownCount())
	}
	if _, ok := serverByID(svc, "srv"); !ok {
		t.Fatalf("expected new server in list, got %v", svc.List())
	}
	if !reg.isConnected("srv") {
		t.Fatal("expected new server to be connected to tool service")
	}
	if repo.savedCount() != 1 {
		t.Fatalf("expected one save, got %d", repo.savedCount())
	}
	saved, ok := repo.get("srv")
	if !ok {
		t.Fatal("expected saved config for srv")
	}
	if !saved.Equals(newCfg) {
		t.Fatalf("expected saved config %v, got %v", newCfg, saved)
	}
}

func TestSetServerAddsNew(t *testing.T) {
	repo := newMockConfigRepo(map[ServerID]ServerGatewayConfig{})
	svc, reg := newTestService(repo)

	url := startTestMCPServer(t)
	startServiceLoop(t, svc)
	waitServiceReady(t, svc)

	cfg := httpConfig(url)
	if err := svc.SetServer(context.Background(), "srv", cfg); err != nil {
		t.Fatalf("SetServer() error = %v", err)
	}

	if _, ok := serverByID(svc, "srv"); !ok {
		t.Fatalf("expected server in list, got %v", svc.List())
	}
	if !reg.isConnected("srv") {
		t.Fatal("expected server to be connected to tool service")
	}
	if repo.savedCount() != 1 {
		t.Fatalf("expected one save, got %d", repo.savedCount())
	}
}

func TestSetServerInitError(t *testing.T) {
	oldSrv := newMockServer("srv", httpConfig(unreachableURL))

	repo := newMockConfigRepo(map[ServerID]ServerGatewayConfig{})
	svc, _ := newTestService(repo)
	svc.servers["srv"] = oldSrv
	startServiceLoop(t, svc)
	waitServiceReady(t, svc)

	err := svc.SetServer(context.Background(), "srv", httpConfig(unreachableURL))
	if err == nil {
		t.Fatal("expected init error")
	}

	if oldSrv.shutdownCount() != 0 {
		t.Fatalf("expected no shutdown on failed set, got %d", oldSrv.shutdownCount())
	}
	if repo.savedCount() != 0 {
		t.Fatalf("expected no save on failed set, got %d", repo.savedCount())
	}
	if _, ok := serverByID(svc, "srv"); !ok {
		t.Fatalf("expected old server to remain in list, got %v", svc.List())
	}
}

func TestDeleteServer(t *testing.T) {
	repo := newMockConfigRepo(map[ServerID]ServerGatewayConfig{
		"srv": httpConfig(unreachableURL),
	})
	svc, _ := newTestService(repo)

	if err := svc.DeleteServer("srv"); err != nil {
		t.Fatalf("DeleteServer() error = %v", err)
	}
	if repo.deletedCount() != 1 {
		t.Fatalf("expected one delete, got %d", repo.deletedCount())
	}
}
