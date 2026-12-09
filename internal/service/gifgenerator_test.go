package service

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"testing"
)

func TestGenerateAnimatedGIF_UsesAdaptivePalettesAndLoops(t *testing.T) {
	firstColor := color.RGBA{R: 123, G: 45, B: 210, A: 255}
	secondColor := color.RGBA{R: 19, G: 201, B: 87, A: 255}
	first := solidGIFTestImage(firstColor)
	second := solidGIFTestImage(secondColor)

	result, err := GenerateAnimatedGIF([]io.ReadSeeker{
		bytes.NewReader(encodeGIFTestPNG(t, first)),
		bytes.NewReader(encodeGIFTestPNG(t, second)),
	}, gifTestOptions(0.25))
	if err != nil {
		t.Fatalf("GenerateAnimatedGIF() error = %v", err)
	}
	animation, err := gif.DecodeAll(bytes.NewReader(result))
	if err != nil {
		t.Fatalf("decode generated GIF: %v", err)
	}
	if len(animation.Image) != 2 || animation.Config.Width != 8 || animation.Config.Height != 8 {
		t.Fatalf("GIF has %d frames and canvas %dx%d, want 2 frames on 8x8 canvas",
			len(animation.Image), animation.Config.Width, animation.Config.Height)
	}
	if animation.LoopCount != 0 {
		t.Errorf("loop count = %d, want 0 (infinite)", animation.LoopCount)
	}
	if animation.Delay[0] != 25 || animation.Delay[1] != 25 {
		t.Errorf("frame delays = %v, want [25 25] centiseconds", animation.Delay)
	}
	for i, want := range []color.RGBA{firstColor, secondColor} {
		got := color.RGBAModel.Convert(animation.Image[i].At(4, 4)).(color.RGBA)
		if got != want {
			t.Errorf("frame %d color = %v, want %v", i, got, want)
		}
	}
}

func TestDrawGIFFrameDiffusesPaletteError(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 256, 2))
	for y := 0; y < source.Bounds().Dy(); y++ {
		for x := 0; x < source.Bounds().Dx(); x++ {
			gray := uint8(x)
			source.SetRGBA(x, y, color.RGBA{R: gray, G: gray, B: gray, A: 255})
		}
	}

	background := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	colors := makeGIFPalette(source, background)
	lookup := makeGIFPaletteLookup(colors)
	frame := image.NewPaletted(source.Bounds(), colors)
	drawGIFFrame(frame, source, lookup, background)

	ditheredPixels := 0
	for y := 0; y < source.Bounds().Dy(); y++ {
		for x := 0; x < source.Bounds().Dx(); x++ {
			gray := uint8(x)
			nearestIndex := lookup[int(gray>>3)<<10|int(gray>>3)<<5|int(gray>>3)]
			if frame.ColorIndexAt(x, y) != nearestIndex {
				ditheredPixels++
			}
		}
	}
	if ditheredPixels == 0 {
		t.Fatal("gradient contains no error-diffused pixels")
	}
}

func TestGenerateAnimatedGIF_UsesBackgroundAndFixedPlayCount(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	source.SetNRGBA(1, 1, color.NRGBA{R: 255, A: 255})
	background := color.RGBA{R: 25, G: 90, B: 210, A: 255}
	pngData := encodeGIFTestPNG(t, source)

	result, err := GenerateAnimatedGIF([]io.ReadSeeker{
		bytes.NewReader(pngData),
		bytes.NewReader(pngData),
	}, GIFOptions{DelaySeconds: 1, Background: background, LoopCount: 3})
	if err != nil {
		t.Fatalf("GenerateAnimatedGIF() error = %v", err)
	}
	animation, err := gif.DecodeAll(bytes.NewReader(result))
	if err != nil {
		t.Fatalf("decode generated GIF: %v", err)
	}
	if animation.LoopCount != 2 {
		t.Errorf("GIF loop count = %d, want 2 repeats for 3 total plays", animation.LoopCount)
	}
	got := color.RGBAModel.Convert(animation.Image[0].At(0, 0)).(color.RGBA)
	if got != background {
		t.Errorf("transparent pixel background = %v, want %v", got, background)
	}
}

