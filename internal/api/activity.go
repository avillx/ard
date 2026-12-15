package api

import (
	"ard/internal/agent"
	"ard/internal/memory"
	"ard/internal/types"
	"errors"
	"net/http"
)

type activityHandler struct {
	store       agent.ActivityRepo
	activitySvc *memory.ActivityService
}

func (h *activityHandler) Activity(_ http.ResponseWriter, r *http.Request) Response {
	request, err := decode[ActivityRequestDTO](r)
	if err != nil {
		return NewInvalidRequest(err)
	}

	logs, err := h.store.GetRange(request.From, request.To)
	if err != nil {
		if errors.Is(err, types.ErrIsNotExist) {
			return NewNotFound("agent is not found")
		}
		return NewInternalError(err)
	}

	responseDTO := []ActivityDTO{}
	for _, l := range logs {
		responseDTO = append(responseDTO, ActivityDTO{
			Date:    l.Date.Format("2006-01-02"),
			Content: l.Content,
		})
	}

	return NewJSONResponse(http.StatusOK, responseDTO)
}

// GET /acivity/config.
func (h *activityHandler) Config(_ http.ResponseWriter, _ *http.Request) Response {
	cfg := h.activitySvc.Config()
	return NewJSONResponse(http.StatusOK, cfg)
}

// POST /activity/config.
func (h *activityHandler) SetConfig(_ http.ResponseWriter, r *http.Request) Response {
	newCfg, err := decode[memory.ActivityConfig](r)
	if err != nil {
		return NewInvalidRequest(err)
	}
	if err := h.activitySvc.SaveConfig(newCfg); err != nil {
		if errors.Is(err, types.ErrIsNotExist) {
			return NewBadRequest(err.Error())
		}
		return NewInternalError(err)
	}
	return NewResponse(http.StatusOK)
}
