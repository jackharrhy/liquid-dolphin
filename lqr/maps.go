package lqr

import "math"

const updateTolerance = 1e-5

// buildEmap computes the energy map for all currently visible pixels.
func (c *Carver) buildEmap() {
	c.buildRcache()

	rcache := c.rcache
	en := c.en
	w := c.w
	h := c.h

	if c.energyBuiltin == EnergyGradXAbs {
		// Fast path for the default energy function
		for y := 0; y < h; y++ {
			row := c.raw[y]
			for x := 0; x < w; x++ {
				idx := row[x]
				en[idx] = energyGradXAbsFast(x, y, w, h, row, rcache, c.raw)
			}
		}
	} else {
		// Generic path for custom or non-default energy functions
		brightFn := c.brightnessAtClamped
		for y := 0; y < h; y++ {
			row := c.raw[y]
			for x := 0; x < w; x++ {
				idx := row[x]
				en[idx] = c.energyFunc(x, y, w, h, brightFn)
			}
		}
	}
}

// energyGradXAbsFast is an inlined version of the gradient energy function
// that directly accesses the rcache and raw arrays without function call overhead.
func energyGradXAbsFast(x, y, w, h int, row []int, rcache []float64, raw [][]int) float32 {
	var gx float64
	if x == 0 {
		gx = rcache[row[1]] - rcache[row[0]]
	} else if x == w-1 {
		gx = rcache[row[x]] - rcache[row[x-1]]
	} else {
		gx = (rcache[row[x+1]] - rcache[row[x-1]]) * 0.5
	}
	if gx < 0 {
		return float32(-gx)
	}
	return float32(gx)
}

// buildMmap computes the minimum-cost path map using dynamic programming.
func (c *Carver) buildMmap() {
	en := c.en
	m := c.m
	least := c.least

	// First row: m = energy
	row := c.raw[0]
	leastX := c.leastX
	for x := 0; x < c.w; x++ {
		idx := row[x]
		m[idx] = en[idx]
		least[idx] = idx
		leastX[idx] = x
	}

	// Subsequent rows - specialize for common deltaX=1 case
	if c.deltaX == 1 && c.rigidity == 0 {
		c.buildMmapDeltaX1()
	} else if c.deltaX == 0 && c.rigidity == 0 {
		c.buildMmapDeltaX0()
	} else {
		for y := 1; y < c.h; y++ {
			for x := 0; x < c.w; x++ {
				c.computeMmapPixel(x, y)
			}
		}
	}

	c.scanBottomRow()
}

// scanBottomRow finds the x-coordinate of the minimum m value in the bottom row,
// storing the result in bottomMinX and bottomMinCost.
func (c *Carver) scanBottomRow() {
	lastRow := c.raw[c.h-1]
	m := c.m
	bestCost := float32(math.MaxFloat32)
	bestX := 0
	for x := 0; x < c.w; x++ {
		if cost := m[lastRow[x]]; cost < bestCost {
			bestCost = cost
			bestX = x
		}
	}
	c.bottomMinX = bestX
	c.bottomMinCost = bestCost
}

// buildMmapDeltaX1 is an optimized version of buildMmap for the common case
// of deltaX=1 and rigidity=0.
func (c *Carver) buildMmapDeltaX1() {
	en := c.en
	m := c.m
	least := c.least
	leastX := c.leastX
	w := c.w
	lr := c.leftright

	for y := 1; y < c.h; y++ {
		row := c.raw[y]
		prevRow := c.raw[y-1]

		for x := 0; x < w; x++ {
			idx := row[x]

			// Center predecessor
			centerIdx := prevRow[x]
			bestCost := m[centerIdx]
			bestIdx := centerIdx
			bestX := x

			// Left predecessor
			if x > 0 {
				leftIdx := prevRow[x-1]
				leftCost := m[leftIdx]
				if leftCost < bestCost {
					bestCost = leftCost
					bestIdx = leftIdx
					bestX = x - 1
				} else if leftCost == bestCost && lr == 1 {
					bestIdx = leftIdx
					bestX = x - 1
				}
			}

			// Right predecessor
			if x < w-1 {
				rightIdx := prevRow[x+1]
				rightCost := m[rightIdx]
				if rightCost < bestCost {
					bestCost = rightCost
					bestIdx = rightIdx
					bestX = x + 1
				} else if rightCost == bestCost && lr == 1 {
					bestIdx = rightIdx
					bestX = x + 1
				}
			}

			m[idx] = en[idx] + bestCost
			least[idx] = bestIdx
			leastX[idx] = bestX
		}
	}
}

