package api

import (
	"ard/internal/agent"
	"errors"
	"net/http"
)

type memoryHandler struct {
	memoryIndexer agent.MemoryIndexer
	memoryRepo    agent.MemoryRepo
}

func NewMemoryHandler(
	memoryIndexer agent.MemoryIndexer,
	memoryRepo agent.MemoryRepo,
) *memoryHandler {
	return &memoryHandler{
		memoryIndexer: memoryIndexer,
		memoryRepo:    memoryRepo,
	}
}

func (h *memoryHandler) memoryIndex(_ http.ResponseWriter, _ *http.Request) Response {
	idx, err := h.memoryIndexer.MemoryIndex()
	if err != nil {
		return NewInternalError(err)
	}

	return NewJSONResponse(http.StatusOK, MemoryRecordResponse(idx))
}

func (h *memoryHandler) getMemory(_ http.ResponseWriter, r *http.Request) Response {
	memoryName := r.PathValue("memory_name")

	content, err := h.memoryRepo.GetMemory(memoryName)
	if err != nil {
		if errors.Is(err, agent.ErrMemoryIsNotExist) {
			return NewBadRequest(err.Error())
		}
		return NewInternalError(err)
	}

	response := MemoryResponse{
		Name:    memoryName,
		Content: content,
	}

	return NewJSONResponse(http.StatusOK, response)
}
