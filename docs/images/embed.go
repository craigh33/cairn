// Package images provides Cairn's bundled artwork.
package images

import (
	"bytes"
	_ "embed"
	"image"
	"image/jpeg"
)

//go:embed readme-header.jpg
var header []byte

// Logo returns the square illustration to the right of the README wordmark.
func Logo() image.Image {
	pic, err := jpeg.Decode(bytes.NewReader(header))
	if err != nil {
		return nil
	}
	frame, ok := pic.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return nil
	}
	rect := pic.Bounds()
	rect.Min.X = rect.Max.X - rect.Dy()
	return frame.SubImage(rect)
}
