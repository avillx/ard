package api

import (
	"ard/internal/activity"
	"ard/internal/model"
	"errors"
	"net/http"
)

type activityHandler struct {
	store       activity.Repo
	activitySvc *activity.Service
}

func (h *activityHandler) Activity(_ http.ResponseWriter, r *http.Request) Response {
	request, err := decodeValid[ActivityRequest](r)
	if err != nil {
		return NewBadRequest(err.Error())
	}

	logs, err := h.store.GetRange(request.From, request.To)
	if err != nil {
		return NewInternalError(err)
	}

	responses := []ActivityResponse{}
	for _, l := range logs {
		responses = append(responses, ActivityResponse{
			Date:    l.Date.Format("2006-01-02"),
			Content: l.Content,
		})
	}

	return NewJSONResponse(http.StatusOK, responses)
}

// GET /acivity/config.
func (h *activityHandler) Config(_ http.ResponseWriter, _ *http.Request) Response {
	cfg := h.activitySvc.Config()
	return NewJSONResponse(http.StatusOK, cfg)
}

// POST /activity/config.
func (h *activityHandler) SetConfig(_ http.ResponseWriter, r *http.Request) Response {
	configReq, err := decodeValid[ActivityConfigRequest](r)
	if err != nil {
		return NewBadRequest(err.Error())
	}
	if err := h.activitySvc.SaveConfig(configReq.toConfig()); err != nil {
		if errors.Is(err, model.ErrModelNotExist) {
			return NewBadRequest(err.Error())
		}
		return NewInternalError(err)
	}
	return NewResponse(http.StatusOK)
}
