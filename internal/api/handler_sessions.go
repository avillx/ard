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

func (h *sessionHandler) session(_ http.ResponseWriter, r *http.Request) Response {
	sessID := session.ID(r.PathValue("session"))

	sess, err := h.sessSvc.Session(sessID)
	if err != nil {
		if errors.Is(err, session.ErrSessionNotExist) {
			return NewBadRequest(err.Error())
		}
		return NewInternalError(err)
	}

	response := SessionResponse{
		SessionHeaderResponse: sessionHeaderToResponse(sess),
		Messages:              messagesToResponses(sess.Messages()),
	}

	return NewJSONResponse(http.StatusOK, response)
}

func (h *sessionHandler) headers(_ http.ResponseWriter, _ *http.Request) Response {
	responses := []SessionHeaderResponse{}

	sessions, err := h.sessSvc.Headers()
	if err != nil {
		var brokenHeadersError *session.BrokenHeadersError
		// if it is not a broken headers error then it is a real internal problem
		if !errors.As(err, &brokenHeadersError) {
			return NewInternalError(err)
		}

		// packing broken headers
		for _, e := range brokenHeadersError.Errors {
			responses = append(responses, SessionHeaderResponse{
				ID:    e.SessID,
				Cause: e.Error(),
			})
		}
	}

	for _, header := range sessions {
		responses = append(responses, sessionHeaderToResponse(header))
	}

	return NewJSONResponse(http.StatusOK, responses)
}

func (h *sessionHandler) create(_ http.ResponseWriter, r *http.Request) Response {
	createReq, err := decode[SessionCreateRequest](r)
	if err != nil {
		return NewBadRequest(err.Error())
	}

	extras := map[string]any{}
	if createReq.Instruction != "" {
		extras[chat.ExtrasInstructionKey] = createReq.Instruction
	}

	sessID, err := h.sessSvc.Create(createReq.ProfileID, extras)
	if err != nil {
		if errors.Is(err, profile.ErrProfileIsNotExist) {
			return NewBadRequest(err.Error())
		}
		return NewInternalError(err)
	}

	response := map[string]any{
		"id": sessID,
	}

	return NewJSONResponse(http.StatusOK, response)
}

func (h *sessionHandler) delete(_ http.ResponseWriter, r *http.Request) Response {
	sessID := session.ID(r.PathValue("session"))

	if err := h.sessSvc.Delete(sessID); err != nil {
		if errors.Is(err, session.ErrSessionNotExist) {
			return NewBadRequest(err.Error())
		}
		return NewInternalError(err)
	}

	return NewResponse(http.StatusOK)
}
