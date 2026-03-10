package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	scale := flag.Float64("scale", 1.0, "delta_x for seam carving (larger = more distortion)")
	widthMul := flag.Float64("w", 0.5, "width multiplier for intermediate rescale")
	heightMul := flag.Float64("h", 0.5, "height multiplier for intermediate rescale")
	output := flag.String("o", "", "output file path (default: <input>_magik.<ext>)")
	quality := flag.Int("q", 95, "JPEG output quality (1-100)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "lqdol-magick - content-aware image distortion via ImageMagick (benchmark reference)\n\n")
		fmt.Fprintf(os.Stderr, "Usage: lqdol-magick [flags] <image.png|image.jpg>\n\n")
		fmt.Fprintf(os.Stderr, "Same interface as lqdol, but uses ImageMagick's LiquidRescaleImage (liblqr)\n")
		fmt.Fprintf(os.Stderr, "as the backend. Use this to benchmark against the pure Go implementation.\n\n")
		fmt.Fprintf(os.Stderr, "Requires: magick (ImageMagick 7) with lqr delegate\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() < 1 {
		flag.Usage()
		os.Exit(1)
	}

	inputPath := flag.Arg(0)

	// Check magick is available
	if _, err := exec.LookPath("magick"); err != nil {
		fmt.Fprintf(os.Stderr, "error: magick (ImageMagick 7) not found in PATH\n")
		os.Exit(1)
	}

	// Get image dimensions
	out, err := exec.Command("magick", "identify", "-format", "%w %h", inputPath).Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error reading image: %v\n", err)
		os.Exit(1)
	}

	var origW, origH int
	fmt.Sscanf(string(out), "%d %d", &origW, &origH)

	targetW := int(float64(origW) * *widthMul)
	targetH := int(float64(origH) * *heightMul)
	if targetW < 1 {
		targetW = 1
	}
	if targetH < 1 {
		targetH = 1
	}

	// Determine output path
	outPath := *output
	if outPath == "" {
		ext := filepath.Ext(inputPath)
		base := strings.TrimSuffix(inputPath, ext)
		outPath = base + "_magik" + ext
	}

	fmt.Fprintf(os.Stderr, "%dx%d -> liquid rescale to %dx%d (scale=%.1f) -> resize back to %dx%d\n",
		origW, origH, targetW, targetH, *scale, origW, origH)

	// Build the ImageMagick command:
	// magick input.png -liquid-rescale WxH+deltaX+0 -resize OrigWxOrigH! output.png
	rescaleGeom := fmt.Sprintf("%dx%d+%g+0", targetW, targetH, *scale)
	resizeGeom := fmt.Sprintf("%dx%d!", origW, origH)

	args := []string{
		inputPath,
		"-liquid-rescale", rescaleGeom,
		"-filter", "Lanczos",
		"-resize", resizeGeom,
		"-quality", fmt.Sprintf("%d", *quality),
		outPath,
	}

	start := time.Now()
	cmd := exec.Command("magick", args...)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error running magick: %v\n", err)
		os.Exit(1)
	}
	elapsed := time.Since(start)

	fmt.Fprintf(os.Stderr, "done in %v\n", elapsed)
	fmt.Fprintf(os.Stderr, "wrote %s\n", outPath)
}
