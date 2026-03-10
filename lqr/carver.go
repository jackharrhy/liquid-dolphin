// Package lqr implements the Liquid Rescale (seam carving) algorithm for
// content-aware image resizing. It is a pure Go reimplementation of liblqr,
// optimized for performance and safety.
//
// The algorithm works by finding and removing (or inserting) vertical seams --
// connected paths of pixels from top to bottom that cross the least important
// parts of the image. By repeatedly removing low-energy seams, the image can
// be shrunk while preserving important visual content. Enlargement works by
// first computing seam positions, then inserting new pixels at those positions.
package lqr

import (
	"errors"
	"math"
)

// Carver holds the state for seam carving operations on an image.
type Carver struct {
	// Original dimensions
	wStart, hStart int

	// Current visible dimensions
	w, h int

	// Buffer dimensions (may be larger than wStart after inflate)
	w0, h0 int

	// Pixel data: flat RGBA buffer, 4 values per pixel, row-major order
	// Layout: [R0, G0, B0, A0, R1, G1, B1, A1, ...]
	channels int
	rgb      []float32

	// Visibility map: vs[i] = level at which pixel i becomes invisible (0 = unassigned)
	vs []int

	// Energy map: en[i] = energy/importance of pixel i
	en []float32

	// Min-path cost map: m[i] = minimum cumulative energy from top to pixel i
	m []float32

	// Back-pointer map: least[i] = flat index of best predecessor in previous row
	least []int
	// leastX[i] = x-coordinate of best predecessor (avoids reverse lookup in buildVpath)
	leastX []int

	// Index mapping: raw[y][x] = flat index of the pixel at logical position (x,y)
	raw    [][]int
	rawBuf []int // flat backing store for raw

	// Seam path arrays
	vpath  []int // vpath[y] = flat index of seam pixel in row y
	vpathX []int // vpathX[y] = x-coordinate of seam pixel in row y

	// Energy recomputation bounds per row
	nrgXMin []int
	nrgXMax []int

	// Brightness cache for energy computation
	rcache []float64

	// Rigidity
	rigidity    float32
	rigidityMap []float32 // Precomputed cost: rigidity * |dx|^1.5 / h for dx in [-deltaX..deltaX]
	deltaX      int       // Max lateral displacement per row

	// Energy function
	energyFunc    EnergyFunc
	energyBuiltin int // -1 for custom, otherwise one of EnergyGrad* constants

	// Visibility level tracking
	level    int // Current invisibility level: level=1 means all pixels visible
	maxLevel int // Max level computed so far

	// Enlargement step factor (default 2.0)
	enlStep float32

	// Bottom-row minimum tracking (avoids re-scanning in buildVpath)
	bottomMinX    int     // x-coordinate of minimum m value in bottom row
	bottomMinCost float32 // the minimum m value in bottom row

	// Side switching for tie-breaking
	leftright         int // 0 = prefer left, 1 = prefer right
	lrSwitchFrequency int // How often to switch (0 = never)

	// Transposition state
	transposed bool

	// Whether the carver has been initialized
	active bool
}

// NewCarver creates a new Carver from a flat pixel buffer.
//
// The buffer should contain pixel data in row-major order with the specified
// number of channels per pixel. For RGBA images, channels=4.
//
// The buffer is copied internally, so the caller can freely modify it after
// this call.
func NewCarver(buf []float32, width, height, channels int) (*Carver, error) {
	if width <= 0 || height <= 0 {
		return nil, errors.New("lqr: width and height must be positive")
	}
	if channels <= 0 {
		return nil, errors.New("lqr: channels must be positive")
	}
	expected := width * height * channels
	if len(buf) != expected {
		return nil, errors.New("lqr: buffer size does not match dimensions")
	}

	rgb := make([]float32, expected)
	copy(rgb, buf)

	c := &Carver{
		wStart:   width,
		hStart:   height,
		w:        width,
		h:        height,
		w0:       width,
		h0:       height,
		channels: channels,
		rgb:      rgb,

		level:    1,
		maxLevel: 1,

		energyFunc:    gradientXAbs,
		energyBuiltin: EnergyGradXAbs,
		enlStep:       2.0,

		lrSwitchFrequency: 0,
	}

	return c, nil
}

