package router

import (
	"github.com/somnifex/wekbgo/internal/handler"
)

func deploymentCapabilitiesFromRouter(params RouterParams) handler.DeploymentCapabilitiesData {
	return handler.BuildDeploymentCapabilities(handler.Edition, handler.DeploymentFeatureAvailability{
		Agents:      false,
		IM:          false,
		Embed:       false,
		MCPServer:   params.MCPEndpointHandler != nil && params.MCPServer != nil && params.MCPEndpointService != nil,
		API:         params.APIKeyService != nil,
		MCP:         false,
		WebSearch:   false,
		VectorStore: params.VectorStoreHandler != nil,
		Storage:     params.StorageBackendHandler != nil,
		Sandbox:     false,
	})
}
