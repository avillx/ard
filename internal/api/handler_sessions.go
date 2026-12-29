package api

import (
	"ard/internal/chat"
	"ard/internal/profile"
	"ard/internal/session"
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
		if errors.Is(err, session.ErrSessionNotExist) {
			return NewBadRequest(err.Error())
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
		return NewBadRequest(err.Error())
	}

	extras := map[string]any{}
	if requestDTO.Instruction != "" {
		extras[chat.ExtrasInstructionKey] = requestDTO.Instruction
	}

	sessID, err := h.sessSvc.Create(requestDTO.ProfileID, extras)
	if err != nil {
		if errors.Is(err, profile.ErrProfileIsNotExist) {
			return NewBadRequest(err.Error())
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
		if errors.Is(err, session.ErrSessionNotExist) {
			return NewBadRequest(err.Error())
		}
		return NewInternalError(err)
	}

	return NewResponse(http.StatusOK)
}
