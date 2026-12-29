package api

import (
	"ard/internal/mcp"
	"errors"
	"net/http"
)

type mcpHandler struct {
	mcpSvc *mcp.Service
}

func (h *mcpHandler) list(_ http.ResponseWriter, _ *http.Request) Response {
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

func (h *mcpHandler) setServer(_ http.ResponseWriter, r *http.Request) Response {
	mcpID := mcp.ServerID(r.PathValue("mcp"))

	connectReq, err := decodeValid[MCPConnectRequest](r)
	if err != nil {
		return NewBadRequest(err.Error())
	}

	if err := h.mcpSvc.SetServer(r.Context(), mcpID, connectReq.toServerGatewayConfig()); err != nil {
		if errors.Is(err, mcp.ErrEmptyConfig) ||
			errors.Is(err, mcp.ErrTwoGateways) ||
			errors.Is(err, mcp.ErrHTTPGatewayRequireURL) ||
			errors.Is(err, mcp.ErrCommandGatewayRequireCommand) ||
			errors.Is(err, mcp.ErrHasNoGateway) {
			return NewBadRequest(err.Error())
		}
		return NewInternalError(err)
	}

	return NewResponse(http.StatusOK)
}

func (h *mcpHandler) deleteServer(_ http.ResponseWriter, r *http.Request) Response {
	mcpID := mcp.ServerID(r.PathValue("mcp"))
	if err := h.mcpSvc.DeleteServer(mcpID); err != nil {
		return NewInternalError(err)
	}
	return NewResponse(http.StatusOK)
}
