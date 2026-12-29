package api

import (
	"ard/internal/model"
	"encoding/base64"
	"errors"
	"net/http"
)

type providerHandler struct {
	providerSvc *model.ProviderService
}

func (h *providerHandler) addProvider(_ http.ResponseWriter, r *http.Request) Response {
	createReq, err := decodeValid[ProviderCreateRequest](r)
	if err != nil {
		return NewBadRequest(err.Error())
	}

	if err := h.providerSvc.AddProvider(createReq.toProviderConfig()); err != nil {
		if errors.Is(err, model.ErrProviderExist) ||
			errors.Is(err, model.ErrUnsupportedAPI) {
			return NewBadRequest(err.Error())
		}
		return NewInternalError(err)
	}

	return NewResponse(http.StatusOK)
}

func (h *providerHandler) deleteProvider(_ http.ResponseWriter, r *http.Request) Response {
	providerID := model.ProviderID(r.PathValue("name"))

	if err := h.providerSvc.DeleteProvider(providerID); err != nil {
		if errors.Is(err, model.ErrProviderNotExist) {
			return NewNotFound("provider does not exist")
		}
		return NewInternalError(err)
	}
	return NewResponse(http.StatusOK)
}

func (h *providerHandler) getProvider(_ http.ResponseWriter, r *http.Request) Response {
	providerID := model.ProviderID(r.PathValue("name"))

	cfg, err := h.providerSvc.GetProvider(providerID)
	if err != nil {
		if errors.Is(err, model.ErrProviderNotExist) {
			return NewNotFound("provider does not exist")
		}
		return NewInternalError(err)
	}

	return NewJSONResponse(http.StatusOK, cfg)
}

func (h *providerHandler) updateProvider(_ http.ResponseWriter, r *http.Request) Response {
	providerID := model.ProviderID(r.PathValue("name"))

	patchReq, err := decodeValid[ProviderPatchRequest](r)
	if err != nil {
		return NewBadRequest(err.Error())
	}

	if err := h.providerSvc.UpdateProvider(providerID, patchReq.toProviderConfigPatch()); err != nil {
		if errors.Is(err, model.ErrProviderNotExist) {
			return NewNotFound("can't update, provider does not exist")
		}
		if errors.Is(err, model.ErrUnsupportedAPI) {
			return NewBadRequest(err.Error())
		}
		return NewInternalError(err)
	}

	return NewResponse(http.StatusOK)
}

func (h *providerHandler) getAll(_ http.ResponseWriter, _ *http.Request) Response {
	all, err := h.providerSvc.GetAll()
	if err != nil {
		return NewInternalError(err)
	}

	return NewJSONResponse(http.StatusOK, all)
}

func (h *providerHandler) setModel(_ http.ResponseWriter, r *http.Request) Response {
	providerID := model.ProviderID(r.PathValue("name"))
	encodedModelName := r.PathValue("model")

	modelNameData, err := base64.URLEncoding.DecodeString(encodedModelName)
	if err != nil {
		return NewBadRequest("'model' path value bad encoding")
	}

	modelCfgReq, err := decode[ModelConfigRequest](r)
	if err != nil {
		return NewBadRequest(err.Error())
	}

	if err := h.providerSvc.SetModel(providerID, string(modelNameData), modelCfgReq.toConfig()); err != nil {
		switch {
		case errors.Is(err, model.ErrEmptyModelName):
			return NewBadRequest("empty model name")
		case errors.Is(err, model.ErrProviderNotExist):
			return NewNotFound("provider does not exist")
		case errors.Is(err, model.ErrUnsupportedAPI):
			return NewBadRequest("api is not supported")
		default:
			return NewInternalError(err)
		}
	}

	return NewResponse(http.StatusOK)
}

func (h *providerHandler) deleteModel(_ http.ResponseWriter, r *http.Request) Response {
	providerID := model.ProviderID(r.PathValue("name"))
	encodedModelName := r.PathValue("model")

	modelNameData, err := base64.URLEncoding.DecodeString(encodedModelName)
	if err != nil {
		return NewBadRequest("model_name bad encoding")
	}

	if err := h.providerSvc.DeleteModel(providerID, string(modelNameData)); err != nil {
		if errors.Is(err, model.ErrProviderNotExist) {
			return NewNotFound("provider does not exist")
		}
		return NewInternalError(err)
	}

	return NewResponse(http.StatusOK)
}
