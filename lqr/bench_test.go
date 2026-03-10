package lqr

import (
	"image"
	"image/color"
	"testing"
)

// makePhotorealisticImage creates a test image with regions of varying complexity.
// It has a gradient background, a high-contrast object in the center, and some noise.
func makePhotorealisticImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// Background gradient
			r := uint8(float64(x) / float64(w) * 200)
			g := uint8(float64(y) / float64(h) * 150)
			b := uint8(100)

			// Add a bright rectangle in the center (high energy region)
			cx, cy := w/2, h/2
			hw, hh := w/6, h/6
			if x >= cx-hw && x <= cx+hw && y >= cy-hh && y <= cy+hh {
				r = 255
				g = 255
				b = 255
			}

			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

// BenchmarkShrink50Percent_100x100 benchmarks shrinking to 50% on a 100x100 image.
func BenchmarkShrink50Percent_100x100(b *testing.B) {
	img := makePhotorealisticImage(100, 100)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := LiquidRescale(img, 50, 50, 1, 0)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkShrink50Percent_200x200 benchmarks shrinking to 50% on a 200x200 image.
func BenchmarkShrink50Percent_200x200(b *testing.B) {
	img := makePhotorealisticImage(200, 200)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := LiquidRescale(img, 100, 100, 1, 0)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkShrink50Percent_400x400 benchmarks shrinking to 50% on a 400x400 image.
func BenchmarkShrink50Percent_400x400(b *testing.B) {
	img := makePhotorealisticImage(400, 400)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := LiquidRescale(img, 200, 200, 1, 0)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkShrink50Percent_800x600 benchmarks a typical photo size.
func BenchmarkShrink50Percent_800x600(b *testing.B) {
	img := makePhotorealisticImage(800, 600)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := LiquidRescale(img, 400, 300, 1, 0)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkEnlarge150Percent_100x100 benchmarks enlarging to 150% (like Lagik).
func BenchmarkEnlarge150Percent_100x100(b *testing.B) {
	img := makePhotorealisticImage(100, 100)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := LiquidRescale(img, 150, 150, 1, 0)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkMagikSimulation_200x200 benchmarks the Magik effect
// (shrink to 50%, which is the content-aware part).
func BenchmarkMagikSimulation_200x200(b *testing.B) {
	img := makePhotorealisticImage(200, 200)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := LiquidRescale(img, 100, 100, 1, 0)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkMaltSimulation_200x200 benchmarks the Malt effect
// (shrink to 50%, then enlarge back to 100%).
func BenchmarkMaltSimulation_200x200(b *testing.B) {
	img := makePhotorealisticImage(200, 200)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		shrunk, err := LiquidRescale(img, 100, 100, 1, 0)
		if err != nil {
			b.Fatal(err)
		}
		_, err = LiquidRescale(shrunk, 200, 200, 1, 0)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkWidthOnlyShrink_200x200 benchmarks width-only shrinking.
func BenchmarkWidthOnlyShrink_200x200(b *testing.B) {
	img := makePhotorealisticImage(200, 200)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := LiquidRescale(img, 100, 200, 1, 0)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkDeltaX0_200x200 benchmarks with deltaX=0 (straight seams only).
func BenchmarkDeltaX0_200x200(b *testing.B) {
	img := makePhotorealisticImage(200, 200)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := LiquidRescale(img, 100, 100, 0, 0)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkWithRigidity_200x200 benchmarks with rigidity enabled.
func BenchmarkWithRigidity_200x200(b *testing.B) {
	img := makePhotorealisticImage(200, 200)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := LiquidRescale(img, 100, 100, 1, 5.0)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkCarverOnly_NoImageConversion benchmarks just the carver without image conversion.
func BenchmarkCarverOnly_NoImageConversion(b *testing.B) {
	w, h, ch := 200, 200, 4
	buf := make([]float32, w*h*ch)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			base := (y*w + x) * ch
			buf[base+0] = float32(x) / float32(w)
			buf[base+1] = float32(y) / float32(h)
			buf[base+2] = 0.5
			buf[base+3] = 1.0
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c, _ := NewCarver(buf, w, h, ch)
		_ = c.Init(1, 0)
		_ = c.Resize(100, 100)
		c.GetPixels()
	}
}
