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

// GoStructGeneratorHTMXInput is the request structure for the HTMX endpoint.
type GoStructGeneratorHTMXInput struct {
	HtmxHeader bool `header:"HX-Request" doc:"Set to true when calling this HTMX endpoint."`
	Body       struct {
		Input    string `json:"input" minLength:"1"`
		TypeName string `json:"typeName,omitempty"`
		Spaces   string `json:"spaces,omitempty" default:"4" doc:"Number of spaces for indentation (2-9)"`
	}
}

func (input *GoStructGeneratorHTMXInput) Resolve(ctx huma.Context) []error {
	value, err := strconv.ParseBool(ctx.Header("HX-Request"))
	if err == nil {
		input.HtmxHeader = value
	}
	return nil
}

// GoStructGeneratorHTMXOutput returns an HTML fragment to the web UI.
type GoStructGeneratorHTMXOutput struct {
	ContentType string `header:"Content-Type"`
	Body        []byte `json:"-"`
}

var goStructGeneratorResultTmpl = template.Must(template.New("gostructgenerator-result").Parse(`
<div>
  <label for="gostructgenerator-result-input" class="form-label">Generated result</label>
  <div class="input-group w-100">
    <textarea class="form-control custom-output" id="gostructgenerator-result-input"
      readonly aria-label="Generated Go struct" rows="25">{{.Result}}</textarea>
    <button class="btn btn-graphite" type="button"
      onclick="copyToClipboard('gostructgenerator-result-input')"
      aria-label="Copy generated Go struct" tabindex="-1">
      <i class="bi bi-clipboard"></i>
    </button>
  </div>
</div>
`))

// RegisterGoStructGeneratorHTMX registers the HTMX Go struct generator endpoint.
func RegisterGoStructGeneratorHTMX(api huma.API) {
	huma.Register(api, withStandardErrorResponses(huma.Operation{
		OperationID:   "go-struct-generator-htmx",
		Summary:       "Generate Go structs from JSON or YAML (HTMX)",
		Description:   "Generates nested Go structs from a JSON or YAML object. Requires the HX-Request: true header.",
		Method:        http.MethodPost,
		Path:          "/api/gostructgenerator/htmx",
		DefaultStatus: http.StatusOK,
		Tags:          []string{"Go Struct Generator"},
		Responses: map[string]*huma.Response{
			"200": {
				Description: "HTML fragment containing the generated Go struct or a user-visible error.",
				Content:     map[string]*huma.MediaType{"text/html": {}},
			},
			"400": {Description: "Invalid input or the required HX-Request: true header is missing."},
		},
	}), func(ctx context.Context, input *GoStructGeneratorHTMXInput) (*GoStructGeneratorHTMXOutput, error) {
		spaces := defaultGoStructIndentationSpaces
		var result string
		var err error
		if input.Body.Spaces != "" {
			spaces, err = strconv.Atoi(input.Body.Spaces)
			if err != nil {
				err = errors.New("indentation spaces must be an integer")
			}
		}
		if err == nil {
			result, err = service.GenerateGoStruct(input.Body.Input, input.Body.TypeName, spaces)
		}
		if err != nil {
			logError(ctx, "failed to generate Go struct")
			if input.HtmxHeader {
				return &GoStructGeneratorHTMXOutput{
					ContentType: "text/html; charset=utf-8",
					Body:        []byte(generateHTMXError(err)),
				}, nil
			}
			return nil, huma.Error400BadRequest("Go struct generation failed: " + err.Error())
		}

		if !input.HtmxHeader {
			return nil, huma.Error400BadRequest("This endpoint only supports HTMX requests with HX-Request header set to true; use /api/gostructgenerator for JSON responses")
		}
		body, err := renderHTMXTemplate(goStructGeneratorResultTmpl, map[string]string{"Result": result})
		if err != nil {
			logError(ctx, "failed to render generated Go struct")
			return nil, huma.Error500InternalServerError("failed to render generated Go struct")
		}
		return &GoStructGeneratorHTMXOutput{
			ContentType: "text/html; charset=utf-8",
			Body:        body,
		}, nil
	})
}
