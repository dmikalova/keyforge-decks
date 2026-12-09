package server

// The deck list image is a lossy WebP. At quality 85 and method 0 it is
// about 140 KB at 1200×860, against about 200 KB for a JPEG at the same
// quality, and the encode is about as fast as the JPEG encode.
const (
	webpQuality = 85
	webpMethod  = 0
)
