//go:build libwebp

package server

import (
	"bytes"
	"fmt"
	"image"

	"github.com/kolesa-team/go-webp/encoder"
	"github.com/kolesa-team/go-webp/webp"
)

// encodeWebP encodes img as a lossy WebP with libwebp, linked into the
// binary (the libwebp build tag, CGO). The Docker image uses it.
func encodeWebP(img image.Image) ([]byte, error) {
	o, err := encoder.NewLossyEncoderOptions(encoder.PresetDefault, webpQuality)
	if err != nil {
		return nil, fmt.Errorf("webp options: %w", err)
	}

	o.Method = webpMethod

	var buf bytes.Buffer
	if err := webp.Encode(&buf, img, o); err != nil {
		return nil, fmt.Errorf("encode the webp: %w", err)
	}

	return buf.Bytes(), nil
}
