package api

import (
	"ard/internal/mcp"
	"ard/internal/types"
	"errors"
	"net/http"
)

// handler.
type mcpHandler struct {
	mcpSvc *mcp.Service
}

// GET /mcp.
func (h *mcpHandler) List(_ http.ResponseWriter, _ *http.Request) Response {
	mcpServers := MCPServersDTO{}
	for _, srv := range h.mcpSvc.List() {
		tools := ToolReprDTO{}
		for _, t := range srv.Tools() {
			tools[t.Name()] = t.Description()
		}

		mcpServers[srv.ID()] = MCPServerDTO{
			Config: srv.Config(),
			Tools:  tools,
		}
	}

	return NewJSONResponse(http.StatusOK, mcpServers)
}

// POST /mcp/{mcp}.
func (h *mcpHandler) Connect(_ http.ResponseWriter, r *http.Request) Response {
	mcpID := mcp.ServerID(r.PathValue("mcp"))

	gatewayConfig, err := decode[mcp.ServerGatewayConfig](r)
	if err != nil {
		return NewInvalidRequest(err)
	}

	if err := h.mcpSvc.SetServer(r.Context(), mcpID, gatewayConfig); err != nil {
		// if mcp server is not starting well so problem in config
		// that's the reason of invalid request
		return NewInvalidRequest(err)
	}

	return NewResponse(http.StatusOK)
}

// DELETE /mcp/{mcp}.
func (h *mcpHandler) Disconnect(_ http.ResponseWriter, r *http.Request) Response {
	mcpID := mcp.ServerID(r.PathValue("mcp"))
	if err := h.mcpSvc.DeleteServer(mcpID); err != nil {
		if errors.Is(err, types.ErrIsNotExist) {
			return NewBadRequest(err.Error())
		}
		return NewInternalError(err)
	}
	return NewResponse(http.StatusOK)
}
