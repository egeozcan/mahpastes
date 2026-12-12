package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"

	coreapp "go-clipboard/internal/app"
)

func imageChoices(src pasteSource) (pasteFormats, error) {
	cfg, err := coreapp.PasteImageConfig(src.data)
	if err != nil {
		return nil, err
	}
	dims := fmt.Sprintf("Source %d × %d", cfg.Width, cfg.Height)
	list := pasteFormats{{PasteOption{"original", "Original image", dims + " · standard clipboard image"}, func() (pasteSource, error) { return src, nil }}}
	for _, edge := range []int{512, 1280} {
		list = append(list, pasteChoice{PasteOption{fmt.Sprintf("fit-%d", edge), fmt.Sprintf("Resize to fit %d px", edge), dims + " · PNG, keep proportions, never enlarge"}, func() (pasteSource, error) {
			img, err := coreapp.DecodePasteImage(src.data, edge)
			if err != nil {
				return pasteSource{}, err
			}
			var buf bytes.Buffer
			err = png.Encode(&buf, img)
			return pasteSource{"image/png", buf.Bytes()}, err
		}})
	}
	detail := "White background · JPEG pixels via PNG"
	if nativeImageFlavorWriter != nil {
		detail = "White background · JPEG plus PNG fallback"
	}
	list = append(list, pasteChoice{PasteOption{"jpeg", "JPEG", detail}, func() (pasteSource, error) {
		img, err := coreapp.DecodePasteImage(src.data, 0)
		if err != nil {
			return pasteSource{}, err
		}
		if !opaqueImage(img) {
			flat := image.NewRGBA(img.Bounds())
			draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
			draw.Draw(flat, flat.Bounds(), img, img.Bounds().Min, draw.Over)
			img = flat
		}
		var buf bytes.Buffer
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90})
		return pasteSource{"image/jpeg", buf.Bytes()}, err
	}})
	list.text("base64", "Base64", "Original bytes as text without a data URL prefix", func() string { return base64.StdEncoding.EncodeToString(src.data) })
	return list, nil
}

func opaqueImage(img image.Image) bool {
	o, ok := img.(interface{ Opaque() bool })
	return ok && o.Opaque()
}
