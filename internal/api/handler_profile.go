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

func (h *profileHandler) GetAllProfilePatches(_ http.ResponseWriter, _ *http.Request) Response {
	profiles, err := h.svc.AllPatches()
	if err != nil {
		return NewInternalError(err)
	}

	dto := map[profile.ID]ProfilePatchDTO{}
	for pID, p := range profiles {
		dto[pID] = profilePatchToDTO(p)
	}

	return NewJSONResponse(http.StatusOK, dto)
}

func (h *profileHandler) PostProfilePatch(_ http.ResponseWriter, r *http.Request) Response {
	profileID := profile.ID(r.PathValue("id"))

	profileDTO, err := decode[ProfilePatchDTO](r)
	if err != nil {
		return NewBadRequest(err.Error())
	}

	if err := h.svc.Save(dtoToProfilePatch(profileID, profileDTO)); err != nil {
		if errors.Is(err, agent.ErrToolServerIsNotExist) ||
			errors.Is(err, model.ErrModelNotExist) {
			return NewBadRequest(err.Error())
		}

		return NewInternalError(err)
	}

	return NewResponse(http.StatusOK)
}

func (h *profileHandler) DeleteProfilePatch(_ http.ResponseWriter, r *http.Request) Response {
	id := profile.ID(r.PathValue("id"))

	if err := h.svc.Delete(id); err != nil {
		return NewInternalError(err)
	}

	return NewResponse(http.StatusOK)
}

func (h *profileHandler) GetCurrentProfile(_ http.ResponseWriter, r *http.Request) Response {
	id := profile.ID(r.PathValue("id"))

	exist, err := h.svc.IsExist(id)
	if err != nil {
		return NewInternalError(err)
	}

	if !exist {
		return NewBadRequest("profile is not exist")
	}

	p, err := h.svc.Get(id)
	if err != nil {
		return NewInternalError(err)
	}

	return NewJSONResponse(http.StatusOK, profileToDto(p))
}
