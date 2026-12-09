package service

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"sort"
)

const (
	maxGIFFrames          = 15
	maxGIFUploadBytes     = 150 << 20
	maxGIFTotalPixels     = 195_000_000
	maxGIFSourcePixels    = 13_000_000
	maxGIFAnimationPixels = 195_000_000
	maxGIFSourceDimension = 4100
	maxGIFCanvasDimension = 4100
	maxGIFPaletteColors   = 256
	maxGIFLoopCount       = 65_536
	minGIFDelaySeconds    = 0.1
	maxGIFDelaySeconds    = 10.0
)

var ErrGIFUploadTooLarge = errors.New("combined image size exceeds 150 MiB")
var ErrGIFEncodingFailed = errors.New("GIF encoding failed")

type gifSource struct {
	reader       io.ReadSeeker
	config       image.Config
	sourceWidth  int
	sourceHeight int
	orientation  int
}

type GIFOptions struct {
	DelaySeconds          float64
	Background            color.RGBA
	TransparentBackground bool
	LoopCount             int // Total plays: 0 means forever.
}

// GenerateAnimatedGIF creates an animated GIF from JPEG or PNG images.
func GenerateAnimatedGIF(images []io.ReadSeeker, options GIFOptions) ([]byte, error) {
	if len(images) < 2 {
		return nil, errors.New("at least two images are required")
	}
	if len(images) > maxGIFFrames {
		return nil, fmt.Errorf("no more than %d images are allowed", maxGIFFrames)
	}
	if math.IsNaN(options.DelaySeconds) || math.IsInf(options.DelaySeconds, 0) ||
		options.DelaySeconds < minGIFDelaySeconds || options.DelaySeconds > maxGIFDelaySeconds {
		return nil, fmt.Errorf("display duration must be between %.1f and %.0f seconds", minGIFDelaySeconds, maxGIFDelaySeconds)
	}
	if options.LoopCount < 0 || options.LoopCount > maxGIFLoopCount {
		return nil, fmt.Errorf("play count must be between 0 and %d (0 means infinite)", maxGIFLoopCount)
	}
	if options.TransparentBackground {
		options.Background = color.RGBA{}
	} else if options.Background.A == 0 {
		options.Background = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	} else if options.Background.A != 255 {
		return nil, errors.New("background color must be opaque")
	}

	sources, err := inspectGIFSources(images)
	if err != nil {
		return nil, err
	}

	canvasWidth, canvasHeight := 0, 0
	for _, source := range sources {
		canvasWidth = max(canvasWidth, source.config.Width)
		canvasHeight = max(canvasHeight, source.config.Height)
	}
	canvasWidth, canvasHeight = limitGIFCanvas(canvasWidth, canvasHeight, len(sources))

	frames := make([]*image.Paletted, len(sources))
	delays := make([]int, len(sources))
	delay := int(math.Round(options.DelaySeconds * 100))
	canvas := image.Rect(0, 0, canvasWidth, canvasHeight)
	for i, source := range sources {
		if _, err := source.reader.Seek(0, io.SeekStart); err != nil {
			return nil, fmt.Errorf("failed to read image %d", i+1)
		}
		decoded, format, err := image.Decode(source.reader)
		if err != nil || (format != "jpeg" && format != "png") {
			return nil, fmt.Errorf("image %d could not be decoded", i+1)
		}
		if decoded.Bounds().Dx() != source.sourceWidth || decoded.Bounds().Dy() != source.sourceHeight {
			return nil, fmt.Errorf("image %d has inconsistent dimensions", i+1)
		}
		decoded = orientGIFImage(decoded, source.orientation)

		framePalette := makeGIFPalette(decoded, options.Background)
		frame := image.NewPaletted(canvas, framePalette)
		drawGIFFrame(frame, decoded, makeGIFPaletteLookup(framePalette), options.Background)
		frames[i] = frame
		delays[i] = delay
	}

	var disposal []byte
	if options.TransparentBackground {
		disposal = make([]byte, len(frames))
		for i := range disposal {
			disposal[i] = gif.DisposalBackground
		}
	}

	var output bytes.Buffer
	animation := &gif.GIF{
		Image:    frames,
		Delay:    delays,
		Disposal: disposal,
		Config: image.Config{
			ColorModel: frames[0].Palette,
			Width:      canvasWidth,
			Height:     canvasHeight,
		},
		LoopCount:       gifRepeatCount(options.LoopCount),
		BackgroundIndex: 0,
	}
	if err := gif.EncodeAll(&output, animation); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGIFEncodingFailed, err)
	}
	return output.Bytes(), nil
}

