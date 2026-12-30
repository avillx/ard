package api

import (
	"ard/internal/activity"
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/mcp"
	"ard/internal/model"
	"ard/internal/profile"
	"ard/internal/session"
	"ard/internal/task"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
)

type HTTPHandler struct {
	*http.ServeMux

	logger        *slog.Logger
	taskSvc       *task.Service
	chatSvc       *chat.Dispatcher
	sessSvc       *session.Service
	mcpSvc        *mcp.Service
	providerSvc   *model.ProviderService
	activitySvc   *activity.Service
	memoryRepo    agent.MemoryRepo
	memoryIndexer agent.MemoryIndexer
	activityStore activity.Repo
	profileSvc    *profile.Service
	idGen         IDGenerator
}

func NewHTTPHandler(
	logger *slog.Logger,
	idGen IDGenerator,
	taskSvc *task.Service,
	chatSvc *chat.Dispatcher,
	sessSvc *session.Service,
	mcpSvc *mcp.Service,
	providerSvc *model.ProviderService,
	activitySvc *activity.Service,
	profileSvc *profile.Service,
	memoryIndexer agent.MemoryIndexer,
	memoryRepo agent.MemoryRepo,
	activityStore activity.Repo,
) *HTTPHandler {
	h := &HTTPHandler{
		logger:        logger.WithGroup("api"),
		ServeMux:      http.NewServeMux(),
		taskSvc:       taskSvc,
		chatSvc:       chatSvc,
		sessSvc:       sessSvc,
		mcpSvc:        mcpSvc,
		memoryRepo:    memoryRepo,
		memoryIndexer: memoryIndexer,
		activityStore: activityStore,
		profileSvc:    profileSvc,
		providerSvc:   providerSvc,
		activitySvc:   activitySvc,
		idGen:         idGen,
	}

	h.registerRoutes()

	return h
}

func (s *HTTPHandler) registerRoutes() {
	taskHandler := &taskHandler{taskSvc: s.taskSvc}
	s.HandleFunc("GET /task", taskHandler.list)
	s.HandleFunc("POST /task/{name}", taskHandler.add)
	s.HandleFunc("DELETE /task/{name}", taskHandler.delete)
	s.HandleFunc("PATCH /task/{name}", taskHandler.patch)

	sessHandler := &sessionHandler{sessSvc: s.sessSvc}
	s.HandleFunc("GET /session", sessHandler.headers)
	s.HandleFunc("POST /session", sessHandler.create)
	s.HandleFunc("GET /session/{session}", sessHandler.session)
	s.HandleFunc("DELETE /session/{session}", sessHandler.delete)

	mcpHandler := &mcpHandler{mcpSvc: s.mcpSvc}
	s.HandleFunc("GET /mcp", mcpHandler.list)
	s.HandleFunc("POST /mcp/{mcp}", mcpHandler.setServer)
	s.HandleFunc("DELETE /mcp/{mcp}", mcpHandler.deleteServer)

	memoryHandler := NewMemoryHandler(s.memoryIndexer, s.memoryRepo)
	s.HandleFunc("GET /memory/{memory_name}", memoryHandler.getMemory)
	s.HandleFunc("GET /memory", memoryHandler.memoryIndex)

	healthHandler := &healthHandler{}
	s.HandleFuncNoLog("GET /health", healthHandler.health)

	provToolHandler := NewProvidedToolsRouter(s.idGen)
	s.HandleFunc("POST /toolresult/{id}", provToolHandler.resolveCall)

	chatHandler := NewChatHandler(s.chatSvc, provToolHandler, s.logger)
	s.HandleFunc("POST /chat/{session}", chatHandler.chat)
	s.HandleFunc("POST /chat/{session}/interrupt", chatHandler.interrupt)

	activityHandler := &activityHandler{store: s.activityStore, activitySvc: s.activitySvc}
	s.HandleFunc("GET /activity", activityHandler.getRange)
	s.HandleFunc("GET /activity/config", activityHandler.config)
	s.HandleFunc("POST /activity/config", activityHandler.saveConfig)

	profHandler := &profileHandler{svc: s.profileSvc}
	s.HandleFunc("GET /profile", profHandler.allPatches)
	s.HandleFunc("GET /profile/{id}", profHandler.get)
	s.HandleFunc("POST /profile/{id}", profHandler.save)
	s.HandleFunc("DELETE /profile/{id}", profHandler.delete)

	providerHandler := &providerHandler{providerSvc: s.providerSvc}
	s.HandleFunc("GET /providers", providerHandler.getAll)
	s.HandleFunc("GET /providers/{name}", providerHandler.getProvider)
	s.HandleFunc("POST /providers", providerHandler.addProvider)
	s.HandleFunc("PATCH /providers/{name}", providerHandler.updateProvider)
	s.HandleFunc("DELETE /providers/{name}", providerHandler.deleteProvider)
	s.HandleFunc("POST /providers/{name}/models/{model}", providerHandler.setModel)
	s.HandleFunc("DELETE /providers/{name}/models/{model}", providerHandler.deleteModel)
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
			// Nothing to log. This case reaches when any stream called
			// Cause stream send responses with a stream
			return
		}

		// log error
		if cause, ok := response.(interface{ Err() error }); ok {
			logger.ErrorContext(ctx, "internal", "error", cause.Err())
		}

		// log result. if log enabled. Errors logged anyway but success optionally can be not logged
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
) (resp Response) { //nolint: nonamedreturns // is a requirement for recover
	defer func() {
		if p := recover(); p != nil {
			resp = NewInternalError(fmt.Errorf("endpoint panic: %v", p))
		}
	}()
	return h(w, r)
}
