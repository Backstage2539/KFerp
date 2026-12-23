package customerportal

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"

	"github.com/disintegration/imaging"
	"golang.org/x/image/draw"
	app "orderapp/internal/application/greenbatch"
)

// Use decimal KB so every mobile payload is strictly below 300 KB.
const greenPhotoLimit = 300_000

// Decoding a phone photograph can temporarily require several times its file size.
var greenPhotoDecoder = make(chan struct{}, 1)

func compactGreenPhoto(ctx context.Context, data []byte) (string, []byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 50_000_000 {
		return "", nil, fmt.Errorf("%w：请选择有效的 JPG 或 PNG 照片", app.ErrInvalid)
	}
	if len(data) < greenPhotoLimit {
		return "image/" + format, data, nil
	}
	select {
	case greenPhotoDecoder <- struct{}{}:
		defer func() { <-greenPhotoDecoder }()
	case <-ctx.Done():
		return "", nil, ctx.Err()
	}
	original, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return "", nil, fmt.Errorf("%w：照片读取失败", app.ErrInvalid)
	}
	bounds := original.Bounds()
	longest := max(bounds.Dx(), bounds.Dy())
	for edge := min(longest, 1920); ; edge = max(1, edge*3/4) {
		if err := ctx.Err(); err != nil {
			return "", nil, err
		}
		size := image.Rect(0, 0, max(1, bounds.Dx()*edge/longest), max(1, bounds.Dy()*edge/longest))
		frame := image.NewRGBA(size)
		draw.Draw(frame, size, image.White, image.Point{}, draw.Src)
		draw.ApproxBiLinear.Scale(frame, size, original, bounds, draw.Over, nil)
		for _, quality := range []int{84, 68} {
			var buf bytes.Buffer
			if err := jpeg.Encode(&buf, frame, &jpeg.Options{Quality: quality}); err != nil {
				return "", nil, err
			}
			if buf.Len() < greenPhotoLimit {
				return "image/jpeg", buf.Bytes(), nil
			}
		}
	}
}