// Init prepares the carver for resizing operations.
//
// deltaX controls the maximum lateral step a seam can take per row.
// A value of 1 (the standard) allows seams to move 1 pixel left or right per row.
// A value of 0 means seams must be perfectly vertical.
//
// rigidity penalizes non-straight seams. 0 means no penalty. Higher values
// make seams straighter. Typical values are 0-5.
func (c *Carver) Init(deltaX int, rigidity float32) error {
	if deltaX < 0 {
		return errors.New("lqr: deltaX must be non-negative")
	}

	n := c.w0 * c.h0
	c.deltaX = deltaX
	c.rigidity = rigidity

	// Allocate working arrays
	c.en = make([]float32, n)
	c.m = make([]float32, n)
	c.least = make([]int, n)
	c.leastX = make([]int, n)
	c.vs = make([]int, n)
	c.vpath = make([]int, c.h0)
	c.vpathX = make([]int, c.h0)
	c.nrgXMin = make([]int, c.h0)
	c.nrgXMax = make([]int, c.h0)

	// Build raw index mapping: raw[y][x] = y*w0 + x
	c.buildRawIdentity(c.w0, c.h0)

	// Build rigidity map: cost for each displacement dx in [-deltaX..deltaX]
	// rigidity_map[dx + deltaX] = rigidity * |dx|^1.5 / h
	c.rigidityMap = make([]float32, 2*deltaX+1)
	if rigidity > 0 && c.h > 0 {
		for dx := -deltaX; dx <= deltaX; dx++ {
			absDx := math.Abs(float64(dx))
			c.rigidityMap[dx+deltaX] = rigidity * float32(math.Pow(absDx, 1.5)/float64(c.h))
		}
	}

	c.active = true
	return nil
}

// SetEnergyFunction sets a custom energy function for the carver.
func (c *Carver) SetEnergyFunction(fn EnergyFunc) {
	c.energyFunc = fn
	c.energyBuiltin = -1
}

// SetEnergyFunctionBuiltin sets one of the built-in energy functions.
func (c *Carver) SetEnergyFunctionBuiltin(typ int) {
	c.energyFunc = builtinEnergyFunc(typ)
	c.energyBuiltin = typ
}

// SetEnlStep sets the maximum enlargement ratio per step.
// Must be in the range (1.0, 2.0]. Default is 2.0.
func (c *Carver) SetEnlStep(step float32) error {
	if step <= 1.0 || step > 2.0 {
		return errors.New("lqr: enlStep must be in range (1.0, 2.0]")
	}
	c.enlStep = step
	return nil
}

// SetSideSwitchFrequency sets how often the left/right tie-breaking preference
// is switched during seam computation. 0 means never switch.
func (c *Carver) SetSideSwitchFrequency(freq int) {
	c.lrSwitchFrequency = freq
}

// Width returns the current visible width.
func (c *Carver) Width() int {
	if c.transposed {
		return c.h
	}
	return c.w
}

// Height returns the current visible height.
func (c *Carver) Height() int {
	if c.transposed {
		return c.w
	}
	return c.h
}

// setWidth changes the visible width by adjusting the visibility level.
func (c *Carver) setWidth(w1 int) {
	c.w = w1
	c.level = c.w0 - w1 + 1
}

// pixelIndex returns the flat index into the rgb buffer for the pixel at
// logical position (x, y) using the raw indirection.
func (c *Carver) pixelIndex(x, y int) int {
	return c.raw[y][x]
}

// getPixelChannels reads the channel values for the pixel at flat index idx.
func (c *Carver) getPixelChannels(idx int) []float32 {
	base := idx * c.channels
	return c.rgb[base : base+c.channels]
}