func gifRepeatCount(totalPlays int) int {
	if totalPlays == 0 {
		return 0
	}
	if totalPlays == 1 {
		return -1
	}
	return totalPlays - 1
}

func inspectGIFSources(images []io.ReadSeeker) ([]gifSource, error) {
	sources := make([]gifSource, 0, len(images))
	var totalBytes int64
	var totalPixels int64
	for i, reader := range images {
		if reader == nil {
			return nil, fmt.Errorf("image %d is missing", i+1)
		}
		size, err := reader.Seek(0, io.SeekEnd)
		if err != nil || size < 0 {
			return nil, fmt.Errorf("failed to inspect image %d", i+1)
		}
		if size > int64(maxGIFUploadBytes)-totalBytes {
			return nil, ErrGIFUploadTooLarge
		}
		totalBytes += size
		if _, err := reader.Seek(0, io.SeekStart); err != nil {
			return nil, fmt.Errorf("failed to inspect image %d", i+1)
		}
		config, format, err := image.DecodeConfig(reader)
		if err != nil || (format != "jpeg" && format != "png") {
			return nil, fmt.Errorf("image %d must be a valid JPEG or PNG", i+1)
		}
		orientation := 1
		if format == "jpeg" {
			orientation, err = jpegExifOrientation(reader)
			if err != nil {
				return nil, fmt.Errorf("failed to inspect image %d", i+1)
			}
		}
		sourceWidth, sourceHeight := config.Width, config.Height
		if orientation >= 5 && orientation <= 8 {
			config.Width, config.Height = config.Height, config.Width
		}
		if config.Width < 1 || config.Height < 1 ||
			config.Width > maxGIFSourceDimension || config.Height > maxGIFSourceDimension {
			return nil, fmt.Errorf("image %d dimensions exceed the 4100-pixel side limit", i+1)
		}
		pixels := int64(config.Width) * int64(config.Height)
		if pixels > maxGIFSourcePixels {
			return nil, fmt.Errorf("image %d exceeds the 13-megapixel limit", i+1)
		}
		if pixels > maxGIFTotalPixels-totalPixels {
			return nil, errors.New("combined images exceed the 195-megapixel processing limit")
		}
		totalPixels += pixels
		if _, err := reader.Seek(0, io.SeekStart); err != nil {
			return nil, fmt.Errorf("failed to inspect image %d", i+1)
		}
		sources = append(sources, gifSource{
			reader:       reader,
			config:       config,
			sourceWidth:  sourceWidth,
			sourceHeight: sourceHeight,
			orientation:  orientation,
		})
	}
	return sources, nil
}

func jpegExifOrientation(reader io.ReadSeeker) (int, error) {
	if _, err := reader.Seek(0, io.SeekStart); err != nil {
		return 1, err
	}
	var signature [2]byte
	if _, err := io.ReadFull(reader, signature[:]); err != nil ||
		signature != [2]byte{0xff, 0xd8} {
		return 1, nil
	}

	for {
		marker, ok, err := nextJPEGMarker(reader)
		if err != nil {
			return 1, err
		}
		if !ok || marker == 0xda || marker == 0xd9 {
			return 1, nil
		}
		if marker == 0xd8 || marker == 0x01 || (marker >= 0xd0 && marker <= 0xd7) {
			continue
		}

		var lengthBytes [2]byte
		if _, err := io.ReadFull(reader, lengthBytes[:]); err != nil {
			return 1, nil
		}
		segmentLength := int(lengthBytes[0])<<8 | int(lengthBytes[1])
		if segmentLength < 2 {
			return 1, nil
		}
		payloadLength := segmentLength - 2
		if marker != 0xe1 {
			if _, err := reader.Seek(int64(payloadLength), io.SeekCurrent); err != nil {
				return 1, err
			}
			continue
		}

		payload := make([]byte, payloadLength)
		if _, err := io.ReadFull(reader, payload); err != nil {
			return 1, nil
		}
		if orientation, found := parseEXIFOrientation(payload); found {
			return orientation, nil
		}
	}
}

