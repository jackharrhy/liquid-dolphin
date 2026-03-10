package lqr

// buildRcache pre-computes brightness values for all visible pixels.
// Brightness for RGBA is: (R + G + B) / 3 * alpha.
// Values are normalized to [0, 1].
func (c *Carver) buildRcache() {
	n := c.w0 * c.h0
	if c.rcache == nil || len(c.rcache) != n {
		c.rcache = make([]float64, n)
	}

	rgb := c.rgb
	ch := c.channels
	rcache := c.rcache

	for y := 0; y < c.h; y++ {
		row := c.raw[y]
		for x := 0; x < c.w; x++ {
			idx := row[x]
			base := idx * ch
			rcache[idx] = computeBrightnessRGBA(rgb, base)
		}
	}
}

// updateRcacheNearSeam incrementally updates the brightness cache only near
// the removed seam, within the specified x-range per row.
func (c *Carver) updateRcacheNearSeam(xMin, xMax []int) {
	rgb := c.rgb
	ch := c.channels
	rcache := c.rcache

	for y := 0; y < c.h; y++ {
		row := c.raw[y]
		lo := xMin[y]
		hi := xMax[y]
		if lo < 0 {
			lo = 0
		}
		if hi >= c.w {
			hi = c.w - 1
		}
		for x := lo; x <= hi; x++ {
			idx := row[x]
			base := idx * ch
			rcache[idx] = computeBrightnessRGBA(rgb, base)
		}
	}
}

// computeBrightnessRGBA computes brightness for RGBA pixels directly from the
// flat buffer. This is the hot-path optimized version for the common case of
// 4-channel RGBA images.
//
//go:nosplit
func computeBrightnessRGBA(rgb []float32, base int) float64 {
	r := float64(rgb[base])
	g := float64(rgb[base+1])
	b := float64(rgb[base+2])
	a := float64(rgb[base+3])
	return (r + g + b) * a / 3.0
}

// computeBrightness computes the brightness of a pixel given its channel values.
// For channels >= 4 (RGBA), brightness = average(R,G,B) * A.
// For channels == 3 (RGB), brightness = average(R,G,B).
// For channels == 2 (grey+alpha), brightness = grey * alpha.
// For channels == 1 (grey), brightness = grey.
// All channel values are expected in [0, 1] range.
func computeBrightness(pix []float32, channels int) float64 {
	switch {
	case channels >= 4:
		return (float64(pix[0]) + float64(pix[1]) + float64(pix[2])) * float64(pix[3]) / 3.0
	case channels == 3:
		return (float64(pix[0]) + float64(pix[1]) + float64(pix[2])) / 3.0
	case channels == 2:
		return float64(pix[0]) * float64(pix[1])
	default:
		return float64(pix[0])
	}
}

// brightnessAt returns the cached brightness at logical position (x, y),
// clamping coordinates to valid range.
func (c *Carver) brightnessAt(x, y int) float64 {
	// Fast path: no clamping needed (most common case)
	return c.rcache[c.raw[y][x]]
}

// brightnessAtClamped returns the cached brightness at logical position (x, y),
// clamping coordinates to valid range.
func (c *Carver) brightnessAtClamped(x, y int) float64 {
	if x < 0 {
		x = 0
	} else if x >= c.w {
		x = c.w - 1
	}
	if y < 0 {
		y = 0
	} else if y >= c.h {
		y = c.h - 1
	}
	return c.rcache[c.raw[y][x]]
}
