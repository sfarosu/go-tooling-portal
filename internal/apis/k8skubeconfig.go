package apis

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/sfarosu/go-tooling-portal/internal/service"
)

// K8sKubeconfigInput is the request for /api/k8skubeconfig.
type K8sKubeconfigInput struct {
	Body struct {
		Server        string `json:"server" example:"https://kubernetes.example.com:6443" doc:"HTTPS URL of the Kubernetes API server" minLength:"1"`
		Token         string `json:"token" doc:"Existing Kubernetes service account bearer token. This tool does not contact a cluster or issue tokens." minLength:"1"`
		CACertificate string `json:"caCertificate,omitempty" doc:"Optional PEM-encoded cluster CA certificate; embedded in the kubeconfig when provided"`
		Namespace     string `json:"namespace,omitempty" example:"apps" doc:"Optional default namespace for the current context; does not limit token permissions"`
		ClusterName   string `json:"clusterName,omitempty" example:"production" doc:"Optional kubeconfig cluster entry name; defaults to kubernetes"`
		UserName      string `json:"userName,omitempty" example:"deploy-bot" doc:"Optional kubeconfig user entry name; defaults to service-account"`
		ContextName   string `json:"contextName,omitempty" example:"deploy-bot@production" doc:"Optional current context name; defaults to userName@clusterName"`
	}
}

// K8sKubeconfigOutput contains the generated kubeconfig YAML.
type K8sKubeconfigOutput struct {
	Body struct {
		Result string `json:"result"`
	}
}

// RegisterK8sKubeconfig registers the K8s Kubeconfig Generator JSON endpoint.
func RegisterK8sKubeconfig(api huma.API) {
	huma.Register(api, withMCPTool(huma.Operation{
		OperationID:   "k8s-kubeconfig-generator",
		Summary:       "Generate a Kubernetes kubeconfig (JSON)",
		Description:   "Builds a kubeconfig from an HTTPS Kubernetes API server address and an existing service account token. Does not contact a cluster or issue tokens.",
		Method:        http.MethodPost,
		Path:          "/api/k8skubeconfig",
		DefaultStatus: http.StatusOK,
		Tags:          []string{"K8s Kubeconfig Generator"},
		Responses: map[string]*huma.Response{
			"200": {Description: "JSON response containing the kubeconfig YAML, including the supplied bearer token."},
			"400": {Description: "Invalid input."},
		},
	}, "Generate a kubeconfig from an HTTPS Kubernetes API server address and an existing service account bearer token. The result contains that token. This tool does not contact a cluster or issue tokens."), func(ctx context.Context, input *K8sKubeconfigInput) (*K8sKubeconfigOutput, error) {
		result, err := service.K8sKubeconfig(
			input.Body.Server,
			input.Body.Token,
			input.Body.CACertificate,
			input.Body.Namespace,
			input.Body.ClusterName,
			input.Body.UserName,
			input.Body.ContextName,
		)
		if err != nil {
			// Do not log request fields: the request contains a bearer token.
			logError(ctx, "failed to generate Kubernetes kubeconfig", "error", err)
			return nil, huma.Error400BadRequest("failed to generate Kubernetes kubeconfig: " + err.Error())
		}
		response := &K8sKubeconfigOutput{}
		response.Body.Result = result
		return response, nil
	})
}
