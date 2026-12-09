package apis

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
)

func TestGIFGenerator_GeneratesDownload(t *testing.T) {
	first := image.NewRGBA(image.Rect(0, 0, 2, 1))
	second := image.NewRGBA(image.Rect(0, 0, 1, 2))
	first.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	first.SetRGBA(1, 0, color.RGBA{R: 255, A: 255})
	second.SetRGBA(0, 0, color.RGBA{B: 255, A: 255})
	second.SetRGBA(0, 1, color.RGBA{B: 255, A: 255})

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("delaySeconds", "0.25"); err != nil {
		t.Fatalf("write delay field: %v", err)
	}
	if err := writer.WriteField("backgroundColor", "#123456"); err != nil {
		t.Fatalf("write background color: %v", err)
	}
	if err := writer.WriteField("loopCount", "3"); err != nil {
		t.Fatalf("write loop count: %v", err)
	}
	writeGIFTestImage(t, writer, "first.png", first)
	writeGIFTestJPEG(t, writer, "second.jpg", second)
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/gifgenerator", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	setupTestAPI(RegisterGIFGenerator).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("POST returned status %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "image/gif") {
		t.Fatalf("Content-Type = %q, want image/gif", got)
	}
	if got := response.Header().Get("Content-Disposition"); got != `attachment; filename="animated.gif"` {
		t.Fatalf("Content-Disposition = %q, want GIF download", got)
	}
	animation, err := gif.DecodeAll(bytes.NewReader(response.Body.Bytes()))
	if err != nil {
		t.Fatalf("decode response GIF: %v", err)
	}
	if len(animation.Image) != 2 || animation.Config.Width != 2 || animation.Config.Height != 2 {
		t.Errorf("GIF has %d frames and canvas %dx%d, want 2 frames on a 2x2 canvas",
			len(animation.Image), animation.Config.Width, animation.Config.Height)
	}
	if len(animation.Delay) != 2 || animation.Delay[0] != 25 || animation.Delay[1] != 25 {
		t.Errorf("GIF delays = %v, want [25 25] centiseconds", animation.Delay)
	}
	if animation.LoopCount != 2 {
		t.Errorf("GIF loop count = %d, want 2 repeats for 3 total plays", animation.LoopCount)
	}
	if got := color.RGBAModel.Convert(animation.Image[0].At(0, 1)).(color.RGBA); got != (color.RGBA{R: 0x12, G: 0x34, B: 0x56, A: 0xff}) {
		t.Errorf("padded pixel color = %v, want #123456", got)
	}
}

func TestGIFGenerator_AcceptsTransparentBackground(t *testing.T) {
	first := image.NewRGBA(image.Rect(0, 0, 2, 1))
	first.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	second := image.NewRGBA(image.Rect(0, 0, 1, 2))
	second.SetRGBA(0, 0, color.RGBA{B: 255, A: 255})
	second.SetRGBA(0, 1, color.RGBA{B: 255, A: 255})

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("delaySeconds", "1"); err != nil {
		t.Fatalf("write delay field: %v", err)
	}
	if err := writer.WriteField("transparentBackground", "true"); err != nil {
		t.Fatalf("write transparent background field: %v", err)
	}
	writeGIFTestImage(t, writer, "first.png", first)
	writeGIFTestImage(t, writer, "second.png", second)
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/gifgenerator", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	setupTestAPI(RegisterGIFGenerator).ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("POST returned status %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	animation, err := gif.DecodeAll(bytes.NewReader(response.Body.Bytes()))
	if err != nil {
		t.Fatalf("decode response GIF: %v", err)
	}
	if got := color.RGBAModel.Convert(animation.Image[0].At(0, 1)).(color.RGBA).A; got != 0 {
		t.Errorf("padded pixel alpha = %d, want transparent", got)
	}
}

func TestGIFGenerator_AcceptsMaximumImages(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("delaySeconds", "1"); err != nil {
		t.Fatalf("write delay field: %v", err)
	}
	for range 15 {
		writeGIFTestImage(t, writer, "frame.png", image.NewRGBA(image.Rect(0, 0, 1, 1)))
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/gifgenerator", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	setupTestAPI(RegisterGIFGenerator).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("POST returned status %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	animation, err := gif.DecodeAll(bytes.NewReader(response.Body.Bytes()))
	if err != nil {
		t.Fatalf("decode response GIF: %v", err)
	}
	if len(animation.Image) != 15 {
		t.Errorf("GIF has %d frames, want 15", len(animation.Image))
	}
}

func TestGIFGenerator_RejectsInvalidImage(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("delaySeconds", "1"); err != nil {
		t.Fatalf("write delay field: %v", err)
	}
	writeGIFTestBytes(t, writer, "broken.png", []byte("not an image"))
	writeGIFTestImage(t, writer, "valid.png", image.NewRGBA(image.Rect(0, 0, 1, 1)))
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/gifgenerator", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	setupTestAPI(RegisterGIFGenerator).ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("POST returned status %d, want %d: %s", response.Code, http.StatusBadRequest, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "valid JPEG or PNG") {
		t.Errorf("response does not explain the invalid image: %s", response.Body.String())
	}
}

func TestParseGIFBackgroundColor(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    color.RGBA
		wantErr bool
	}{
		{name: "default white", value: "", want: color.RGBA{R: 255, G: 255, B: 255, A: 255}},
		{name: "custom color", value: "#123456", want: color.RGBA{R: 0x12, G: 0x34, B: 0x56, A: 255}},
		{name: "invalid format", value: "123456", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseGIFBackgroundColor(test.value)
			if (err != nil) != test.wantErr {
				t.Fatalf("parseGIFBackgroundColor() error = %v, wantErr %v", err, test.wantErr)
			}
			if err == nil && got != test.want {
				t.Errorf("parseGIFBackgroundColor() = %#v, want %#v", got, test.want)
			}
		})
	}
}

func writeGIFTestImage(t *testing.T, writer *multipart.Writer, name string, img image.Image) {
	t.Helper()
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatalf("encode PNG fixture: %v", err)
	}
	writeGIFTestBytes(t, writer, name, encoded.Bytes())
}

func writeGIFTestJPEG(t *testing.T, writer *multipart.Writer, name string, img image.Image) {
	t.Helper()
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, img, nil); err != nil {
		t.Fatalf("encode JPEG fixture: %v", err)
	}
	writeGIFTestContent(t, writer, name, "image/jpeg", encoded.Bytes())
}

func writeGIFTestBytes(t *testing.T, writer *multipart.Writer, name string, data []byte) {
	t.Helper()
	writeGIFTestContent(t, writer, name, "image/png", data)
}

func writeGIFTestContent(t *testing.T, writer *multipart.Writer, name, contentType string, data []byte) {
	t.Helper()
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="images"; filename="`+name+`"`)
	header.Set("Content-Type", contentType)
	part, err := writer.CreatePart(header)
	if err != nil {
		t.Fatalf("create multipart image part: %v", err)
	}
	if _, err := io.Copy(part, bytes.NewReader(data)); err != nil {
		t.Fatalf("write multipart image part: %v", err)
	}
}