func nextJPEGMarker(reader io.Reader) (byte, bool, error) {
	for {
		var value [1]byte
		if _, err := io.ReadFull(reader, value[:]); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				return 0, false, nil
			}
			return 0, false, err
		}
		if value[0] != 0xff {
			continue
		}
		for {
			if _, err := io.ReadFull(reader, value[:]); err != nil {
				if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
					return 0, false, nil
				}
				return 0, false, err
			}
			if value[0] == 0xff {
				continue
			}
			if value[0] != 0x00 {
				return value[0], true, nil
			}
			break
		}
	}
}

func parseEXIFOrientation(payload []byte) (int, bool) {
	if len(payload) < 14 || !bytes.Equal(payload[:6], []byte("Exif\x00\x00")) {
		return 1, false
	}
	tiff := payload[6:]
	littleEndian := bytes.Equal(tiff[:2], []byte{'I', 'I'})
	if !littleEndian && !bytes.Equal(tiff[:2], []byte{'M', 'M'}) {
		return 1, false
	}
	readUint16 := func(offset int) (uint16, bool) {
		if offset < 0 || offset > len(tiff)-2 {
			return 0, false
		}
		if littleEndian {
			return uint16(tiff[offset]) | uint16(tiff[offset+1])<<8, true
		}
		return uint16(tiff[offset])<<8 | uint16(tiff[offset+1]), true
	}
	readUint32 := func(offset int) (uint32, bool) {
		if offset < 0 || offset > len(tiff)-4 {
			return 0, false
		}
		if littleEndian {
			return uint32(tiff[offset]) | uint32(tiff[offset+1])<<8 |
				uint32(tiff[offset+2])<<16 | uint32(tiff[offset+3])<<24, true
		}
		return uint32(tiff[offset])<<24 | uint32(tiff[offset+1])<<16 |
			uint32(tiff[offset+2])<<8 | uint32(tiff[offset+3]), true
	}

	magic, ok := readUint16(2)
	if !ok || magic != 42 {
		return 1, false
	}
	ifdOffset, ok := readUint32(4)
	if !ok || uint64(ifdOffset)+2 > uint64(len(tiff)) {
		return 1, false
	}
	ifdOffsetInt := int(ifdOffset)
	entryCount, ok := readUint16(ifdOffsetInt)
	if !ok || uint64(ifdOffset)+2+uint64(entryCount)*12 > uint64(len(tiff)) {
		return 1, false
	}
	for i := 0; i < int(entryCount); i++ {
		entryOffset := ifdOffsetInt + 2 + i*12
		tag, _ := readUint16(entryOffset)
		if tag != 0x0112 {
			continue
		}
		valueType, _ := readUint16(entryOffset + 2)
		valueCount, _ := readUint32(entryOffset + 4)
		if valueType != 3 || valueCount == 0 {
			return 1, false
		}
		orientation, ok := readUint16(entryOffset + 8)
		if ok && orientation >= 1 && orientation <= 8 {
			return int(orientation), true
		}
		return 1, false
	}
	return 1, false
}

type orientedGIFImage struct {
	source      image.Image
	orientation int
}

func orientGIFImage(source image.Image, orientation int) image.Image {
	if orientation < 2 || orientation > 8 {
		return source
	}
	return orientedGIFImage{source: source, orientation: orientation}
}

