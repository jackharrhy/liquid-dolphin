package lqr

import "math"

// buildRawIdentity creates the raw index mapping with a flat backing store.
// raw[y][x] = y*w + x
func (c *Carver) buildRawIdentity(w, h int) {
	c.rawBuf = make([]int, h*w)
	c.raw = make([][]int, h)
	for y := 0; y < h; y++ {
		start := y * w
		c.raw[y] = c.rawBuf[start : start+w]
		for x := 0; x < w; x++ {
			c.rawBuf[start+x] = y*w + x
		}
	}
}

// flatten compacts the image to its current visible state, discarding all
// seam carving history. After flattening, wStart/hStart/w0/h0 are all set
// to the current visible dimensions and the visibility map is reset.
func (c *Carver) flatten() {
	w := c.w
	h := c.h
	ch := c.channels

	// Create new contiguous pixel buffer with only visible pixels
	newRgb := make([]float32, w*h*ch)

	for y := 0; y < h; y++ {
		row := c.raw[y]
		for x := 0; x < w; x++ {
			srcBase := row[x] * ch
			dstBase := (y*w + x) * ch
			copy(newRgb[dstBase:dstBase+ch], c.rgb[srcBase:srcBase+ch])
		}
	}

	c.rgb = newRgb
	c.wStart = w
	c.hStart = h
	c.w0 = w
	c.h0 = h

	c.level = 1
	c.maxLevel = 1
	c.leftright = 0

	// Reallocate and reset all arrays
	n := w * h
	c.vs = make([]int, n)
	c.en = make([]float32, n)
	c.m = make([]float32, n)
	c.least = make([]int, n)
	c.leastX = make([]int, n)
	c.rcache = nil

	// Only reallocate height-dependent arrays if height changed
	if len(c.vpath) != h {
		c.vpath = make([]int, h)
		c.vpathX = make([]int, h)
		c.nrgXMin = make([]int, h)
		c.nrgXMax = make([]int, h)
	}

	// Rebuild raw as identity mapping
	c.buildRawIdentity(w, h)

	// Rebuild rigidity map for new dimensions
	if c.rigidity > 0 && h > 0 {
		for dx := -c.deltaX; dx <= c.deltaX; dx++ {
			absDx := math.Abs(float64(dx))
			c.rigidityMap[dx+c.deltaX] = c.rigidity * float32(math.Pow(absDx, 1.5)/float64(h))
		}
	}
}

// transpose swaps width and height dimensions by physically transposing the
// pixel data. This allows height resizing to reuse the width resizing code.
func (c *Carver) transpose() {
	// First flatten to current state
	c.flatten()

	w := c.w
	h := c.h
	ch := c.channels

	// Transpose pixel data
	newRgb := make([]float32, w*h*ch)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			srcBase := (y*w + x) * ch
			dstBase := (x*h + y) * ch
			copy(newRgb[dstBase:dstBase+ch], c.rgb[srcBase:srcBase+ch])
		}
	}

	c.rgb = newRgb

	// Swap dimensions
	c.w, c.h = h, w
	c.w0, c.h0 = h, w
	c.wStart, c.hStart = h, w

	// Reallocate arrays for new dimensions
	n := w * h
	c.vs = make([]int, n)
	c.en = make([]float32, n)
	c.m = make([]float32, n)
	c.least = make([]int, n)
	c.leastX = make([]int, n)
	c.rcache = nil

	c.vpath = make([]int, c.h)
	c.vpathX = make([]int, c.h)
	c.nrgXMin = make([]int, c.h)
	c.nrgXMax = make([]int, c.h)

	// Rebuild raw as identity mapping with new dimensions
	c.buildRawIdentity(c.w, c.h)

	// Reset state
	c.level = 1
	c.maxLevel = 1
	c.leftright = 0
	c.transposed = !c.transposed

	// Rebuild rigidity map for new aspect ratio
	if c.rigidity > 0 && c.h > 0 {
		for dx := -c.deltaX; dx <= c.deltaX; dx++ {
			absDx := math.Abs(float64(dx))
			c.rigidityMap[dx+c.deltaX] = c.rigidity * float32(math.Pow(absDx, 1.5)/float64(c.h))
		}
	}
}

// inflate inserts new pixels at seam positions for image enlargement.
// After computing which seams to remove (via buildMaps), inflate creates
// new pixels by averaging each seam pixel with its left neighbor.
//
// numSeams is the number of seams that were found (and should be inflated).
func (c *Carver) inflate(numSeams int) {
	if numSeams <= 0 {
		return
	}

	oldW := c.w0
	oldH := c.h0
	newW := oldW + numSeams
	ch := c.channels

	// Build new pixel buffer and new visibility map
	newRgb := make([]float32, newW*oldH*ch)
	newVs := make([]int, newW*oldH)

	// For each row, iterate over all pixels (using original w0)
	// and insert new pixels next to seam pixels
	maxLevel := c.maxLevel
	rgb := c.rgb
	vs := c.vs

	for y := 0; y < oldH; y++ {
		dstX := 0
		for srcX := 0; srcX < oldW; srcX++ {
			srcIdx := y*oldW + srcX
			vsVal := vs[srcIdx]

			// Check if this pixel is a seam pixel that should be inflated
			isSeam := vsVal > 0 && vsVal < maxLevel

			if isSeam {
				// Insert a new pixel: average of this pixel and its left neighbor
				newIdx := y*newW + dstX
				srcBase := srcIdx * ch
				newBase := newIdx * ch

				if srcX > 0 {
					leftBase := (y*oldW + srcX - 1) * ch
					for k := 0; k < ch; k++ {
						newRgb[newBase+k] = (rgb[srcBase+k] + rgb[leftBase+k]) * 0.5
					}
				} else {
					copy(newRgb[newBase:newBase+ch], rgb[srcBase:srcBase+ch])
				}

				newVs[newIdx] = maxLevel - vsVal + maxLevel - 1
				dstX++
			}

			// Copy original pixel
			newIdx := y*newW + dstX
			srcBase := srcIdx * ch
			newBase := newIdx * ch
			copy(newRgb[newBase:newBase+ch], rgb[srcBase:srcBase+ch])

			if vsVal > 0 && vsVal < maxLevel {
				newVs[newIdx] = vsVal + numSeams
			} else {
				newVs[newIdx] = vsVal
			}
			dstX++
		}
	}

	c.rgb = newRgb
	c.vs = newVs
	c.w0 = newW
	c.w = newW

	// Reallocate and rebuild working arrays
	n := newW * oldH
	c.en = make([]float32, n)
	c.m = make([]float32, n)
	c.least = make([]int, n)
	c.leastX = make([]int, n)

	// Rebuild raw mapping
	c.buildRawIdentity(newW, oldH)

	// Update max level
	c.maxLevel += numSeams
	c.level = 1
	c.wStart = newW
}
