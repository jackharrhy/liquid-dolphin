package lqr

import "math"

// EnergyFunc computes the energy (importance) of a pixel at (x, y).
// Higher energy means the pixel is more important and less likely to be removed.
// The window provides access to neighboring pixel brightness values.
type EnergyFunc func(x, y, w, h int, brightness BrightnessFunc) float32

// BrightnessFunc returns the cached brightness value at the given coordinates.
// Coordinates are clamped to valid range internally.
type BrightnessFunc func(x, y int) float64

// Built-in energy function types.
const (
	// EnergyGradXAbs uses the absolute value of the horizontal brightness gradient.
	// This is the default energy function (same as liblqr's default).
	EnergyGradXAbs = iota
	// EnergyGradNorm uses the Euclidean norm of the brightness gradient.
	EnergyGradNorm
	// EnergyGradSumAbs uses the sum of absolute values of horizontal and vertical gradients.
	EnergyGradSumAbs
)

// gradientXAbs computes |dI/dx| at (x,y).
func gradientXAbs(x, y, w, h int, bright BrightnessFunc) float32 {
	var gx float64
	if x == 0 {
		gx = bright(x+1, y) - bright(x, y)
	} else if x == w-1 {
		gx = bright(x, y) - bright(x-1, y)
	} else {
		gx = (bright(x+1, y) - bright(x-1, y)) / 2.0
	}
	return float32(math.Abs(gx))
}

// gradientNorm computes sqrt(gx^2 + gy^2) at (x,y).
func gradientNorm(x, y, w, h int, bright BrightnessFunc) float32 {
	var gx, gy float64
	if x == 0 {
		gx = bright(x+1, y) - bright(x, y)
	} else if x == w-1 {
		gx = bright(x, y) - bright(x-1, y)
	} else {
		gx = (bright(x+1, y) - bright(x-1, y)) / 2.0
	}
	if y == 0 {
		gy = bright(x, y+1) - bright(x, y)
	} else if y == h-1 {
		gy = bright(x, y) - bright(x, y-1)
	} else {
		gy = (bright(x, y+1) - bright(x, y-1)) / 2.0
	}
	return float32(math.Sqrt(gx*gx + gy*gy))
}

// gradientSumAbs computes (|gx| + |gy|) / 2 at (x,y).
func gradientSumAbs(x, y, w, h int, bright BrightnessFunc) float32 {
	var gx, gy float64
	if x == 0 {
		gx = bright(x+1, y) - bright(x, y)
	} else if x == w-1 {
		gx = bright(x, y) - bright(x-1, y)
	} else {
		gx = (bright(x+1, y) - bright(x-1, y)) / 2.0
	}
	if y == 0 {
		gy = bright(x, y+1) - bright(x, y)
	} else if y == h-1 {
		gy = bright(x, y) - bright(x, y-1)
	} else {
		gy = (bright(x, y+1) - bright(x, y-1)) / 2.0
	}
	return float32((math.Abs(gx) + math.Abs(gy)) / 2.0)
}

// builtinEnergyFunc returns the EnergyFunc for a given built-in type.
func builtinEnergyFunc(typ int) EnergyFunc {
	switch typ {
	case EnergyGradNorm:
		return gradientNorm
	case EnergyGradSumAbs:
		return gradientSumAbs
	default:
		return gradientXAbs
	}
}
