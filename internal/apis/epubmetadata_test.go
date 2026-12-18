package apis

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
)

func apiTestEPUB(t *testing.T) []byte {
	t.Helper()
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	mime, _ := w.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	_, _ = mime.Write([]byte("application/epub+zip"))
	for name, body := range map[string]string{
		"META-INF/container.xml": `<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="book.opf"/></rootfiles></container>`,
		"book.opf":               `<package xmlns="http://www.idpf.org/2007/opf" xmlns:dc="http://purl.org/dc/elements/1.1/"><metadata><dc:title>Book</dc:title><dc:creator>Author</dc:creator></metadata><manifest><item id="cover" href="cover.png" media-type="image/png" properties="cover-image"/></manifest><spine/></package>`,
		"cover.png":              "cover",
	} {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write([]byte(body))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestEPUBMetadataInspectAndEditHandlers(t *testing.T) {
	router := setupTestAPI(RegisterEPUBMetadata)
	book := apiTestEPUB(t)
	var inspectBody bytes.Buffer
	iw := multipart.NewWriter(&inspectBody)
	part, err := iw.CreateFormFile("book", "test.epub")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(book)
	_ = iw.Close()
	inspect := httptest.NewRequest(http.MethodPost, "/api/epubmetadata/inspect", &inspectBody)
	inspect.Header.Set("Content-Type", iw.FormDataContentType())
	ir := httptest.NewRecorder()
	router.ServeHTTP(ir, inspect)
	if ir.Code != http.StatusOK {
		t.Fatalf("inspect status %d: %s", ir.Code, ir.Body.String())
	}
	var got struct {
		Title  string `json:"title"`
		Author string `json:"author"`
	}
	if err := json.Unmarshal(ir.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Title != "Book" || got.Author != "Author" {
		t.Fatalf("unexpected metadata: %#v", got)
	}
	var editBody bytes.Buffer
	ew := multipart.NewWriter(&editBody)
	bp, _ := ew.CreateFormFile("book", "test.epub")
	_, _ = bp.Write(book)
	_ = ew.WriteField("title", "Edited")
	_ = ew.WriteField("author", "Author")
	_ = ew.WriteField("description", "Description")
	_ = ew.WriteField("language", "en")
	_ = ew.WriteField("publisher", "Publisher")
	var cover bytes.Buffer
	coverImage := image.NewRGBA(image.Rect(0, 0, 1, 1))
	coverImage.Set(0, 0, color.White)
	if err := png.Encode(&cover, coverImage); err != nil {
		t.Fatal(err)
	}
	coverHeader := make(textproto.MIMEHeader)
	coverHeader.Set("Content-Disposition", `form-data; name="cover"; filename="cover.png"`)
	coverHeader.Set("Content-Type", "image/png")
	cp, _ := ew.CreatePart(coverHeader)
	_, _ = cp.Write(cover.Bytes())
	_ = ew.Close()
	edit := httptest.NewRequest(http.MethodPost, "/api/epubmetadata/edit", &editBody)
	edit.Header.Set("Content-Type", ew.FormDataContentType())
	er := httptest.NewRecorder()
	router.ServeHTTP(er, edit)
	if er.Code != http.StatusOK || !strings.HasPrefix(er.Header().Get("Content-Type"), "application/epub+zip") {
		t.Fatalf("edit status %d, headers %v: %s", er.Code, er.Header(), er.Body.String())
	}
}
