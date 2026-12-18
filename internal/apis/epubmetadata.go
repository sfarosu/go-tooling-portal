package apis

import (
	"context"
	"io"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/sfarosu/go-tooling-portal/internal/service"
)

// EPUBInspectInput uploads a book for metadata and cover inspection.
type EPUBInspectInput struct {
	RawBody huma.MultipartFormFiles[struct {
		Book huma.FormFile `form:"book" contentType:"application/epub+zip,application/zip,application/octet-stream" required:"true"`
	}]
}

type EPUBInspectOutput struct {
	Body service.EPUBMetadata
}

type EPUBEditInput struct {
	RawBody huma.MultipartFormFiles[struct {
		Book        huma.FormFile `form:"book" contentType:"application/epub+zip,application/zip,application/octet-stream" required:"true"`
		Cover       huma.FormFile `form:"cover" contentType:"image/jpeg,image/png" required:"false"`
		Title       string        `form:"title" maxLength:"500" required:"false"`
		Author      string        `form:"author" maxLength:"500" required:"false"`
		Description string        `form:"description" maxLength:"10000" required:"false"`
		Language    string        `form:"language" maxLength:"50" required:"false"`
		Publisher   string        `form:"publisher" maxLength:"500" required:"false"`
	}]
}

type EPUBEditOutput struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	Body               []byte `json:"-"`
}

// RegisterEPUBMetadata registers EPUB inspection and edit operations with Huma.
func RegisterEPUBMetadata(api huma.API) {
	huma.Register(api, withStandardErrorResponses(huma.Operation{
		OperationID: "epub-metadata-inspect", Summary: "Inspect EPUB metadata and cover",
		Description: "Reads metadata and the declared cover image from an uploaded EPUB. Uploads are processed in memory and are not retained.",
		Method:      http.MethodPost, Path: "/api/epubmetadata/inspect", DefaultStatus: http.StatusOK,
		Tags: []string{"EPUB Metadata Editor"}, Responses: map[string]*huma.Response{
			"200": {Description: "Book metadata and base64-encoded cover image."},
			"400": {Description: "Invalid or unsupported EPUB archive."},
		},
	}), func(_ context.Context, input *EPUBInspectInput) (*EPUBInspectOutput, error) {
		form := input.RawBody.Data()
		if form == nil || form.Book.File == nil {
			return nil, huma.Error400BadRequest("upload an EPUB file")
		}
		defer form.Book.Close()
		data, err := io.ReadAll(form.Book.File)
		if err != nil {
			return nil, huma.Error400BadRequest("failed to read EPUB upload")
		}
		metadata, err := service.EPUBInspect(data)
		if err != nil {
			return nil, huma.Error400BadRequest(err.Error())
		}
		return &EPUBInspectOutput{Body: metadata}, nil
	})

	huma.Register(api, withStandardErrorResponses(huma.Operation{
		OperationID: "epub-metadata-edit", Summary: "Edit EPUB metadata and cover",
		Description: "Updates EPUB metadata and optionally replaces its cover artwork. The edit also ensures the selected cover is the first page by moving an existing cover page or adding one when needed. When replacing a declared cover image, the replacement format must match that image. Returns a modified EPUB archive.",
		Method:      http.MethodPost, Path: "/api/epubmetadata/edit", DefaultStatus: http.StatusOK,
		Tags: []string{"EPUB Metadata Editor"}, Responses: map[string]*huma.Response{
			"200": {Description: "Edited EPUB archive.", Content: map[string]*huma.MediaType{"application/epub+zip": {Schema: &huma.Schema{Type: "string", Format: "binary"}}}},
			"400": {Description: "Invalid EPUB, metadata, or replacement cover image."},
		},
	}), func(_ context.Context, input *EPUBEditInput) (*EPUBEditOutput, error) {
		form := input.RawBody.Data()
		if form == nil || form.Book.File == nil {
			return nil, huma.Error400BadRequest("upload an EPUB file")
		}
		defer form.Book.Close()
		data, err := io.ReadAll(form.Book.File)
		if err != nil {
			return nil, huma.Error400BadRequest("failed to read EPUB upload")
		}
		var cover []byte
		if form.Cover.IsSet && form.Cover.File != nil {
			defer form.Cover.Close()
			cover, err = io.ReadAll(form.Cover.File)
			if err != nil {
				return nil, huma.Error400BadRequest("failed to read cover image")
			}
		}
		result, err := service.EPUBEdit(data, form.Title, form.Author, form.Description, form.Language, form.Publisher, cover)
		if err != nil {
			return nil, huma.Error400BadRequest(err.Error())
		}
		return &EPUBEditOutput{ContentType: "application/epub+zip", ContentDisposition: `attachment; filename="edited.epub"`, Body: result}, nil
	})
}