func TestGenerateAnimatedGIF_UsesTransparentBackground(t *testing.T) {
	first := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	first.SetNRGBA(1, 0, color.NRGBA{R: 255, A: 255})
	second := image.NewRGBA(image.Rect(0, 0, 1, 2))
	second.SetRGBA(0, 0, color.RGBA{B: 255, A: 255})
	second.SetRGBA(0, 1, color.RGBA{B: 255, A: 255})

	result, err := GenerateAnimatedGIF([]io.ReadSeeker{
		bytes.NewReader(encodeGIFTestPNG(t, first)),
		bytes.NewReader(encodeGIFTestPNG(t, second)),
	}, GIFOptions{
		DelaySeconds:          1,
		Background:            color.RGBA{R: 255, A: 255},
		TransparentBackground: true,
	})
	if err != nil {
		t.Fatalf("GenerateAnimatedGIF() error = %v", err)
	}
	animation, err := gif.DecodeAll(bytes.NewReader(result))
	if err != nil {
		t.Fatalf("decode generated GIF: %v", err)
	}
	if animation.Config.Width != 2 || animation.Config.Height != 2 {
		t.Fatalf("GIF canvas = %dx%d, want 2x2", animation.Config.Width, animation.Config.Height)
	}
	if got := color.RGBAModel.Convert(animation.Image[0].At(0, 1)).(color.RGBA).A; got != 0 {
		t.Errorf("first frame padded pixel alpha = %d, want transparent", got)
	}
	if got := color.RGBAModel.Convert(animation.Image[1].At(1, 0)).(color.RGBA).A; got != 0 {
		t.Errorf("second frame padded pixel alpha = %d, want transparent", got)
	}
	if got := color.RGBAModel.Convert(animation.Image[0].At(0, 0)).(color.RGBA).A; got != 0 {
		t.Errorf("transparent PNG pixel alpha = %d, want transparent", got)
	}
	if got := color.RGBAModel.Convert(animation.Image[0].At(1, 0)).(color.RGBA).A; got != 255 {
		t.Errorf("opaque PNG pixel alpha = %d, want 255", got)
	}
	if len(animation.Disposal) != 2 ||
		animation.Disposal[0] != gif.DisposalBackground ||
		animation.Disposal[1] != gif.DisposalBackground {
		t.Errorf("frame disposals = %v, want background disposal for each frame", animation.Disposal)
	}
}

func TestGIFRepeatCountUsesTotalPlays(t *testing.T) {
	tests := []struct {
		totalPlays int
		wantLoops  int
	}{
		{totalPlays: 0, wantLoops: 0},
		{totalPlays: 1, wantLoops: -1},
		{totalPlays: 3, wantLoops: 2},
	}
	for _, test := range tests {
		if got := gifRepeatCount(test.totalPlays); got != test.wantLoops {
			t.Errorf("gifRepeatCount(%d) = %d, want %d", test.totalPlays, got, test.wantLoops)
		}
	}
}

func TestGenerateAnimatedGIF_AcceptsJPEGFrames(t *testing.T) {
	first := image.NewRGBA(image.Rect(0, 0, 2, 1))
	second := image.NewRGBA(image.Rect(0, 0, 1, 2))
	first.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	first.SetRGBA(1, 0, color.RGBA{R: 255, A: 255})
	second.SetRGBA(0, 0, color.RGBA{B: 255, A: 255})
	second.SetRGBA(0, 1, color.RGBA{B: 255, A: 255})
	result, err := GenerateAnimatedGIF([]io.ReadSeeker{
		bytes.NewReader(encodeGIFTestJPEG(t, first)),
		bytes.NewReader(encodeGIFTestJPEG(t, second)),
	}, gifTestOptions(1))
	if err != nil {
		t.Fatalf("GenerateAnimatedGIF() error = %v", err)
	}
	animation, err := gif.DecodeAll(bytes.NewReader(result))
	if err != nil {
		t.Fatalf("decode generated GIF: %v", err)
	}
	if len(animation.Image) != 2 {
		t.Errorf("GIF has %d frames, want 2", len(animation.Image))
	}
}

