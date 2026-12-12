package app

import (
	"bytes"
	"context"
	"errors"
	"image"

	"go-clipboard/internal/imagemeta"
)

// CheckQuickPaste rechecks visibility and revision after a slow conversion.
func (a *App) CheckQuickPaste(ctx context.Context, clip QuickPasteClip) error {
	return clip.read(ctx, a.db, nil, 0)
}

// PasteImageConfig applies the same decode budget as Quick Paste and thumbnails.
func PasteImageConfig(data []byte) (image.Config, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil && format == "png" {
		cfg.ColorModel = pngDecodedModel(cfg.ColorModel, data)
	}
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || !withinDecodeBudget(cfg) {
		return image.Config{}, errors.New("Image cannot be decoded safely. Copy it as a file instead.")
	}
	return cfg, nil
}

// DecodePasteImage prepares a single upright frame for re-encoding.
// An edge of zero retains the full resolution.
func DecodePasteImage(data []byte, edge int) (image.Image, error) {
	if _, err := PasteImageConfig(data); err != nil {
		return nil, err
	}
	src, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if edge > 0 && max(src.Bounds().Dx(), src.Bounds().Dy()) > edge {
		src = scaleToFit(src, edge)
	}
	if format == "jpeg" {
		if o := imagemeta.Orientation(data); o > 1 {
			src = rotateEXIF(src, o)
		}
	}
	return src, nil
}
