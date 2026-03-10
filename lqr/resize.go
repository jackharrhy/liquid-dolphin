package lqr

import "errors"

// Resize resizes the image to the specified dimensions using seam carving.
//
// Both w1 and h1 must be >= 1. The carver must have been initialized with Init.
// This is the main entry point for the seam carving algorithm.
func (c *Carver) Resize(w1, h1 int) error {
	if !c.active {
		return errors.New("lqr: carver not initialized, call Init first")
	}
	if w1 < 1 || h1 < 1 {
		return errors.New("lqr: target dimensions must be >= 1")
	}

	// Resize width first, then height (default order, matching liblqr LQR_RES_ORDER_HOR)
	if err := c.resizeWidth(w1); err != nil {
		return err
	}
	if err := c.resizeHeight(h1); err != nil {
		return err
	}
	return nil
}

// resizeWidth handles width resizing (both shrinking and enlargement).
func (c *Carver) resizeWidth(w1 int) error {
	if c.transposed {
		c.transpose()
	}

	if w1 < c.wStart {
		// Shrinking
		delta := c.wStart - w1
		c.buildMaps(delta + 1)
		c.setWidth(w1)
	} else if w1 > c.wStart {
		// Enlargement: done in steps, max enlStep ratio per step
		for c.wStart < w1 {
			if c.transposed {
				c.transpose()
			}

			deltaMax := int(float32(c.wStart)*(c.enlStep-1)) - 1
			if deltaMax < 1 {
				deltaMax = 1
			}

			remaining := w1 - c.wStart
			delta := remaining
			if delta > deltaMax {
				delta = deltaMax
			}

			c.buildMaps(delta + 1)

			targetW := c.wStart + delta
			c.inflate(delta)
			c.setWidth(targetW)

			if targetW < w1 {
				// More enlargement needed - flatten and continue
				c.flatten()
			}
		}
		c.setWidth(w1)
	}
	// else w1 == wStart: nothing to do

	return nil
}

// resizeHeight handles height resizing by transposing and using width resizing.
func (c *Carver) resizeHeight(h1 int) error {
	if h1 == c.hStart && !c.transposed {
		return nil // nothing to do
	}

	if !c.transposed {
		c.flatten()
		c.transpose()
	}

	// After transposing, "width" operations affect the original height
	if h1 < c.wStart {
		delta := c.wStart - h1
		c.buildMaps(delta + 1)
		c.setWidth(h1)
	} else if h1 > c.wStart {
		for c.wStart < h1 {
			deltaMax := int(float32(c.wStart)*(c.enlStep-1)) - 1
			if deltaMax < 1 {
				deltaMax = 1
			}

			remaining := h1 - c.wStart
			delta := remaining
			if delta > deltaMax {
				delta = deltaMax
			}

			c.buildMaps(delta + 1)

			targetW := c.wStart + delta
			c.inflate(delta)
			c.setWidth(targetW)

			if targetW < h1 {
				c.flatten()
			}
		}
		c.setWidth(h1)
	}

	return nil
}

// GetPixels extracts the current visible pixel data into a new flat buffer.
// Returns the buffer along with the current width and height.
// The buffer is in the same format as the input (channels per pixel, row-major).
func (c *Carver) GetPixels() (buf []float32, width, height int) {
	// If transposed, we need to untranspose for readout
	isT := c.transposed
	if isT {
		c.flatten()
		c.transpose()
	}

	w := c.w
	h := c.h
	buf = make([]float32, w*h*c.channels)

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			srcIdx := c.raw[y][x]
			dstBase := (y*w + x) * c.channels
			srcBase := srcIdx * c.channels
			copy(buf[dstBase:dstBase+c.channels], c.rgb[srcBase:srcBase+c.channels])
		}
	}

	return buf, w, h
}