func TestGenerateAnimatedGIF_AppliesJPEGExifOrientation(t *testing.T) {
	portrait := image.NewRGBA(image.Rect(0, 0, 4, 2))
	jpegData := withGIFTestJPEGOrientation(t, encodeGIFTestJPEG(t, portrait), 6)
	otherImage := encodeGIFTestPNG(t, image.NewRGBA(image.Rect(0, 0, 1, 1)))

	result, err := GenerateAnimatedGIF([]io.ReadSeeker{
		bytes.NewReader(jpegData),
		bytes.NewReader(otherImage),
	}, gifTestOptions(1))
	if err != nil {
		t.Fatalf("GenerateAnimatedGIF() error = %v", err)
	}
	animation, err := gif.DecodeAll(bytes.NewReader(result))
	if err != nil {
		t.Fatalf("decode generated GIF: %v", err)
	}
	if animation.Config.Width != 2 || animation.Config.Height != 4 {
		t.Errorf("GIF canvas = %dx%d, want 2x4 after EXIF rotation",
			animation.Config.Width, animation.Config.Height)
	}
}

func TestOrientGIFImageRotatesClockwise(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2, 3))
	colors := []color.RGBA{
		{R: 1, A: 255}, {R: 2, A: 255},
		{R: 3, A: 255}, {R: 4, A: 255},
		{R: 5, A: 255}, {R: 6, A: 255},
	}
	for i, pixel := range colors {
		source.SetRGBA(i%2, i/2, pixel)
	}

	rotated := orientGIFImage(source, 6)
	if got := rotated.Bounds().Size(); got != image.Pt(3, 2) {
		t.Fatalf("rotated dimensions = %v, want (3,2)", got)
	}
	want := [][]uint8{{5, 3, 1}, {6, 4, 2}}
	for y, row := range want {
		for x, red := range row {
			got := color.RGBAModel.Convert(rotated.At(x, y)).(color.RGBA)
			if got.R != red {
				t.Errorf("rotated pixel (%d,%d) red = %d, want %d", x, y, got.R, red)
			}
		}
	}
}

func TestGenerateAnimatedGIF_RejectsInvalidInputs(t *testing.T) {
	validPNG := encodeGIFTestPNG(t, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	tests := []struct {
		name   string
		images [][]byte
		delay  float64
	}{
		{name: "requires multiple images", images: [][]byte{validPNG}, delay: 1},
		{name: "rejects invalid delay", images: [][]byte{validPNG, validPNG}, delay: 0},
		{name: "rejects unsupported image format", images: [][]byte{[]byte("not an image"), validPNG}, delay: 1},
		{
			name: "rejects too many images",
			images: func() [][]byte {
				images := make([][]byte, maxGIFFrames+1)
				for i := range images {
					images[i] = validPNG
				}
				return images
			}(),
			delay: 1,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			readers := make([]io.ReadSeeker, len(test.images))
			for i, data := range test.images {
				readers[i] = bytes.NewReader(data)
			}
			if _, err := GenerateAnimatedGIF(readers, gifTestOptions(test.delay)); err == nil {
				t.Fatal("GenerateAnimatedGIF() error = nil, want an error")
			}
		})
	}
}

func TestInspectGIFSourcesAllowsFifteenTypical12MegapixelPhotos(t *testing.T) {
	const width, height = 4032, 3024
	jpegData := encodeGIFTestJPEG(t, image.NewGray(image.Rect(0, 0, width, height)))
	readers := make([]io.ReadSeeker, maxGIFFrames)
	for i := range readers {
		readers[i] = bytes.NewReader(jpegData)
	}

	sources, err := inspectGIFSources(readers)
	if err != nil {
		t.Fatalf("inspectGIFSources() error = %v", err)
	}
	if len(sources) != maxGIFFrames {
		t.Fatalf("got %d sources, want %d", len(sources), maxGIFFrames)
	}
	canvasWidth, canvasHeight := limitGIFCanvas(width, height, maxGIFFrames)
	if canvasWidth != width || canvasHeight != height {
		t.Errorf("canvas = %dx%d, want full-resolution %dx%d", canvasWidth, canvasHeight, width, height)
	}
}

