package apis

import (
	"context"
	"errors"
	"html/template"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"github.com/sfarosu/go-tooling-portal/internal/service"
)

// K8sRegistrySecretHTMXInput is the request structure for /api/k8sregistrysecret/htmx.
type K8sRegistrySecretHTMXInput struct {
	HtmxHeader bool `header:"HX-Request" doc:"Set to true when calling this HTMX endpoint."`
	Body       struct {
		Registry    string `json:"registry" doc:"Container registry hostname, optionally with a port or repository path" minLength:"1"`
		Username    string `json:"username" doc:"Registry username" minLength:"1"`
		AccessToken string `json:"accessToken" doc:"Registry access token used as the password" minLength:"1"`
		Name        string `json:"name" doc:"Kubernetes Secret name" minLength:"1"`
		Namespace   string `json:"namespace,omitempty" doc:"Optional Kubernetes namespace"`
		Spaces      string `json:"spaces,omitempty" default:"2" doc:"Number of spaces for YAML indentation (2-9)"`
	}
}

func (input *K8sRegistrySecretHTMXInput) Resolve(ctx huma.Context) []error {
	parsed, err := strconv.ParseBool(ctx.Header("HX-Request"))
	if err != nil {
		input.HtmxHeader = false
		return nil
	}
	input.HtmxHeader = parsed
	return nil
}

// K8sRegistrySecretHTMXOutput returns an HTML fragment for the generated manifest.
type K8sRegistrySecretHTMXOutput struct {
	ContentType string `header:"Content-Type"`
	Body        []byte `json:"-"`
}

var k8sRegistrySecretResultTmpl = template.Must(template.New("k8s-registry-secret-result").Parse(`
<div>
  <label for="k8s-registry-secret-result-input" class="form-label">Kubernetes Secret manifest</label>
  <div class="input-group w-100">
    <textarea class="form-control custom-output" id="k8s-registry-secret-result-input"
      readonly aria-label="Kubernetes Secret manifest" rows="18">{{.Manifest}}</textarea>
    <button class="btn btn-graphite" type="button"
      onclick="copyToClipboard('k8s-registry-secret-result-input')"
      aria-label="Copy Kubernetes Secret manifest" tabindex="-1">
      <i class="bi bi-clipboard"></i>
    </button>
  </div>
</div>
`))

// RegisterK8sRegistrySecretHTMX registers the HTMX endpoint for the generator.
func RegisterK8sRegistrySecretHTMX(api huma.API) {
	huma.Register(api, withStandardErrorResponses(huma.Operation{
		OperationID:   "k8s-registry-secret-generator-htmx",
		Summary:       "Generate a Kubernetes registry Secret (HTMX)",
		Description:   "Generates a Kubernetes image pull Secret YAML manifest. Requires HX-Request: true and returns an HTML fragment.",
		Method:        http.MethodPost,
		Path:          "/api/k8sregistrysecret/htmx",
		DefaultStatus: http.StatusOK,
		Tags:          []string{"K8s Registry Secret Generator"},
		Responses: map[string]*huma.Response{
			"200": {Description: "HTML fragment containing the Kubernetes Secret manifest or a user-visible error.", Content: map[string]*huma.MediaType{"text/html": {}}},
			"400": {Description: "Invalid input or the required HX-Request: true header is missing."},
		},
	}), func(ctx context.Context, input *K8sRegistrySecretHTMXInput) (*K8sRegistrySecretHTMXOutput, error) {
		spaces := defaultK8sRegistrySecretIndentationSpaces
		var err error
		if input.Body.Spaces != "" {
			spaces, err = strconv.Atoi(input.Body.Spaces)
			if err != nil {
				err = errors.New("indentation must be an integer")
			}
		}
		var manifest string
		if err == nil {
			manifest, err = service.K8sRegistrySecret(
				input.Body.Registry,
				input.Body.Username,
				input.Body.AccessToken,
				input.Body.Name,
				input.Body.Namespace,
				spaces,
			)
		}
		if err != nil {
			// Do not log request fields: the request contains a registry access token.
			logError(ctx, "failed to generate Kubernetes registry Secret", "error", err)
			if input.HtmxHeader {
				return &K8sRegistrySecretHTMXOutput{ContentType: "text/html; charset=utf-8", Body: []byte(generateHTMXError(err))}, nil
			}
			return nil, huma.Error400BadRequest("failed to generate Kubernetes registry Secret: " + err.Error())
		}
		if !input.HtmxHeader {
			return nil, huma.Error400BadRequest("This endpoint only supports HTMX requests with HX-Request header set to true; use /api/k8sregistrysecret for JSON responses")
		}

		body, err := renderHTMXTemplate(k8sRegistrySecretResultTmpl, map[string]string{"Manifest": manifest})
		if err != nil {
			logError(ctx, "failed to render Kubernetes registry Secret", "error", err)
			return nil, huma.Error500InternalServerError("failed to render Kubernetes registry Secret")
		}
		return &K8sRegistrySecretHTMXOutput{ContentType: "text/html; charset=utf-8", Body: body}, nil
	})
}