func (img orientedGIFImage) Bounds() image.Rectangle {
	bounds := img.source.Bounds()
	if img.orientation >= 5 {
		return image.Rect(0, 0, bounds.Dy(), bounds.Dx())
	}
	return image.Rect(0, 0, bounds.Dx(), bounds.Dy())
}

func (img orientedGIFImage) ColorModel() color.Model {
	return img.source.ColorModel()
}

func (img orientedGIFImage) At(x, y int) color.Color {
	bounds := img.source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	var sourceX, sourceY int
	switch img.orientation {
	case 2:
		sourceX, sourceY = width-1-x, y
	case 3:
		sourceX, sourceY = width-1-x, height-1-y
	case 4:
		sourceX, sourceY = x, height-1-y
	case 5:
		sourceX, sourceY = y, x
	case 6:
		sourceX, sourceY = y, height-1-x
	case 7:
		sourceX, sourceY = width-1-y, height-1-x
	case 8:
		sourceX, sourceY = width-1-y, x
	default:
		sourceX, sourceY = x, y
	}
	return img.source.At(bounds.Min.X+sourceX, bounds.Min.Y+sourceY)
}

func limitGIFCanvas(width, height, frameCount int) (int, int) {
	scale := 1.0
	if width > maxGIFCanvasDimension || height > maxGIFCanvasDimension {
		scale = math.Min(
			float64(maxGIFCanvasDimension)/float64(width),
			float64(maxGIFCanvasDimension)/float64(height),
		)
	}

	totalPixels := int64(width) * int64(height) * int64(frameCount)
	if totalPixels > maxGIFAnimationPixels {
		pixelScale := math.Sqrt(float64(maxGIFAnimationPixels) / float64(totalPixels))
		scale = math.Min(scale, pixelScale)
	}

	if scale < 1 {
		width = max(1, int(math.Floor(float64(width)*scale)))
		height = max(1, int(math.Floor(float64(height)*scale)))
	}
	for int64(width)*int64(height)*int64(frameCount) > maxGIFAnimationPixels {
		if width >= height && width > 1 {
			width--
		} else if height > 1 {
			height--
		} else {
			break
		}
	}
	return width, height
}

func makeGIFPalette(source image.Image, background color.RGBA) color.Palette {
	const histogramSize = 1 << 15
	counts := make([]uint32, histogramSize)
	redSums := make([]uint64, histogramSize)
	greenSums := make([]uint64, histogramSize)
	blueSums := make([]uint64, histogramSize)

	bounds := source.Bounds()
	stepX := max(1, (bounds.Dx()+127)/128)
	stepY := max(1, (bounds.Dy()+127)/128)
	for y := bounds.Min.Y; y < bounds.Max.Y; y += stepY {
		for x := bounds.Min.X; x < bounds.Max.X; x += stepX {
			sampled := compositeGIFPixel(source, x, y, background)
			if sampled.A == 0 {
				continue
			}
			index := int(sampled.R>>3)<<10 | int(sampled.G>>3)<<5 | int(sampled.B>>3)
			counts[index]++
			redSums[index] += uint64(sampled.R)
			greenSums[index] += uint64(sampled.G)
			blueSums[index] += uint64(sampled.B)
		}
	}

	colors := make([]gifColorSample, 0, histogramSize)
	for index, count := range counts {
		if count == 0 {
			continue
		}
		colors = append(colors, gifColorSample{
			red:   uint8(redSums[index] / uint64(count)),
			green: uint8(greenSums[index] / uint64(count)),
			blue:  uint8(blueSums[index] / uint64(count)),
			count: count,
		})
	}
	if len(colors) == 0 {
		return color.Palette{background, color.RGBA{A: 255}}
	}

	boxes := []gifColorBox{{colors: colors}}
	for len(boxes) < maxGIFPaletteColors-1 {
		boxIndex := gifColorBoxToSplit(boxes)
		if boxIndex < 0 {
			break
		}
		left, right := splitGIFColorBox(boxes[boxIndex])
		boxes[boxIndex] = left
		boxes = append(boxes, right)
	}

	palette := make(color.Palette, 1, maxGIFPaletteColors)
	palette[0] = background
	for _, box := range boxes {
		palette = append(palette, averageGIFColor(box))
	}
	return palette
}

