package apis

import (
	"github.com/danielgtaylor/huma/v2"
	humamcp "github.com/danielgtaylor/huma/v2/mcp"
	"github.com/sfarosu/go-tooling-portal/internal/metrics"
)

func withMCPTool(operation huma.Operation, description string) huma.Operation {
	metrics.InitializeMCPTool(operation.OperationID)
	return humamcp.WithTool(
		operation,
		humamcp.WithName(operation.OperationID),
		humamcp.WithDescription(description),
	)
}
