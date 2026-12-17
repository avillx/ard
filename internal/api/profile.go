package api

import (
	"ard/internal/agent"
	"ard/internal/model"
	"ard/internal/profile"
	"errors"
	"net/http"
)

type profileHandler struct {
	svc *profile.Service
}

// GET /profile.
func (h *profileHandler) List(_ http.ResponseWriter, _ *http.Request) Response {
	profiles, err := h.svc.All()
	if err != nil {
		return NewInternalError(err)
	}

	dto := map[profile.ID]ProfileDTO{}
	for _, p := range profiles {
		dto[p.ID()] = profileToDTO(p)
	}

	return NewJSONResponse(http.StatusOK, dto)
}

// POST /profile/{id} DTO.
func (h *profileHandler) Create(_ http.ResponseWriter, r *http.Request) Response {
	id := profile.ID(r.PathValue("id"))

	ok, err := h.svc.IsExist(id)
	if err != nil {
		return NewInternalError(err)
	}

	if ok {
		return NewBadRequest("already exist")
	}

	return h.saveAgt(id, r)
}

// PUT /profile/{id}.
func (h *profileHandler) Update(_ http.ResponseWriter, r *http.Request) Response {
	id := profile.ID(r.PathValue("id"))

	// To ensure existence
	//
	exist, err := h.svc.IsExist(id)
	if err != nil {
		return NewInternalError(err)
	}

	if !exist {
		return NewBadRequest("agent is not exist")
	}

	return h.saveAgt(id, r)
}

func (h *profileHandler) saveAgt(agentID profile.ID, r *http.Request) Response {
	profileDTO, err := decode[ProfileDTO](r)
	if err != nil {
		return NewInvalidRequest(err)
	}

	if err := h.svc.Save(dtoToProfile(agentID, profileDTO)); err != nil {
		if errors.Is(err, agent.ErrToolServerIsNotExist) ||
			errors.Is(err, model.ErrModelNotExist) {
			return NewInvalidRequest(err)
		}

		return NewInternalError(err)
	}

	return NewResponse(http.StatusOK)
}

// GET /profile/{id} // DTO.
func (h *profileHandler) Read(_ http.ResponseWriter, r *http.Request) Response {
	id := profile.ID(r.PathValue("id"))

	exist, err := h.svc.IsExist(id)
	if err != nil {
		return NewInternalError(err)
	}

	if !exist {
		return NewBadRequest("agent is not exist")
	}

	p, err := h.svc.Get(id)
	if err != nil {
		return NewInternalError(err)
	}

	return NewJSONResponse(http.StatusOK, profileToDTO(p))
}

// DELETE /profile/{id}.
func (h *profileHandler) Delete(_ http.ResponseWriter, r *http.Request) Response {
	id := profile.ID(r.PathValue("id"))

	if err := h.svc.Delete(id); err != nil {
		if errors.Is(err, profile.ErrProfileIsNotExist) {
			return NewBadRequest(err.Error())
		}
		return NewInternalError(err)
	}

	return NewResponse(http.StatusOK)
}
