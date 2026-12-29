package api

import "net/http"

type healthHandler struct{}

func (h *healthHandler) health(_ http.ResponseWriter, _ *http.Request) Response {
	return NewResponse(http.StatusOK)
}
