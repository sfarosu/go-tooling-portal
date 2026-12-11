package apis

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/sfarosu/go-tooling-portal/internal/service"
)

const defaultK8sRegistrySecretIndentationSpaces = 2

// K8sRegistrySecretInput is the request structure for /api/k8sregistrysecret.
type K8sRegistrySecretInput struct {
	Body struct {
		Registry    string `json:"registry" example:"registry.example.com" doc:"Container registry hostname, optionally with a port or repository path" minLength:"1"`
		Username    string `json:"username" doc:"Registry username" minLength:"1"`
		AccessToken string `json:"accessToken" doc:"Registry access token used as the password" minLength:"1"`
		Name        string `json:"name" example:"registry-creds" doc:"Kubernetes Secret name" minLength:"1"`
		Namespace   string `json:"namespace,omitempty" example:"apps" doc:"Optional Kubernetes namespace"`
		Spaces      *int   `json:"spaces,omitempty" default:"2" example:"2" doc:"Number of spaces for YAML indentation (2-9)" minimum:"2" maximum:"9"`
	}
}

// K8sRegistrySecretOutput is the response structure for /api/k8sregistrysecret.
type K8sRegistrySecretOutput struct {
	Body struct {
		Result string `json:"result"`
	}
}

// RegisterK8sRegistrySecret registers the Kubernetes registry Secret generator JSON endpoint.
func RegisterK8sRegistrySecret(api huma.API) {
	huma.Register(api, withMCPTool(huma.Operation{
		OperationID:   "k8s-registry-secret-generator",
		Summary:       "Generate a Kubernetes registry Secret (JSON)",
		Description:   "Generates a Kubernetes image pull Secret manifest for a container registry using a username and access token, with configurable YAML indentation.",
		Method:        http.MethodPost,
		Path:          "/api/k8sregistrysecret",
		DefaultStatus: http.StatusOK,
		Tags:          []string{"K8s Registry Secret Generator"},
		Responses: map[string]*huma.Response{
			"200": {Description: "JSON response containing the Kubernetes Secret YAML manifest."},
			"400": {Description: "Bad request - invalid input."},
		},
	}, "Generate a Kubernetes image pull Secret for a container registry from a username and access token. The result contains base64-encoded registry credentials. YAML indentation is 2-9 spaces, default 2."), func(ctx context.Context, input *K8sRegistrySecretInput) (*K8sRegistrySecretOutput, error) {
		manifest, err := service.K8sRegistrySecret(
			input.Body.Registry,
			input.Body.Username,
			input.Body.AccessToken,
			input.Body.Name,
			input.Body.Namespace,
			k8sRegistrySecretIndentationSpaces(input.Body.Spaces),
		)
		if err != nil {
			// Do not log request fields: the request contains a registry access token.
			logError(ctx, "failed to generate Kubernetes registry Secret", "error", err)
			return nil, huma.Error400BadRequest("failed to generate Kubernetes registry Secret: " + err.Error())
		}

		response := &K8sRegistrySecretOutput{}
		response.Body.Result = manifest
		return response, nil
	})
}

func k8sRegistrySecretIndentationSpaces(spaces *int) int {
	if spaces == nil {
		return defaultK8sRegistrySecretIndentationSpaces
	}
	return *spaces
}