// buildMmapDeltaX0 is an optimized version for deltaX=0 (straight seams).
func (c *Carver) buildMmapDeltaX0() {
	en := c.en
	m := c.m
	least := c.least
	leastX := c.leastX

	for y := 1; y < c.h; y++ {
		row := c.raw[y]
		prevRow := c.raw[y-1]
		for x := 0; x < c.w; x++ {
			idx := row[x]
			prevIdx := prevRow[x]
			m[idx] = en[idx] + m[prevIdx]
			least[idx] = prevIdx
			leastX[idx] = x
		}
	}
}

// computeMmapPixel computes the minimum path value for pixel at (x, y).
// General case for arbitrary deltaX and rigidity.
func (c *Carver) computeMmapPixel(x, y int) {
	idx := c.raw[y][x]

	bestCost := float32(math.MaxFloat32)
	bestIdx := -1
	bestX := x

	xMin := x - c.deltaX
	if xMin < 0 {
		xMin = 0
	}
	xMax := x + c.deltaX
	if xMax >= c.w {
		xMax = c.w - 1
	}

	prevRow := c.raw[y-1]
	m := c.m
	rigidity := c.rigidity
	rigidityMap := c.rigidityMap
	deltaX := c.deltaX
	lr := c.leftright

	for xp := xMin; xp <= xMax; xp++ {
		prevIdx := prevRow[xp]
		cost := m[prevIdx]
		if rigidity > 0 {
			cost += rigidityMap[xp-x+deltaX]
		}

		if cost < bestCost {
			bestCost = cost
			bestIdx = prevIdx
			bestX = xp
		} else if cost == bestCost && lr == 1 {
			bestIdx = prevIdx
			bestX = xp
		}
	}

	c.m[idx] = c.en[idx] + bestCost
	c.least[idx] = bestIdx
	c.leastX[idx] = bestX
}

// buildVpath finds the minimum-cost seam from bottom to top.
func (c *Carver) buildVpath() {
	lastRow := c.h - 1
	bestX := c.bottomMinX

	row := c.raw[lastRow]
	c.vpath[lastRow] = row[bestX]
	c.vpathX[lastRow] = bestX

	// Trace back from bottom to top using leastX for O(1) x-coordinate lookup
	least := c.least
	leastX := c.leastX
	vpath := c.vpath
	vpathX := c.vpathX
	for y := lastRow; y > 0; y-- {
		curIdx := vpath[y]
		vpath[y-1] = least[curIdx]
		vpathX[y-1] = leastX[curIdx]
	}
}

// carve removes the current seam from the raw index array by shifting
// entries left. Does not modify pixel data.
// Note: c.w has already been decremented before this is called.
func (c *Carver) carve() {
	h := c.h
	w := c.w // This is the NEW width (after decrement)
	for y := 0; y < h; y++ {
		sx := c.vpathX[y]
		if sx < w {
			row := c.raw[y]
			copy(row[sx:w], row[sx+1:w+1])
		}
		// If sx == w, the seam was at the rightmost column; nothing to shift
	}
}

// updateVsmap marks the current seam pixels in the visibility map.
func (c *Carver) updateVsmap(level int) {
	vs := c.vs
	vpath := c.vpath
	for y := 0; y < c.h; y++ {
		vs[vpath[y]] = level
	}
}

