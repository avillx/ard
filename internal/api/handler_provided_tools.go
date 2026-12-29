package api

import (
	"ard/internal/agent"
	"net/http"
	"sync"
	"time"
)

// how long the client has to answer a provided tool call.
const providedToolResponseTimeout = 30 * time.Second

type IDGenerator interface {
	New() string
}

type providedToolRegister interface {
	registerTool() (string, chan ProvidedToolResultDTO, releaseFunc)
}

var _ providedToolRegister = (*providedToolsRouter)(nil)

type providedToolsRouter struct {
	idGen   IDGenerator
	waiters map[string]chan ProvidedToolResultDTO
	mu      sync.RWMutex
}

func NewProvidedToolsRouter(idGen IDGenerator) *providedToolsRouter {
	return &providedToolsRouter{
		idGen:   idGen,
		waiters: map[string]chan ProvidedToolResultDTO{},
	}
}

// POST /toolresult/{id}.
func (h *providedToolsRouter) ResolveCall(_ http.ResponseWriter, r *http.Request) Response {
	id := r.PathValue("id")

	res, err := decodeValid[ProvidedToolResultDTO](r)
	if err != nil {
		return NewBadRequest("invalid json")
	}

	h.mu.Lock()
	resCh, ok := h.waiters[id]
	h.mu.Unlock()
	if !ok {
		return NewBadRequest("tool id is not exist")
	}

	resCh <- res
	return NewResponse(http.StatusOK)
}

type releaseFunc func()

func (h *providedToolsRouter) registerTool() (string, chan ProvidedToolResultDTO, releaseFunc) {
	h.mu.Lock()
	defer h.mu.Unlock()

	id := h.idGen.New()
	resCh := make(chan ProvidedToolResultDTO, 1)
	h.waiters[id] = resCh

	releaser := func() {
		h.mu.Lock()
		defer h.mu.Unlock()

		if r, ok := h.waiters[id]; ok && r == resCh {
			delete(h.waiters, id)
		}

		// not needed. GC already close it cause waiter deletes by id
		// close(resCh)
	}

	return id, resCh, releaser
}

func resolveProvidedToolServers(
	r providedToolRegister,
	s *Stream,
	providedToolServers []ProvidedToolServerDTO,
) ([]agent.ToolServer, releaseFunc) {
	toolServers := []agent.ToolServer{}
	if len(providedToolServers) == 0 {
		return toolServers, func() {}
	}

	releaseFuncs := []releaseFunc{}
	for _, tsDTO := range providedToolServers {
		providedTools := []agent.Tool{}

		// produce tools
		for _, toolDto := range tsDTO.ProvidedTools {
			resultID, resCh, release := r.registerTool()
			providedTools = append(providedTools, NewProvidedTool(resultID, s, toolDto, resCh))
			releaseFuncs = append(releaseFuncs, release)
		}

		// produce instucted ts
		if tsDTO.Instruction == "" {
			toolServers = append(toolServers, &ProvidedToolServerInstructed{
				tools:      providedTools,
				instuction: tsDTO.Instruction,
			})
			continue
		}

		// produce ts
		toolServers = append(toolServers, &ProvidedToolServer{
			tools: providedTools,
		})
	}

	releaseAll := func() {
		for _, f := range releaseFuncs {
			f()
		}
	}

	return toolServers, releaseAll
}
