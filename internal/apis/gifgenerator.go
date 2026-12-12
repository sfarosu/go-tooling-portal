package apis

import (
	"context"
	"errors"
	"image/color"
	"io"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"github.com/sfarosu/go-tooling-portal/internal/service"
)

// GIFGeneratorInput contains multipart image files, display settings, and playback options.
type GIFGeneratorInput struct {
	RawBody huma.MultipartFormFiles[struct {
		Images                []huma.FormFile `form:"images" contentType:"image/jpeg,image/png" required:"true" minItems:"2" maxItems:"15"`
		DelaySeconds          float64         `form:"delaySeconds" example:"1" doc:"Seconds to display each image, from 0.1 to 10" minimum:"0.1" maximum:"10" required:"true"`
		BackgroundColor       string          `form:"backgroundColor" example:"#ffffff" doc:"Opaque background color as #RRGGBB" pattern:"^#[0-9A-Fa-f]{6}$" required:"false"`
		TransparentBackground bool            `form:"transparentBackground" example:"false" doc:"Use transparent canvas padding and preserve transparent PNG pixels" default:"false" required:"false"`
		LoopCount             int             `form:"loopCount" example:"0" doc:"Total plays; 0 means loop forever" minimum:"0" maximum:"65536" default:"0" required:"false"`
	}]
}

// GIFGeneratorOutput is the generated animated GIF download.
type GIFGeneratorOutput struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	Body               []byte `json:"-"`
}

// RegisterGIFGenerator registers the multipart GIF generator API operation.
func RegisterGIFGenerator(api huma.API) {
	// Multipart uploads and binary responses are not supported as MCP tools.
	huma.Register(api, withStandardErrorResponses(huma.Operation{
		OperationID:   "gif-generator",
		Summary:       "Create an animated GIF",
		Description:   "Creates a GIF from two to fifteen JPEG or PNG images (150 MiB combined maximum, 13 megapixels and 4100 pixels per side per image, 195 megapixels combined). Each frame uses an adaptive palette and dithering, but GIF is limited to 256 colors per frame. An optional background color defaults to white; transparentBackground makes canvas padding and transparent PNG pixels transparent. GIF transparency is binary. loopCount is total plays, with 0 meaning infinite.",
		Method:        http.MethodPost,
		Path:          "/api/gifgenerator",
		DefaultStatus: http.StatusOK,
		Tags:          []string{"GIF Generator"},
		Responses: map[string]*huma.Response{
			"200": {
				Description: "Generated animated GIF file.",
				Content: map[string]*huma.MediaType{
					"image/gif": {
						Schema: &huma.Schema{Type: "string", Format: "binary"},
					},
				},
			},
			"400": {Description: "Invalid image, frame duration, background color, or play count."},
			"413": {Description: "Combined image data exceeds the upload limit."},
		},
	}), func(_ context.Context, input *GIFGeneratorInput) (*GIFGeneratorOutput, error) {
		form := input.RawBody.Data()
		if form == nil {
			return nil, huma.Error400BadRequest("image files and a frame duration are required")
		}

		readers := make([]io.ReadSeeker, len(form.Images))
		for i, file := range form.Images {
			if file.File != nil {
				defer file.Close()
			}
			readers[i] = file.File
		}

		background, err := parseGIFBackgroundColor(form.BackgroundColor)
		if err != nil {
			return nil, huma.Error400BadRequest(err.Error())
		}
		result, err := service.GenerateAnimatedGIF(readers, service.GIFOptions{
			DelaySeconds:          form.DelaySeconds,
			Background:            background,
			TransparentBackground: form.TransparentBackground,
			LoopCount:             form.LoopCount,
		})
		if err != nil {
			if errors.Is(err, service.ErrGIFUploadTooLarge) {
				return nil, huma.NewError(http.StatusRequestEntityTooLarge, err.Error())
			}
			if errors.Is(err, service.ErrGIFEncodingFailed) {
				return nil, huma.Error500InternalServerError("failed to encode GIF")
			}
			return nil, huma.Error400BadRequest(err.Error())
		}

		return &GIFGeneratorOutput{
			ContentType:        "image/gif",
			ContentDisposition: `attachment; filename="animated.gif"`,
			Body:               result,
		}, nil
	})
}

func parseGIFBackgroundColor(value string) (color.RGBA, error) {
	if value == "" {
		return color.RGBA{R: 255, G: 255, B: 255, A: 255}, nil
	}
	if len(value) != 7 || value[0] != '#' {
		return color.RGBA{}, errors.New("background color must use #RRGGBB format")
	}
	rgb, err := strconv.ParseUint(value[1:], 16, 24)
	if err != nil {
		return color.RGBA{}, errors.New("background color must use #RRGGBB format")
	}
	return color.RGBA{
		R: uint8(rgb >> 16),
		G: uint8(rgb >> 8),
		B: uint8(rgb),
		A: 255,
	}, nil
}
