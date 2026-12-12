package apis

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	humamcp "github.com/danielgtaylor/huma/v2/mcp"
	"github.com/sfarosu/go-tooling-portal/internal/metrics"
)

func withMCPTool(operation huma.Operation, description string) huma.Operation {
	operation = withStandardErrorResponses(operation)
	metrics.InitializeMCPTool(operation.OperationID)
	return humamcp.WithTool(
		operation,
		humamcp.WithName(operation.OperationID),
		humamcp.WithDescription(description),
	)
}

func withStandardErrorResponses(operation huma.Operation) huma.Operation {
	if operation.Responses == nil {
		operation.Responses = make(map[string]*huma.Response)
	}
	if operation.Method == http.MethodPost || strings.HasSuffix(operation.Path, "/htmx") {
		if _, documented := operation.Responses[strconv.Itoa(http.StatusUnprocessableEntity)]; !documented {
			operation.Errors = append(operation.Errors, http.StatusUnprocessableEntity)
		}
	}
	if operation.Method == http.MethodPost {
		for _, status := range []int{http.StatusRequestTimeout, http.StatusUnsupportedMediaType} {
			if _, documented := operation.Responses[strconv.Itoa(status)]; !documented {
				operation.Errors = append(operation.Errors, status)
			}
		}
	}
	if strings.HasSuffix(operation.Path, "/htmx") {
		if _, documented := operation.Responses[strconv.Itoa(http.StatusBadRequest)]; !documented {
			operation.Errors = append(operation.Errors, http.StatusBadRequest)
		}
	}
	if _, documented := operation.Responses[strconv.Itoa(http.StatusInternalServerError)]; !documented {
		operation.Errors = append(operation.Errors, http.StatusInternalServerError)
	}
	return operation
}
