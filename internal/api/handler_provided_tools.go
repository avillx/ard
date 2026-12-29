package api

import (
	"net/http"
	"sync"
	"time"
)

// how long the client has to answer a provided tool call.
const providedToolResponseTimeout = 30 * time.Second

type IDGenerator interface {
	New() string
}

var _ ResultWaiterRegister = (*providedToolsRouter)(nil)

type providedToolsRouter struct {
	idGen   IDGenerator
	waiters map[string]chan ProvidedToolResultRequest
	mu      sync.RWMutex
}

func NewProvidedToolsRouter(idGen IDGenerator) *providedToolsRouter {
	return &providedToolsRouter{
		idGen:   idGen,
		waiters: map[string]chan ProvidedToolResultRequest{},
	}
}

func (h *providedToolsRouter) Register() (string, chan ProvidedToolResultRequest, func()) {
	h.mu.Lock()
	id := h.idGen.New() // gen must guarantee id uniqueness or scheme is fucked up
	ch := make(chan ProvidedToolResultRequest, 1)
	h.waiters[id] = ch
	h.mu.Unlock()

	release := func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		// no op delete ch closed by GC
		delete(h.waiters, id)
	}
	return id, ch, release
}

func (h *providedToolsRouter) resolveCall(_ http.ResponseWriter, r *http.Request) Response {
	id := r.PathValue("id")

	result, err := decodeValid[ProvidedToolResultRequest](r)
	if err != nil {
		return NewBadRequest(err.Error())
	}

	h.mu.Lock()
	resCh, ok := h.waiters[id]
	h.mu.Unlock()
	if !ok {
		return NewNotFound("resultID does not exist")
	}

	resCh <- result
	return NewResponse(http.StatusOK)
}