type gifColorSample struct {
	red, green, blue uint8
	count            uint32
}

type gifColorBox struct {
	colors []gifColorSample
}

func gifColorBoxToSplit(boxes []gifColorBox) int {
	bestIndex := -1
	bestScore := uint64(0)
	for i, box := range boxes {
		if len(box.colors) < 2 {
			continue
		}
		redMin, redMax := 255, 0
		greenMin, greenMax := 255, 0
		blueMin, blueMax := 255, 0
		var weight uint64
		for _, sample := range box.colors {
			redMin, redMax = min(redMin, int(sample.red)), max(redMax, int(sample.red))
			greenMin, greenMax = min(greenMin, int(sample.green)), max(greenMax, int(sample.green))
			blueMin, blueMax = min(blueMin, int(sample.blue)), max(blueMax, int(sample.blue))
			weight += uint64(sample.count)
		}
		rangeMax := max(redMax-redMin, greenMax-greenMin, blueMax-blueMin)
		score := uint64(rangeMax) * weight
		if score > bestScore {
			bestIndex, bestScore = i, score
		}
	}
	return bestIndex
}

func splitGIFColorBox(box gifColorBox) (gifColorBox, gifColorBox) {
	redMin, redMax := 255, 0
	greenMin, greenMax := 255, 0
	blueMin, blueMax := 255, 0
	var weight uint64
	for _, sample := range box.colors {
		redMin, redMax = min(redMin, int(sample.red)), max(redMax, int(sample.red))
		greenMin, greenMax = min(greenMin, int(sample.green)), max(greenMax, int(sample.green))
		blueMin, blueMax = min(blueMin, int(sample.blue)), max(blueMax, int(sample.blue))
		weight += uint64(sample.count)
	}
	ranges := [3]int{redMax - redMin, greenMax - greenMin, blueMax - blueMin}
	channel := 0
	if ranges[1] > ranges[channel] {
		channel = 1
	}
	if ranges[2] > ranges[channel] {
		channel = 2
	}
	sort.Slice(box.colors, func(i, j int) bool {
		return gifColorChannel(box.colors[i], channel) < gifColorChannel(box.colors[j], channel)
	})
	var cumulative uint64
	splitAt := 1
	for i, sample := range box.colors[:len(box.colors)-1] {
		cumulative += uint64(sample.count)
		splitAt = i + 1
		if cumulative*2 >= weight {
			break
		}
	}
	return gifColorBox{colors: box.colors[:splitAt]}, gifColorBox{colors: box.colors[splitAt:]}
}

func gifColorChannel(sample gifColorSample, channel int) uint8 {
	switch channel {
	case 0:
		return sample.red
	case 1:
		return sample.green
	default:
		return sample.blue
	}
}

func averageGIFColor(box gifColorBox) color.Color {
	var red, green, blue, weight uint64
	for _, sample := range box.colors {
		count := uint64(sample.count)
		red += uint64(sample.red) * count
		green += uint64(sample.green) * count
		blue += uint64(sample.blue) * count
		weight += count
	}
	return color.RGBA{
		R: uint8(red / weight),
		G: uint8(green / weight),
		B: uint8(blue / weight),
		A: 255,
	}
}

func makeGIFPaletteLookup(colors color.Palette) []uint8 {
	lookup := make([]uint8, 1<<15)
	firstColor := 0
	if _, _, _, alpha := colors[0].RGBA(); alpha == 0 {
		firstColor = 1
	}
	for red := 0; red < 32; red++ {
		for green := 0; green < 32; green++ {
			for blue := 0; blue < 32; blue++ {
				r, g, b := uint32(red*8+4), uint32(green*8+4), uint32(blue*8+4)
				bestIndex := firstColor
				bestDistance := uint64(^uint64(0))
				for i := firstColor; i < len(colors); i++ {
					candidate := colors[i]
					cr, cg, cb, _ := candidate.RGBA()
					dr := int64(r) - int64(cr>>8)
					dg := int64(g) - int64(cg>>8)
					db := int64(b) - int64(cb>>8)
					distance := uint64(dr*dr + dg*dg + db*db)
					if distance < bestDistance {
						bestIndex, bestDistance = i, distance
					}
				}
				index := red<<10 | green<<5 | blue
				lookup[index] = uint8(bestIndex)
			}
		}
	}
	return lookup
}

