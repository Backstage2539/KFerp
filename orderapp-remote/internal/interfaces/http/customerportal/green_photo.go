package customerportal

import (
	"context"
	app "orderapp/internal/application/greenbatch"
)

const greenPhotoLimit = app.PhotoLimit

func compactGreenPhoto(ctx context.Context, data []byte) (string, []byte, error) {
	return app.CompactPhoto(ctx, data)
}
