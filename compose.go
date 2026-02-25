package main

import (
	"image"
	"image/draw"
	"image/png"
	"os"

	"github.com/oov/psd"
)

// composeLayers composites visible layers onto a canvas of the given rect.
func composeLayers(canvasRect image.Rectangle, layers []psd.Layer) *image.NRGBA {
	canvas := image.NewNRGBA(canvasRect)
	renderLayers(canvas, layers)
	return canvas
}

// renderLayers draws visible layers onto dst in order.
func renderLayers(dst *image.NRGBA, layers []psd.Layer) {
	for i := range layers {
		l := &layers[i]
		if !l.Visible() {
			continue
		}

		if l.Folder() {
			renderLayers(dst, l.Layer)
			continue
		}

		if !l.HasImage() || l.Picker == nil {
			continue
		}

		opacity := l.Opacity
		if opacity == 255 {
			draw.Draw(dst, l.Rect, l.Picker, l.Rect.Min, draw.Over)
		} else {
			drawWithOpacity(dst, l.Rect, l.Picker, l.Rect.Min, opacity)
		}
	}
}

// drawWithOpacity draws src onto dst with the given opacity (0-255).
func drawWithOpacity(dst *image.NRGBA, r image.Rectangle, src image.Image, sp image.Point, opacity uint8) {
	// Create a temporary image with adjusted alpha
	bounds := r.Intersect(dst.Bounds())
	if bounds.Empty() {
		return
	}

	tmp := image.NewNRGBA(bounds)
	draw.Draw(tmp, bounds, src, sp, draw.Src)

	// Multiply alpha by opacity
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			off := tmp.PixOffset(x, y)
			a := uint32(tmp.Pix[off+3]) * uint32(opacity) / 255
			tmp.Pix[off+3] = uint8(a)
		}
	}

	draw.Draw(dst, bounds, tmp, bounds.Min, draw.Over)
}

// writePNG encodes img as PNG and writes to path.
func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	return png.Encode(f, img)
}

