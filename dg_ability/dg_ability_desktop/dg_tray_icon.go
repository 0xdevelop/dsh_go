//go:build windows || (linux && desktop)

package dg_ability_desktop

import (
	"bytes"
	"image"
	"image/png"
)

func dgStatusIcon(pngBytes []byte, size int) *image.NRGBA {
	if len(pngBytes) == 0 || size < 1 {
		return nil
	}
	source, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil
	}
	bounds := source.Bounds()
	if bounds.Dx() < 1 || bounds.Dy() < 1 {
		return nil
	}
	destination := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		sourceY := bounds.Min.Y + y*bounds.Dy()/size
		for x := 0; x < size; x++ {
			destination.Set(x, y, source.At(bounds.Min.X+x*bounds.Dx()/size, sourceY))
		}
	}
	return destination
}