// updateEmap incrementally updates the energy map near the removed seam.
// Only recomputes brightness and energy within nrgRadius of the seam.
func (c *Carver) updateEmap() {
	nrgRadius := 2 // Slightly wider than minimum to ensure correctness
	// since after carve, the pixel that was at seam+1 is now at seam

	rcache := c.rcache
	en := c.en
	rgb := c.rgb
	ch := c.channels
	w := c.w
	h := c.h

	for y := 0; y < h; y++ {
		sx := c.vpathX[y]
		row := c.raw[y]

		xMin := sx - nrgRadius
		if xMin < 0 {
			xMin = 0
		}
		xMax := sx + nrgRadius
		if xMax >= w {
			xMax = w - 1
		}

		c.nrgXMin[y] = xMin
		c.nrgXMax[y] = xMax

		// Update rcache for affected pixels
		for x := xMin; x <= xMax; x++ {
			idx := row[x]
			base := idx * ch
			rcache[idx] = computeBrightnessRGBA(rgb, base)
		}

		// Update energy for affected pixels
		if c.energyBuiltin == EnergyGradXAbs {
			for x := xMin; x <= xMax; x++ {
				idx := row[x]
				en[idx] = energyGradXAbsFast(x, y, w, h, row, rcache, c.raw)
			}
		} else {
			brightFn := c.brightnessAtClamped
			for x := xMin; x <= xMax; x++ {
				idx := row[x]
				en[idx] = c.energyFunc(x, y, w, h, brightFn)
			}
		}
	}
}

// updateMmap incrementally updates the min-path map near the removed seam.
func (c *Carver) updateMmap() {
	xMin := c.nrgXMin[0]
	xMax := c.nrgXMax[0]

	// First row: just update energy values in the affected range
	row := c.raw[0]
	m := c.m
	en := c.en
	least := c.least
	leastX := c.leastX
	for x := xMin; x <= xMax; x++ {
		idx := row[x]
		m[idx] = en[idx]
		least[idx] = idx
		leastX[idx] = x
	}

	w := c.w
	deltaX := c.deltaX
	wMinus1 := w - 1

	// Subsequent rows
	for y := 1; y < c.h; y++ {
		// Expand affected range by merging energy-affected zone with mmap propagation
		newXMin := c.nrgXMin[y]
		newXMax := c.nrgXMax[y]

		propMin := xMin - deltaX
		propMax := xMax + deltaX

		if propMin < newXMin {
			newXMin = propMin
		}
		if propMax > newXMax {
			newXMax = propMax
		}

		if newXMin < 0 {
			newXMin = 0
		}
		if newXMax > wMinus1 {
			newXMax = wMinus1
		}

		xMin = newXMin
		xMax = newXMax

		rowY := c.raw[y]
		prevRow := c.raw[y-1]

		// Track convergence: scan from left and right to find actual changed range
		actualXMin := w
		actualXMax := -1

		if deltaX == 1 && c.rigidity == 0 {
			c.updateMmapRowDeltaX1(rowY, prevRow, en, m, least, leastX, xMin, xMax, wMinus1, &actualXMin, &actualXMax)
		} else {
			for x := xMin; x <= xMax; x++ {
				idx := rowY[x]
				oldM := m[idx]
				oldLeast := least[idx]

				c.computeMmapPixel(x, y)

				diff := m[idx] - oldM
				if diff < 0 {
					diff = -diff
				}
				if diff > updateTolerance || least[idx] != oldLeast {
					if x < actualXMin {
						actualXMin = x
					}
					if x > actualXMax {
						actualXMax = x
					}
				}
			}
		}

		if actualXMin > actualXMax {
			// Fully converged - no changes in this row, remaining rows won't change
			c.scanBottomRow()
			return
		}
		xMin = actualXMin
		xMax = actualXMax
	}

	c.scanBottomRow()
}

