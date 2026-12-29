package mcp

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"sync"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/oauth2"
)

var ErrHasNoGateway = errors.New("config has no gateway")

var (
	_ Gateway = (*httpGateway)(nil)
	_ Gateway = (*processGateway)(nil)
)

type Gateway interface {
	CreateSession(context.Context) (*mcpsdk.ClientSession, error)
}

func NewGateway(cfg ServerGatewayConfig) (Gateway, error) {
	var gtw Gateway

	if cfg.HTTPGateway != nil {
		gtw = &httpGateway{
			url:       cfg.HTTPGateway.URL,
			authToken: cfg.HTTPGateway.Token,
		}
	}

	if cfg.CommandGateway != nil {
		gtw = &processGateway{
			command: cfg.CommandGateway.Command,
			args:    cfg.CommandGateway.Args,
			env:     cfg.CommandGateway.Env,
		}
	}

	if gtw != nil {
		return gtw, nil
	}

	return nil, ErrHasNoGateway
}

type httpGateway struct {
	url       string
	authToken string

	mu sync.Mutex
}

func (g *httpGateway) CreateSession(ctx context.Context) (*mcpsdk.ClientSession, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	httpClient := http.DefaultClient

	if g.authToken != "" {
		httpClient = oauth2.NewClient(ctx, oauth2.StaticTokenSource(
			&oauth2.Token{AccessToken: g.authToken, TokenType: "Bearer"},
		))
	}

	transport := &mcpsdk.StreamableClientTransport{
		Endpoint:   g.url,
		HTTPClient: httpClient,
	}
	return newClient().Connect(ctx, transport, &mcpsdk.ClientSessionOptions{})
}

type processGateway struct {
	command string
	args    []string
	env     map[string]string

	mu sync.Mutex
}

func (g *processGateway) CreateSession(ctx context.Context) (*mcpsdk.ClientSession, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	// NOTE: Technically agent with mcp config edit permissions can execute any command
	cmd := exec.CommandContext(ctx, g.command, g.args...) //nolint: gosec // So this is a one of core features
	cmd.Env = append(os.Environ(), envToSlice(g.env)...)

	transport := &mcpsdk.CommandTransport{
		Command: cmd,
	}
	return newClient().Connect(ctx, transport, &mcpsdk.ClientSessionOptions{})
}

// helpers.
func envToSlice(env map[string]string) []string {
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out
}

func newClient() *mcpsdk.Client {
	return mcpsdk.NewClient(&mcpsdk.Implementation{
		Name:    "ard",
		Version: "1.1.0",
	},
		&mcpsdk.ClientOptions{},
	)
}
