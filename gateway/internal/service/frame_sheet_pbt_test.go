package service

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"pgregory.net/rapid"
)

func encodeTestPNG(t *rapid.T, img image.Image) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestPropertyFrameSheetRejectsStillSmallAndPatchworkAcceptsAnimated(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		cellSize := rapid.IntRange(24, 48).Draw(rt, "cellSize")
		w, h := cellSize*frameSheetColumns, cellSize*frameSheetRows

		// 1. Nine identical still cells must always be rejected (no motion).
		still := image.NewRGBA(image.Rect(0, 0, w, h))
		bg := color.RGBA{
			R: uint8(rapid.IntRange(20, 220).Draw(rt, "bgR")),
			G: uint8(rapid.IntRange(20, 220).Draw(rt, "bgG")),
			B: uint8(rapid.IntRange(20, 220).Draw(rt, "bgB")),
			A: 255,
		}
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				still.SetRGBA(x, y, bg)
			}
		}
		if err := checkFrameSheet(encodeTestPNG(rt, still)); err == nil {
			rt.Fatalf("still 3x3 image unexpectedly passed checkFrameSheet")
		}

		// 2. Undersized images (<16px per cell) must always be rejected.
		smallDim := rapid.IntRange(1, 47).Draw(rt, "smallDim")
		tiny := image.NewRGBA(image.Rect(0, 0, smallDim, h))
		if err := checkFrameSheet(encodeTestPNG(rt, tiny)); err == nil {
			rt.Fatalf("undersized width=%d unexpectedly passed checkFrameSheet", smallDim)
		}

		// 3. Genuine 3x3 animation sheet: shared structured scene across all 9 cells
		//    plus a clearly moving subject box -> must ALWAYS pass.
		sheet := image.NewRGBA(image.Rect(0, 0, w, h))
		for idx := 0; idx < frameSheetColumns*frameSheetRows; idx++ {
			ox := (idx % frameSheetColumns) * cellSize
			oy := (idx / frameSheetColumns) * cellSize
			subjectX := 2 + (idx*(cellSize-10))/8
			for ly := 0; ly < cellSize; ly++ {
				for lx := 0; lx < cellSize; lx++ {
					// Consistent structured scene: top sky + bottom ground.
					c := color.RGBA{R: 40, G: 110, B: 210, A: 255}
					if ly >= cellSize/2 {
						c = color.RGBA{R: 50, G: 155, B: 65, A: 255}
					}
					// Moving foreground sprite (differs between frames).
					if lx >= subjectX && lx < subjectX+6 && ly >= cellSize/3 && ly < cellSize/3+6 {
						c = color.RGBA{R: 245, G: 60, B: 60, A: 255}
					}
					sheet.SetRGBA(ox+lx, oy+ly, c)
				}
			}
		}
		if err := checkFrameSheet(encodeTestPNG(rt, sheet)); err != nil {
			rt.Fatalf("valid 3x3 animated frame sheet rejected: %v", err)
		}

		// 4. Unrelated high-contrast 9-tile patchwork (no shared composition) must fail.
		patch := image.NewRGBA(image.Rect(0, 0, w, h))
		for idx := 0; idx < frameSheetColumns*frameSheetRows; idx++ {
			ox := (idx % frameSheetColumns) * cellSize
			oy := (idx / frameSheetColumns) * cellSize
			for ly := 0; ly < cellSize; ly++ {
				for lx := 0; lx < cellSize; lx++ {
					// Alternate spatial orientation and color inversion across cells.
					var bright bool
					switch idx % 4 {
					case 0:
						bright = lx < cellSize/2
					case 1:
						bright = lx >= cellSize/2
					case 2:
						bright = ly < cellSize/2
					default:
						bright = (lx+ly)%2 == 0
					}
					c := color.RGBA{R: 15, G: 15, B: 20, A: 255}
					if bright {
						c = color.RGBA{
							R: uint8((idx*73 + 60) % 256),
							G: uint8((idx*137 + 120) % 256),
							B: uint8((idx*199 + 40) % 256),
							A: 255,
						}
					}
					patch.SetRGBA(ox+lx, oy+ly, c)
				}
			}
		}
		if err := checkFrameSheet(encodeTestPNG(rt, patch)); err == nil {
			rt.Fatalf("unrelated high-contrast 9-cell patchwork unexpectedly passed checkFrameSheet")
		}
	})
}
