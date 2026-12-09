//go:build !libwebp

package server

import (
	"bytes"
	"fmt"
	"image"

	"github.com/gen2brain/webp"
)

// encodeWebP encodes img as a lossy WebP. Without the libwebp build tag it
// uses gen2brain/webp: the system libwebp if it loads, else libwebp in WASM.
// The tests and local runs use it.
func encodeWebP(img image.Image) ([]byte, error) {
	var buf bytes.Buffer

	err := webp.Encode(&buf, img, webp.Options{Quality: webpQuality, Method: webpMethod})
	if err != nil {
		return nil, fmt.Errorf("encode the webp: %w", err)
	}

	return buf.Bytes(), nil
}
