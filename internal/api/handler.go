package api

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/mcp"
	"ard/internal/memory"
	"ard/internal/model"
	"ard/internal/profile"
	"ard/internal/server"
	"ard/internal/session"
	"ard/internal/task"
	"ard/internal/uuid"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
)

type HTTPHandler struct {
	*http.ServeMux

	logger           *slog.Logger
	taskSvc          *task.Service
	chatSvc          *chat.Dispatcher
	sessSvc          *session.Service
	mcpSvc           *mcp.Service
	consolidationSvc *memory.ConsolidationService
	providerSvc      *model.ProviderService
	activitySvc      *memory.ActivityService
	memoryRepo       agent.ConsolidatorRepo
	memoryIndexer    agent.MemoryIndexer
	activityStore    agent.ActivityRepo
	profileSvc       *profile.Service
	idGen            IDGenerator
}

func NewHTTPHandler(
	logger *slog.Logger,
	srv *server.Server,
) *HTTPHandler {
	h := &HTTPHandler{
		logger:           logger.WithGroup("api"),
		ServeMux:         http.NewServeMux(),
		taskSvc:          srv.TaskSvc,
		chatSvc:          srv.ChatDispatcherSvc,
		sessSvc:          srv.SessSvc,
		mcpSvc:           srv.MCPSvc,
		consolidationSvc: srv.MemoryConsolidationSvc,
		memoryRepo:       srv.MemoryFiles,
		memoryIndexer:    srv.MemoryFiles,
		activityStore:    srv.ActivityFiles,
		profileSvc:       srv.ProfileSvc,
		providerSvc:      srv.ProviderSvc,
		activitySvc:      srv.ActivitySvc,
		idGen:            uuid.NewGenerator(),
	}

	h.registerRoutes()

	return h
}

func (s *HTTPHandler) registerRoutes() {
	taskHandler := &taskHandler{taskSvc: s.taskSvc}
	s.HandleFunc("GET /task", taskHandler.List)
	s.HandleFunc("POST /task/{name}", taskHandler.Create)
	s.HandleFunc("DELETE /task/{name}", taskHandler.Delete)
	s.HandleFunc("PATCH /task/{name}", taskHandler.Patch)

	sessHandler := &sessionHandler{sessSvc: s.sessSvc}
	s.HandleFunc("GET /session", sessHandler.Sessions)
	s.HandleFunc("POST /session", sessHandler.Create)
	s.HandleFunc("GET /session/{session}", sessHandler.Get)
	s.HandleFunc("DELETE /session/{session}", sessHandler.Delete)

	mcpHandler := &mcpHandler{mcpSvc: s.mcpSvc}
	s.HandleFunc("GET /mcp", mcpHandler.List)
	s.HandleFunc("POST /mcp/{mcp}", mcpHandler.Connect)
	s.HandleFunc("DELETE /mcp/{mcp}", mcpHandler.Disconnect)

	memoryHandler := NewMemoryHandler(s.consolidationSvc, s.memoryIndexer, s.memoryRepo, s.logger)
	s.HandleFunc("POST /memory/consolidate", memoryHandler.Consolidate)
	s.HandleFunc("GET /memory/{memory_name}", memoryHandler.Get)
	s.HandleFunc("GET /memory/", memoryHandler.List)
	s.HandleFunc("GET /memory/config", memoryHandler.GetConfig)
	s.HandleFunc("POST /memory/config", memoryHandler.SetConfig)

	healthHandler := &healthHandler{}
	s.HandleFuncNoLog("GET /health", healthHandler.Health)

	provToolHandler := NewProvidedToolsRouter(s.idGen)
	s.HandleFunc("POST /toolresult/{id}", provToolHandler.ResolveCall)

	chatHandler := NewChatHandler(s.chatSvc, provToolHandler, s.logger)
	s.HandleFunc("POST /chat/{session}", chatHandler.Chat)
	s.HandleFunc("POST /chat/{session}/interrupt", chatHandler.Interrupt)

	activityHandler := &activityHandler{store: s.activityStore, activitySvc: s.activitySvc}
	s.HandleFunc("GET /activity", activityHandler.Activity)
	s.HandleFunc("GET /activity/config", activityHandler.Config)
	s.HandleFunc("POST /activity/config", activityHandler.SetConfig)

	profHandler := &profileHandler{svc: s.profileSvc}
	s.HandleFunc("GET /profile", profHandler.List)
	s.HandleFunc("GET /profile/{id}", profHandler.Read)
	s.HandleFunc("POST /profile/{id}", profHandler.Create)
	s.HandleFunc("PUT /profile/{id}", profHandler.Update)
	s.HandleFunc("DELETE /profile/{id}", profHandler.Delete)

	providerHandler := &providerHandler{providerSvc: s.providerSvc}
	s.HandleFunc("GET /providers", providerHandler.GetAll)
	s.HandleFunc("GET /providers/{name}", providerHandler.GetProvider)
	s.HandleFunc("POST /providers", providerHandler.AddProvider)
	s.HandleFunc("PATCH /providers/{name}", providerHandler.UpdateProvider)
	s.HandleFunc("DELETE /providers/{name}", providerHandler.DeleteProvider)
	s.HandleFunc("POST /providers/{name}/models/{model}", providerHandler.SetModel)
	s.HandleFunc("DELETE /providers/{name}/models/{model}", providerHandler.DeleteModel)
}

func (s *HTTPHandler) HandleFunc(pattern string, h EndpointHandler) {
	s.ServeMux.HandleFunc(pattern, s.wrapResponse(h, true))
}

func (s *HTTPHandler) HandleFuncNoLog(pattern string, h EndpointHandler) {
	s.ServeMux.HandleFunc(pattern, s.wrapResponse(h, false))
}

type EndpointHandler func(w http.ResponseWriter, r *http.Request) Response

func (s *HTTPHandler) wrapResponse(h EndpointHandler, log bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		logger := s.logger.With("method", r.Method, "path", r.URL.Path)
		ctx := r.Context()

		response := respondPanicSafe(w, r, h)

		if response == nil {
			logger.ErrorContext(ctx, "no response err", "error", "handler must return some response")
			return
		}

		// log error
		if cause, ok := response.(interface{ Err() error }); ok {
			logger.ErrorContext(ctx, "internal", "error", cause.Err())
		}

		// log result. if log enbaled. Errors logs any way but success optinally can be not loged
		if log {
			logger.InfoContext(ctx, "respond", "status", response.StatusCode())
		}

		// respond json
		if jr, ok := response.(JSONResponse); ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(jr.StatusCode())
			enc := json.NewEncoder(w)
			if err := enc.Encode(jr.Content()); err != nil {
				logger.ErrorContext(ctx, "response encoding", "error", err)
			}
			return
		}

		// respond status code
		w.WriteHeader(response.StatusCode())
	}
}

func respondPanicSafe(
	w http.ResponseWriter,
	r *http.Request,
	h EndpointHandler,
) (resp Response) { //nolint: nonamedreturns // is a require for recover
	defer func() {
		if p := recover(); p != nil {
			resp = NewInternalError(fmt.Errorf("endpoint panic: %v", p))
		}
	}()
	resp = h(w, r)
	return
}
