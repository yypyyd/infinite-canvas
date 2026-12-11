package service

import (
	"bytes"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math/rand"
	"time"

	_ "image/gif"

	_ "golang.org/x/image/webp"
)

// applyDeAI post-processes a generated image to weaken AI-detection artifacts:
// a small edge crop (kills border fingerprints), per-pixel low-amplitude noise,
// a subtle brightness/contrast jitter, and a JPEG re-encode round-trip that
// both introduces natural compression statistics and strips any embedded
// metadata/watermark chunks. Output is PNG (matching the stored content type).
func applyDeAI(b []byte) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()

	// Crop a sliver off each edge (~0.3% of the dimension, 2–12px).
	cropX := clampInt(w*3/1000, 2, 12)
	cropY := clampInt(h*3/1000, 2, 12)
	if w <= cropX*4 || h <= cropY*4 {
		cropX, cropY = 0, 0
	}
	x0, y0 := bounds.Min.X+cropX, bounds.Min.Y+cropY
	outW, outH := w-cropX*2, h-cropY*2

	seed := uint64(time.Now().UnixNano())
	if seed == 0 {
		seed = 0x9e3779b97f4a7c15
	}
	rng := rand.New(rand.NewSource(int64(seed)))
	// Subtle tone jitter: contrast ±2%, brightness ±2 levels.
	contrast := 1.0 + (rng.Float64()-0.5)*0.04
	brightness := (rng.Float64() - 0.5) * 4.0

	var baseLUT [256]int16
	for i := 0; i < 256; i++ {
		f := (float64(i)-128.0)*contrast + 128.0 + brightness
		if f < -16 {
			f = -16
		} else if f > 271 {
			f = 271
		}
		baseLUT[i] = int16(f + 0.5)
	}

	// Copy cropped region using Go's typed fast paths, then apply in-place
	// LUT + ±2 noise directly on the RGBA byte slice with xorshift64*.
	out := image.NewRGBA(image.Rect(0, 0, outW, outH))
	draw.Draw(out, out.Bounds(), src, image.Pt(x0, y0), draw.Src)
	pix := out.Pix
	s := seed
	for off := 0; off+3 < len(pix); off += 4 {
		s ^= s >> 12
		s ^= s << 25
		s ^= s >> 27
		z := s * 0x2545F4914F6CDD1D
		pix[off] = clampU8(baseLUT[pix[off]] + int16((z>>16)%5) - 2)
		pix[off+1] = clampU8(baseLUT[pix[off+1]] + int16((z>>24)%5) - 2)
		pix[off+2] = clampU8(baseLUT[pix[off+2]] + int16((z>>32)%5) - 2)
	}

	// JPEG round-trip: natural compression statistics + strips metadata.
	var jbuf bytes.Buffer
	if err := jpeg.Encode(&jbuf, out, &jpeg.Options{Quality: 93}); err != nil {
		return nil, err
	}
	rt, err := jpeg.Decode(bytes.NewReader(jbuf.Bytes()))
	if err != nil {
		return nil, err
	}
	var pbuf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&pbuf, rt); err != nil {
		return nil, err
	}
	return pbuf.Bytes(), nil
}

func clampU8(v int16) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func clampInt(n, lo, hi int) int {
	if n < lo {
		return lo
	}
	if n > hi {
		return hi
	}
	return n
}