// updateMmapRowDeltaX1 is the hot inner loop for updateMmap with deltaX=1.
// Separated to help the compiler optimize it.
func (c *Carver) updateMmapRowDeltaX1(
	rowY, prevRow []int,
	en, m []float32,
	least, leastX []int,
	xMin, xMax, wMinus1 int,
	actualXMin, actualXMax *int,
) {
	// Process left boundary (x == 0)
	if xMin == 0 {
		idx := rowY[0]
		oldM := m[idx]
		oldLeast := least[idx]

		centerIdx := prevRow[0]
		bestCost := m[centerIdx]
		bestIdx := centerIdx
		bestX := 0
		if wMinus1 > 0 {
			rightIdx := prevRow[1]
			if rc := m[rightIdx]; rc < bestCost {
				bestCost = rc
				bestIdx = rightIdx
				bestX = 1
			}
		}

		newM := en[idx] + bestCost
		m[idx] = newM
		least[idx] = bestIdx
		leastX[idx] = bestX

		diff := newM - oldM
		if diff < 0 {
			diff = -diff
		}
		if diff > updateTolerance || bestIdx != oldLeast {
			*actualXMin = 0
			*actualXMax = 0
		}
		xMin = 1
	}

	// Process right boundary (x == wMinus1) -- defer to end
	processRight := xMax == wMinus1
	if processRight {
		xMax = wMinus1 - 1
	}

	// Process interior pixels (1 <= x <= w-2) -- no boundary checks needed
	for x := xMin; x <= xMax; x++ {
		idx := rowY[x]
		oldM := m[idx]
		oldLeast := least[idx]

		// min of left, center, right
		leftIdx := prevRow[x-1]
		centerIdx := prevRow[x]
		rightIdx := prevRow[x+1]

		bestCost := m[centerIdx]
		bestIdx := centerIdx
		bestX := x

		if lc := m[leftIdx]; lc < bestCost {
			bestCost = lc
			bestIdx = leftIdx
			bestX = x - 1
		}
		if rc := m[rightIdx]; rc < bestCost {
			bestCost = rc
			bestIdx = rightIdx
			bestX = x + 1
		}

		newM := en[idx] + bestCost
		m[idx] = newM
		least[idx] = bestIdx
		leastX[idx] = bestX

		diff := newM - oldM
		if diff < 0 {
			diff = -diff
		}
		if diff > updateTolerance || bestIdx != oldLeast {
			if x < *actualXMin {
				*actualXMin = x
			}
			if x > *actualXMax {
				*actualXMax = x
			}
		}
	}

	// Process right boundary
	if processRight {
		x := wMinus1
		idx := rowY[x]
		oldM := m[idx]
		oldLeast := least[idx]

		centerIdx := prevRow[x]
		bestCost := m[centerIdx]
		bestIdx := centerIdx
		bestX := x
		if x > 0 {
			leftIdx := prevRow[x-1]
			if lc := m[leftIdx]; lc < bestCost {
				bestCost = lc
				bestIdx = leftIdx
				bestX = x - 1
			}
		}

		newM := en[idx] + bestCost
		m[idx] = newM
		least[idx] = bestIdx
		leastX[idx] = bestX

		diff := newM - oldM
		if diff < 0 {
			diff = -diff
		}
		if diff > updateTolerance || bestIdx != oldLeast {
			if x < *actualXMin {
				*actualXMin = x
			}
			*actualXMax = x
		}
	}
}

// buildMaps computes energy, min-path, and visibility maps to the specified depth.
func (c *Carver) buildMaps(depth int) {
	if depth <= c.maxLevel {
		return
	}

	c.setWidth(c.w0 - c.maxLevel + 1)

	c.buildEmap()
	c.buildMmap()

	c.buildVsmapFull(depth)
}

// buildVsmapFull iteratively finds seams and records their visibility levels.
func (c *Carver) buildVsmapFull(depth int) {
	seamCount := 0

	for c.maxLevel < depth {
		c.buildVpath()
		c.updateVsmap(c.maxLevel)

		c.maxLevel++
		c.level = c.maxLevel
		c.w--

		if c.w <= 1 {
			if c.w == 1 {
				for y := 0; y < c.h; y++ {
					idx := c.raw[y][0]
					if c.vs[idx] == 0 {
						c.vs[idx] = c.maxLevel
					}
				}
				c.maxLevel++
			}
			break
		}

		c.carve()
		c.updateEmap()

		seamCount++

		if c.lrSwitchFrequency > 0 && seamCount%c.lrSwitchFrequency == 0 {
			c.leftright = 1 - c.leftright
			c.buildMmap()
		} else {
			c.updateMmap()
		}
	}
}
