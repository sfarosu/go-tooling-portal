package apis

import (
	"context"
	"html/template"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"github.com/sfarosu/go-tooling-portal/internal/service"
)

// K8sKubeconfigHTMXInput is the request for /api/k8skubeconfig/htmx.
type K8sKubeconfigHTMXInput struct {
	HtmxHeader bool `header:"HX-Request" doc:"Set to true when calling this HTMX endpoint."`
	Body       struct {
		Server        string `json:"server" doc:"HTTPS URL of the Kubernetes API server" minLength:"1"`
		Token         string `json:"token" doc:"Existing Kubernetes service account bearer token" minLength:"1"`
		CACertificate string `json:"caCertificate,omitempty" doc:"Optional PEM-encoded cluster CA certificate"`
		Namespace     string `json:"namespace,omitempty" doc:"Optional default context namespace; does not limit token permissions"`
		ClusterName   string `json:"clusterName,omitempty" doc:"Optional kubeconfig cluster entry name"`
		UserName      string `json:"userName,omitempty" doc:"Optional kubeconfig user entry name"`
		ContextName   string `json:"contextName,omitempty" doc:"Optional current context name"`
	}
}

func (input *K8sKubeconfigHTMXInput) Resolve(ctx huma.Context) []error {
	parsed, err := strconv.ParseBool(ctx.Header("HX-Request"))
	if err != nil {
		input.HtmxHeader = false
		return nil
	}
	input.HtmxHeader = parsed
	return nil
}

// K8sKubeconfigHTMXOutput returns the kubeconfig in an HTML fragment.
type K8sKubeconfigHTMXOutput struct {
	ContentType string `header:"Content-Type"`
	Body        []byte `json:"-"`
}

var k8sKubeconfigResultTmpl = template.Must(template.New("k8s-kubeconfig-result").Parse(`
<div>
  <label for="k8s-kubeconfig-result-input" class="form-label">Kubeconfig YAML (contains your bearer token)</label>
  <div class="input-group w-100">
    <textarea class="form-control custom-output" id="k8s-kubeconfig-result-input"
      readonly aria-label="Generated kubeconfig YAML" rows="22">{{.Kubeconfig}}</textarea>
    <button class="btn btn-graphite" type="button"
      onclick="copyToClipboard('k8s-kubeconfig-result-input')"
      aria-label="Copy kubeconfig YAML" tabindex="-1">
      <i class="bi bi-clipboard"></i>
    </button>
  </div>
</div>
`))

// RegisterK8sKubeconfigHTMX registers the HTMX endpoint for the generator.
func RegisterK8sKubeconfigHTMX(api huma.API) {
	huma.Register(api, withStandardErrorResponses(huma.Operation{
		OperationID:   "k8s-kubeconfig-generator-htmx",
		Summary:       "Generate a Kubernetes kubeconfig (HTMX)",
		Description:   "Generates kubeconfig YAML from an API server address and an existing service account token. Requires HX-Request: true. Does not contact a cluster or issue tokens.",
		Method:        http.MethodPost,
		Path:          "/api/k8skubeconfig/htmx",
		DefaultStatus: http.StatusOK,
		Tags:          []string{"K8s Kubeconfig Generator"},
		Responses: map[string]*huma.Response{
			"200": {Description: "HTML fragment containing the kubeconfig YAML or a user-visible error.", Content: map[string]*huma.MediaType{"text/html": {}}},
			"400": {Description: "Invalid input or the required HX-Request: true header is missing."},
		},
	}), func(ctx context.Context, input *K8sKubeconfigHTMXInput) (*K8sKubeconfigHTMXOutput, error) {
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
			if input.HtmxHeader {
				return &K8sKubeconfigHTMXOutput{ContentType: "text/html; charset=utf-8", Body: []byte(generateHTMXError(err))}, nil
			}
			return nil, huma.Error400BadRequest("failed to generate Kubernetes kubeconfig: " + err.Error())
		}
		if !input.HtmxHeader {
			return nil, huma.Error400BadRequest("This endpoint only supports HTMX requests with HX-Request header set to true; use /api/k8skubeconfig for JSON responses")
		}
		body, err := renderHTMXTemplate(k8sKubeconfigResultTmpl, map[string]string{"Kubeconfig": result})
		if err != nil {
			logError(ctx, "failed to render Kubernetes kubeconfig", "error", err)
			return nil, huma.Error500InternalServerError("failed to render Kubernetes kubeconfig")
		}
		return &K8sKubeconfigHTMXOutput{ContentType: "text/html; charset=utf-8", Body: body}, nil
	})
}