func compositeGIFPixel(source image.Image, x, y int, background color.RGBA) color.RGBA {
	red, green, blue, alpha := source.At(x, y).RGBA()
	if background.A == 0 {
		return unpremultiplyGIFColor(red, green, blue, alpha)
	}
	remainingAlpha := uint64(0xffff - alpha)
	composite := func(foreground uint32, background uint8) uint8 {
		background16 := uint64(background) * 257
		value := uint64(foreground) + (background16*remainingAlpha+0x7fff)/0xffff
		return uint8(min(uint64(0xffff), value) >> 8)
	}
	return color.RGBA{
		R: composite(red, background.R),
		G: composite(green, background.G),
		B: composite(blue, background.B),
		A: 255,
	}
}

func drawGIFFrame(destination *image.Paletted, source image.Image, lookup []uint8, background color.RGBA) {
	sourceBounds := source.Bounds()
	scale := math.Min(
		float64(destination.Bounds().Dx())/float64(sourceBounds.Dx()),
		float64(destination.Bounds().Dy())/float64(sourceBounds.Dy()),
	)
	width := max(1, int(math.Round(float64(sourceBounds.Dx())*scale)))
	height := max(1, int(math.Round(float64(sourceBounds.Dy())*scale)))
	offsetX := (destination.Bounds().Dx() - width) / 2
	offsetY := (destination.Bounds().Dy() - height) / 2
	currentRed := make([]int32, width+2)
	currentGreen := make([]int32, width+2)
	currentBlue := make([]int32, width+2)
	nextRed := make([]int32, width+2)
	nextGreen := make([]int32, width+2)
	nextBlue := make([]int32, width+2)

	for y := 0; y < height; y++ {
		sourceY := float64(sourceBounds.Min.Y) +
			(float64(y)+0.5)*float64(sourceBounds.Dy())/float64(height) - 0.5
		for x := 0; x < width; x++ {
			sourceX := float64(sourceBounds.Min.X) +
				(float64(x)+0.5)*float64(sourceBounds.Dx())/float64(width) - 0.5
			sampled := sampleBilinear(source, sourceX, sourceY)
			composited := compositeGIFSample(sampled, background)
			if composited.A == 0 {
				destination.SetColorIndex(offsetX+x, offsetY+y, 0)
				continue
			}
			red := int32(composited.R)
			green := int32(composited.G)
			blue := int32(composited.B)
			errorIndex := x + 1
			adjustedRed := clampGIFColor(red + currentRed[errorIndex]/16)
			adjustedGreen := clampGIFColor(green + currentGreen[errorIndex]/16)
			adjustedBlue := clampGIFColor(blue + currentBlue[errorIndex]/16)
			index := lookup[int(adjustedRed>>3)<<10|int(adjustedGreen>>3)<<5|int(adjustedBlue>>3)]
			destination.SetColorIndex(offsetX+x, offsetY+y, index)
			quantizedRed, quantizedGreen, quantizedBlue, _ := destination.Palette[index].RGBA()
			redError := int32(adjustedRed) - int32(quantizedRed>>8)
			greenError := int32(adjustedGreen) - int32(quantizedGreen>>8)
			blueError := int32(adjustedBlue) - int32(quantizedBlue>>8)
			currentRed[errorIndex+1] += redError * 7
			currentGreen[errorIndex+1] += greenError * 7
			currentBlue[errorIndex+1] += blueError * 7
			nextRed[errorIndex-1] += redError * 3
			nextGreen[errorIndex-1] += greenError * 3
			nextBlue[errorIndex-1] += blueError * 3
			nextRed[errorIndex] += redError * 5
			nextGreen[errorIndex] += greenError * 5
			nextBlue[errorIndex] += blueError * 5
			nextRed[errorIndex+1] += redError
			nextGreen[errorIndex+1] += greenError
			nextBlue[errorIndex+1] += blueError
		}
		currentRed, nextRed = nextRed, currentRed
		currentGreen, nextGreen = nextGreen, currentGreen
		currentBlue, nextBlue = nextBlue, currentBlue
		clear(nextRed)
		clear(nextGreen)
		clear(nextBlue)
	}
}