func TestGenerateAnimatedGIF_RejectsOversizedDimensions(t *testing.T) {
	large := image.NewRGBA(image.Rect(0, 0, maxGIFSourceDimension+1, 1))
	largePNG := encodeGIFTestPNG(t, large)
	validPNG := encodeGIFTestPNG(t, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	_, err := GenerateAnimatedGIF([]io.ReadSeeker{
		bytes.NewReader(largePNG),
		bytes.NewReader(validPNG),
	}, gifTestOptions(1))
	if err == nil {
		t.Fatal("GenerateAnimatedGIF() error = nil, want a dimension error")
	}
}

func TestGenerateAnimatedGIF_RejectsOversizedUpload(t *testing.T) {
	validPNG := encodeGIFTestPNG(t, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	_, err := GenerateAnimatedGIF([]io.ReadSeeker{
		&sizeOnlyReadSeeker{size: int64(maxGIFUploadBytes) + 1},
		bytes.NewReader(validPNG),
	}, gifTestOptions(1))
	if !errors.Is(err, ErrGIFUploadTooLarge) {
		t.Fatalf("GenerateAnimatedGIF() error = %v, want %v", err, ErrGIFUploadTooLarge)
	}
}

func TestLimitGIFCanvasBoundsAnimationPixels(t *testing.T) {
	width, height := limitGIFCanvas(maxGIFCanvasDimension, maxGIFCanvasDimension, maxGIFFrames)
	if width > maxGIFCanvasDimension || height > maxGIFCanvasDimension {
		t.Errorf("canvas = %dx%d, exceeds per-side limit", width, height)
	}
	if totalPixels := int64(width) * int64(height) * maxGIFFrames; totalPixels > maxGIFAnimationPixels {
		t.Errorf("animation has %d pixels, exceeds limit %d", totalPixels, maxGIFAnimationPixels)
	}
}

type sizeOnlyReadSeeker struct {
	size int64
}

func (reader *sizeOnlyReadSeeker) Read([]byte) (int, error) {
	return 0, io.EOF
}

func (reader *sizeOnlyReadSeeker) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekEnd:
		return reader.size + offset, nil
	case io.SeekStart:
		return offset, nil
	default:
		return 0, errors.New("unsupported seek mode")
	}
}

func solidGIFTestImage(pixel color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			img.SetRGBA(x, y, pixel)
		}
	}
	return img
}

func gifTestOptions(delay float64) GIFOptions {
	return GIFOptions{
		DelaySeconds: delay,
		Background:   color.RGBA{R: 255, G: 255, B: 255, A: 255},
	}
}

func encodeGIFTestPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var output bytes.Buffer
	if err := png.Encode(&output, img); err != nil {
		t.Fatalf("encode PNG fixture: %v", err)
	}
	return output.Bytes()
}

func encodeGIFTestJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var output bytes.Buffer
	if err := jpeg.Encode(&output, img, nil); err != nil {
		t.Fatalf("encode JPEG fixture: %v", err)
	}
	return output.Bytes()
}

func withGIFTestJPEGOrientation(t *testing.T, jpegData []byte, orientation byte) []byte {
	t.Helper()
	exifPayload := []byte{
		'E', 'x', 'i', 'f', 0, 0,
		'I', 'I', 42, 0, 8, 0, 0, 0,
		1, 0, 0x12, 0x01, 3, 0, 1, 0, 0, 0,
		orientation, 0, 0, 0,
		0, 0, 0, 0,
	}
	segmentLength := len(exifPayload) + 2
	if len(jpegData) < 2 || jpegData[0] != 0xff || jpegData[1] != 0xd8 {
		t.Fatal("JPEG fixture is missing the SOI marker")
	}
	result := make([]byte, 0, len(jpegData)+len(exifPayload)+4)
	result = append(result, jpegData[:2]...)
	result = append(result, 0xff, 0xe1, byte(segmentLength>>8), byte(segmentLength))
	result = append(result, exifPayload...)
	result = append(result, jpegData[2:]...)
	return result
}
