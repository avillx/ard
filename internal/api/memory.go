package api

import (
	"ard/internal/agent"
	"ard/internal/types"
	"errors"
	"log/slog"
	"net/http"
)

type memoryHandler struct {
	memoryIndexer agent.MemoryIndexer
	memoryRepo    agent.ConsolidatorRepo
	logger        *slog.Logger
}

func NewMemoryHandler(
	memoryIndexer agent.MemoryIndexer,
	memoryRepo agent.ConsolidatorRepo,
	logger *slog.Logger,
) *memoryHandler {
	return &memoryHandler{
		memoryIndexer: memoryIndexer,
		memoryRepo:    memoryRepo,
		logger:        logger.WithGroup("memory"),
	}
}

// GET /memory.
func (h *memoryHandler) List(_ http.ResponseWriter, _ *http.Request) Response {
	idx, err := h.memoryIndexer.MemoryIndex()
	if err != nil {
		if errors.Is(err, types.ErrIsNotExist) {
			return NewNotFound("agent memory is not found")
		}
		return NewInternalError(err)
	}

	return NewJSONResponse(http.StatusOK, MemoryRecordDTO(idx))
}

// GET /memory/{memory_name}.
func (h *memoryHandler) Get(_ http.ResponseWriter, r *http.Request) Response {
	memoryName := r.PathValue("memory_name")

	content, err := h.memoryRepo.GetMemory(memoryName)
	if err != nil {
		if errors.Is(err, types.ErrIsNotExist) {
			return NewBadRequest("this memory is not exist")
		}
		return NewInternalError(err)
	}

	dto := MemoryDTO{
		Name:    memoryName,
		Content: content,
	}

	return NewJSONResponse(http.StatusOK, dto)
}