func compositeGIFSample(sampled color.RGBA64, background color.RGBA) color.RGBA {
	alpha := uint32(sampled.A)
	if background.A == 0 {
		return unpremultiplyGIFColor(uint32(sampled.R), uint32(sampled.G), uint32(sampled.B), alpha)
	}
	remainingAlpha := uint64(0xffff - alpha)
	composite := func(foreground uint16, background uint8) uint8 {
		background16 := uint64(background) * 257
		value := uint64(foreground) + (background16*remainingAlpha+0x7fff)/0xffff
		return uint8(min(uint64(0xffff), value) >> 8)
	}
	return color.RGBA{
		R: composite(sampled.R, background.R),
		G: composite(sampled.G, background.G),
		B: composite(sampled.B, background.B),
		A: 255,
	}
}

func unpremultiplyGIFColor(red, green, blue, alpha uint32) color.RGBA {
	if alpha < 0x8000 {
		return color.RGBA{}
	}
	unpremultiply := func(channel uint32) uint8 {
		value := (uint64(channel)*0xffff + uint64(alpha)/2) / uint64(alpha)
		return uint8(min(uint64(0xffff), value) >> 8)
	}
	return color.RGBA{
		R: unpremultiply(red),
		G: unpremultiply(green),
		B: unpremultiply(blue),
		A: 255,
	}
}

func clampGIFColor(value int32) uint8 {
	return uint8(max(0, min(255, int(value))))
}

func sampleBilinear(source image.Image, x, y float64) color.RGBA64 {
	bounds := source.Bounds()
	x0, y0 := int(math.Floor(x)), int(math.Floor(y))
	tx, ty := x-float64(x0), y-float64(y0)
	if x0 < bounds.Min.X {
		x0, tx = bounds.Min.X, 0
	}
	if y0 < bounds.Min.Y {
		y0, ty = bounds.Min.Y, 0
	}
	x1, y1 := min(x0+1, bounds.Max.X-1), min(y0+1, bounds.Max.Y-1)
	if x0 >= bounds.Max.X-1 {
		x0, x1, tx = bounds.Max.X-1, bounds.Max.X-1, 0
	}
	if y0 >= bounds.Max.Y-1 {
		y0, y1, ty = bounds.Max.Y-1, bounds.Max.Y-1, 0
	}

	r00, g00, b00, a00 := source.At(x0, y0).RGBA()
	r10, g10, b10, a10 := source.At(x1, y0).RGBA()
	r01, g01, b01, a01 := source.At(x0, y1).RGBA()
	r11, g11, b11, a11 := source.At(x1, y1).RGBA()
	return color.RGBA64{
		R: uint16(bilinearChannel(r00, r10, r01, r11, tx, ty)),
		G: uint16(bilinearChannel(g00, g10, g01, g11, tx, ty)),
		B: uint16(bilinearChannel(b00, b10, b01, b11, tx, ty)),
		A: uint16(bilinearChannel(a00, a10, a01, a11, tx, ty)),
	}
}

func bilinearChannel(topLeft, topRight, bottomLeft, bottomRight uint32, x, y float64) uint32 {
	top := float64(topLeft)*(1-x) + float64(topRight)*x
	bottom := float64(bottomLeft)*(1-x) + float64(bottomRight)*x
	return uint32(math.Round(top*(1-y) + bottom*y))
}
