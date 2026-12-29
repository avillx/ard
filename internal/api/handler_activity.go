package api

import (
	"ard/internal/activity"
	"ard/internal/model"
	"errors"
	"fmt"
	"net/http"
	"time"
)

type activityHandler struct {
	store       activity.Repo
	activitySvc *activity.Service
}

func (h *activityHandler) getRange(_ http.ResponseWriter, r *http.Request) Response {
	q := r.URL.Query()

	from, err := time.Parse(time.RFC3339, q.Get("from"))
	if err != nil {
		return NewBadRequest(fmt.Sprintf("invalid from: %v", err))
	}

	var to time.Time // zero value: без верхней границы
	if raw := q.Get("to"); raw != "" {
		to, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			return NewBadRequest(fmt.Sprintf("invalid to: %v", err))
		}
	}

	logs, err := h.store.GetRange(from, to)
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

func (h *activityHandler) config(_ http.ResponseWriter, _ *http.Request) Response {
	cfg := h.activitySvc.Config()
	return NewJSONResponse(http.StatusOK, cfg)
}

func (h *activityHandler) saveConfig(_ http.ResponseWriter, r *http.Request) Response {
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
