package api

import (
	"ard/internal/session"
	"ard/internal/types"
	"errors"
	"net/http"
)

type sessionHandler struct {
	sessSvc *session.Service
}

func (h *sessionHandler) Get(_ http.ResponseWriter, r *http.Request) Response {
	sessID := session.ID(r.PathValue("session"))

	sess, err := h.sessSvc.Session(sessID)
	if err != nil {
		if errors.Is(err, types.ErrIsNotExist) {
			return NewBadRequest("session is not exist")
		}
		return NewInternalError(err)
	}

	dto := SessionDTO{
		HeaderDTO: sessHeaderToDTO(sess),
		Messages:  messagesToDTO(sess.Messages()),
	}

	return NewJSONResponse(http.StatusOK, dto)
}

func (h *sessionHandler) Sessions(_ http.ResponseWriter, _ *http.Request) Response {
	dtos := []HeaderDTO{}

	sessions, err := h.sessSvc.Headers()
	if err != nil {
		// this route reaches only on agent is not exist
		if errors.Is(err, types.ErrIsNotExist) {
			return NewBadRequest("agent is not exist")
		}

		var brokenHeadersError *session.BrokenHeadersError
		// if is not a broken headers then is some the real internal problem
		if !errors.As(err, &brokenHeadersError) {
			return NewInternalError(err)
		}

		// packing broken headers
		for _, e := range brokenHeadersError.Errors {
			dtos = append(dtos, HeaderDTO{
				ID:    e.SessID,
				Cause: e.Error(),
			})
		}
	}

	for _, header := range sessions {
		dtos = append(dtos, sessHeaderToDTO(header))
	}

	return NewJSONResponse(http.StatusOK, dtos)
}

func (h *sessionHandler) Create(_ http.ResponseWriter, r *http.Request) Response {
	requestDTO, err := decode[SessionCreateDTO](r)
	if err != nil {
		return NewInvalidRequest(err)
	}

	sessID, err := h.sessSvc.Create(requestDTO.ProfileID, requestDTO.Instruction)
	if err != nil {
		if errors.Is(err, types.ErrIsNotExist) {
			return NewBadRequest("agent is not exist")
		}
		return NewInternalError(err)
	}

	dto := map[string]any{
		"id": sessID,
	}

	return NewJSONResponse(http.StatusOK, dto)
}

func (h *sessionHandler) Delete(_ http.ResponseWriter, r *http.Request) Response {
	sessID := session.ID(r.PathValue("session"))

	if err := h.sessSvc.Delete(sessID); err != nil {
		if errors.Is(err, types.ErrIsNotExist) {
			return NewBadRequest("session is not exist")
		}
		return NewInternalError(err)
	}

	return NewResponse(http.StatusOK)
}
