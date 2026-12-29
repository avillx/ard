package api_test

import (
	"ard/internal/activity"
	"ard/internal/agent"
	"ard/internal/api"
	"ard/internal/chat"
	"ard/internal/mcp"
	"ard/internal/model"
	"ard/internal/profile"
	"ard/internal/session"
	"ard/internal/task"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var errSentinel = errors.New("sentinel-repo-failure")

// newFailingHandler wires the handler with every repo failing on a sentinel
// error. The p1 patch is seeded and reloaded before the profile repo starts
// failing so DELETE /profile reaches its internal-error path.
func newFailingHandler(t *testing.T) http.Handler {
	t.Helper()

	logger := slog.New(slog.DiscardHandler)
	sessions := &sessionsRepoFake{err: errSentinel, sessions: map[session.ID]session.Session{}}
	models := &modelRegistryFake{err: errSentinel, models: map[string]agent.Model{}}
	tasks := &taskRepoFake{err: errSentinel}
	providers := &providerRepoFake{err: errSentinel, prov: map[model.ProviderID]model.ProviderConfig{}}
	profiles := &profilePatchRepoFake{patches: map[profile.ID]profile.Patch{"p1": {ID: "p1"}}}
	mcps := &mcpRepoFake{cfgs: map[mcp.ServerID]mcp.ServerGatewayConfig{}, loaded: make(chan struct{})}
	actCfg := &activityCfgRepoFake{err: errSentinel}
	actStore := &activityStoreFake{err: errSentinel}
	memIdx := &memoryIndexerFake{err: errSentinel}
	memRepo := &memoryRepoFake{err: errSentinel, data: map[string]string{}}

	profileSvc := profile.NewService(toolRegistryFake{}, models, profiles, logger)
	if err := profileSvc.Reload(context.Background()); err != nil {
		t.Fatalf("load profiles: %v", err)
	}
	profiles.mu.Lock()
	profiles.err = errSentinel
	profiles.mu.Unlock()

	idGen := &seqIDGen{}
	sessSvc := session.NewService(sessions, idGen, profileSvc, profileSvc, logger)
	mcpSvc := mcp.NewService(toolRegistryFake{}, mcps, fileSinkFake{}, logger)
	runCtx, stopRun := context.WithCancel(context.Background())
	t.Cleanup(stopRun)
	go mcpSvc.Run(runCtx)
	<-mcps.loaded
	mcps.mu.Lock()
	mcps.err = errSentinel
	mcps.mu.Unlock()

	activitySvc := activity.NewService(activity.NewAggregator(logSinkFake{}, logger), models, actCfg, logger)
	chatSvc := chat.NewService(profileSvc, sessSvc, models, toolRegistryFake{},
		systemMessageBuilderFake{}, &activityLoggerFake{}, nil, logger)
	taskSvc := task.NewService(tasks, executorFake{}, cronFactoryStub, profileSvc, profileSvc, logger)
	providerSvc := model.NewProviderService(model.NewService(factoryStub{}), providers, logger)

	return api.NewHTTPHandler(logger, idGen, taskSvc, chat.NewDispatcher(chatSvc), sessSvc,
		mcpSvc, providerSvc, activitySvc, profileSvc, memIdx, memRepo, actStore)
}

func strPtr(s string) *string { return &s }

func TestHandlersInternalErrorsReturn500(t *testing.T) {
	handler := newFailingHandler(t)

	from := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/task", nil},
		{
			http.MethodPost,
			"/task/n1",
			api.TaskCreateRequest{
				Name:        "n1",
				Description: "d",
				Profile:     "default",
				Schedule:    "* * * * *",
				Request:     "r",
			},
		},
		{http.MethodPatch, "/task/n1", api.TaskPatchRequest{Description: strPtr("x")}},
		{http.MethodDelete, "/task/n1", nil},
		{http.MethodGet, "/session", nil},
		{http.MethodPost, "/session", api.SessionCreateRequest{ProfileID: "default"}},
		{http.MethodGet, "/session/s1", nil},
		{http.MethodDelete, "/session/sx", nil},
		{
			http.MethodPost,
			"/mcp/m1",
			api.MCPConnectRequest{CommandGateway: &api.CommandGatewayRequest{Command: "/nonexistent-ard-mcp-binary"}},
		},
		{http.MethodDelete, "/mcp/m1", nil},
		{http.MethodGet, "/memory", nil},
		{http.MethodGet, "/memory/m1", nil},
		{http.MethodPost, "/chat/s1", basicChatRequest()},
		{http.MethodGet, "/activity", api.ActivityRequest{From: from, To: from.AddDate(0, 0, 1)}},
		{http.MethodPost, "/activity/config", api.ActivityConfigRequest{Enabled: true, Interval: 60, ModelName: "gpt"}},
		{http.MethodPost, "/profile/p2", api.ProfilePatchRequest{Model: strPtr("gpt")}},
		{http.MethodDelete, "/profile/p1", nil},
		{http.MethodGet, "/providers", nil},
		{http.MethodGet, "/providers/pv", nil},
		{
			http.MethodPost,
			"/providers",
			api.ProviderCreateRequest{
				Name:         "pv",
				BaseURL:      "http://127.0.0.1:1",
				KeyReference: "k",
				APIType:      "openai",
				Models:       map[string]model.Config{},
			},
		},
		{http.MethodPatch, "/providers/pv", api.ProviderPatchRequest{BaseURL: strPtr("http://x")}},
		{http.MethodDelete, "/providers/pv", nil},
		{http.MethodPost, "/providers/pv/models/Z3B0", api.ModelConfigRequest{"max_tokens": float64(10)}},
		{http.MethodDelete, "/providers/pv/models/Z3B0", nil},
	}
	// Endpoints without an internal-error path are absent: GET /health, GET /mcp,
	// GET /profile, GET /profile/{id}, GET /activity/config, POST /chat/{s}/interrupt,
	// POST /toolresult/{id}.

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			var reader io.Reader
			if tc.body != nil {
				data, err := json.Marshal(tc.body)
				if err != nil {
					t.Fatalf("marshal body: %v", err)
				}
				reader = bytes.NewReader(data)
			}

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, reader))

			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want 500", rec.Code)
			}
		})
	}
}

func TestWrapResponsePanicDoesNotLeakText(t *testing.T) {
	env := newTestEnv(t)
	env.tasks.panicMsg = "secret-panic-payload-xyz"

	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/task", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "secret-panic-payload-xyz") || strings.Contains(body, "goroutine") {
		t.Errorf("panic details leaked into response body: %q", body)
	}
}

func TestWrapResponseShapes(t *testing.T) {
	env := newTestEnv(t)
	env.seedSession("s1")
	env.seedSession("s2")
	env.chatModel.setDefault(doneAction("hi"))

	t.Run("json response", func(t *testing.T) {
		rec := httptest.NewRecorder()
		env.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/mcp", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", ct)
		}
	})

	t.Run("status-only response has empty body", func(t *testing.T) {
		rec := httptest.NewRecorder()
		env.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/session/s2", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if rec.Body.Len() != 0 {
			t.Errorf("expected empty body, got %q", rec.Body.String())
		}
	})

	t.Run("nil response after stream writes nothing extra", func(t *testing.T) {
		rec := httptest.NewRecorder()
		env.handler.ServeHTTP(rec, newChatReq(t, "s1", basicChatRequest()))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if !strings.HasSuffix(rec.Body.String(), "data: [DONE]\n\n") {
			t.Errorf("stream tail = %q, want it to end with the [DONE] marker", tail(rec.Body.String(), 40))
		}
	})
}
