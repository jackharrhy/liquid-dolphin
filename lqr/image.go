package lqr

import (
	"errors"
	"image"
	"image/color"
)

// LiquidRescale performs content-aware resizing on an image.
//
// Parameters:
//   - img: the source image
//   - width: target width (must be >= 1)
//   - height: target height (must be >= 1)
//   - deltaX: maximum seam transversal step (typically 1; 0 = straight seams)
//   - rigidity: seam straightness penalty (typically 0; higher = straighter seams)
//
// Returns the resized image. This is the main entry point for most users,
// matching the API of ImageMagick's MagickLiquidRescaleImage.
func LiquidRescale(img image.Image, width, height int, deltaX int, rigidity float32) (image.Image, error) {
	if width < 1 || height < 1 {
		return nil, errors.New("lqr: target dimensions must be >= 1")
	}

	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()

	if srcW == 0 || srcH == 0 {
		return nil, errors.New("lqr: source image has zero dimensions")
	}

	if deltaX < 0 {
		deltaX = 0
	}

	// Convert image to flat RGBA float32 buffer [0, 1]
	channels := 4
	buf := make([]float32, srcW*srcH*channels)

	for y := 0; y < srcH; y++ {
		for x := 0; x < srcW; x++ {
			r, g, b, a := img.At(x+bounds.Min.X, y+bounds.Min.Y).RGBA()
			base := (y*srcW + x) * channels
			buf[base+0] = float32(r) / 65535.0
			buf[base+1] = float32(g) / 65535.0
			buf[base+2] = float32(b) / 65535.0
			buf[base+3] = float32(a) / 65535.0
		}
	}

	// Create carver and resize
	carver, err := NewCarver(buf, srcW, srcH, channels)
	if err != nil {
		return nil, err
	}

	if err := carver.Init(deltaX, rigidity); err != nil {
		return nil, err
	}

	if err := carver.Resize(width, height); err != nil {
		return nil, err
	}

	// Extract result pixels
	result, rw, rh := carver.GetPixels()

	// Convert back to image.NRGBA
	out := image.NewNRGBA(image.Rect(0, 0, rw, rh))
	for y := 0; y < rh; y++ {
		for x := 0; x < rw; x++ {
			base := (y*rw + x) * channels
			r := clampF32(result[base+0])
			g := clampF32(result[base+1])
			b := clampF32(result[base+2])
			a := clampF32(result[base+3])

			// Convert from premultiplied (how brightness works) back to straight alpha NRGBA
			out.SetNRGBA(x, y, color.NRGBA{
				R: uint8(r * 255.0),
				G: uint8(g * 255.0),
				B: uint8(b * 255.0),
				A: uint8(a * 255.0),
			})
		}
	}

	return out, nil
}

// clampF32 clamps a float32 value to [0, 1].
func clampF32(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
