package api

import (
	"ard/internal/mcp"
	"net/http"
)

// handler.
type mcpHandler struct {
	mcpSvc *mcp.Service
}

// GET /mcp.
func (h *mcpHandler) List(_ http.ResponseWriter, _ *http.Request) Response {
	mcpServers := MCPServersResponse{}
	for _, srv := range h.mcpSvc.List() {
		tools := ToolReprResponse{}
		for _, t := range srv.Tools() {
			tools[t.Name()] = t.Description()
		}

		mcpServers[srv.ID()] = MCPServerResponse{
			Config: srv.Config(),
			Tools:  tools,
		}
	}

	return NewJSONResponse(http.StatusOK, mcpServers)
}

// POST /mcp/{mcp}.
func (h *mcpHandler) Connect(_ http.ResponseWriter, r *http.Request) Response {
	mcpID := mcp.ServerID(r.PathValue("mcp"))

	connectReq, err := decodeValid[MCPConnectRequest](r)
	if err != nil {
		return NewBadRequest(err.Error())
	}

	if err := h.mcpSvc.SetServer(r.Context(), mcpID, connectReq.toServerGatewayConfig()); err != nil {
		// if mcp server is not starting well so problem in config
		// that's the reason of invalid request
		return NewBadRequest(err.Error())
	}

	return NewResponse(http.StatusOK)
}

// DELETE /mcp/{mcp}.
func (h *mcpHandler) Disconnect(_ http.ResponseWriter, r *http.Request) Response {
	mcpID := mcp.ServerID(r.PathValue("mcp"))
	if err := h.mcpSvc.DeleteServer(mcpID); err != nil {
		return NewInternalError(err)
	}
	return NewResponse(http.StatusOK)
}
