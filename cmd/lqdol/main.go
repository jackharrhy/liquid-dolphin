package main

import (
	"flag"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime/pprof"
	"strings"
	"time"

	"github.com/jackharrhy/liquid-dolphin/lqr"

	"golang.org/x/image/draw"
)

func main() {
	scale := flag.Float64("scale", 1.0, "delta_x for seam carving (larger = more distortion)")
	widthMul := flag.Float64("w", 0.5, "width multiplier for intermediate rescale")
	heightMul := flag.Float64("h", 0.5, "height multiplier for intermediate rescale")
	output := flag.String("o", "", "output file path (default: <input>_magik.<ext>)")
	quality := flag.Int("q", 95, "JPEG output quality (1-100)")
	cpuprofile := flag.String("cpuprofile", "", "write cpu profile to file")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "lqdol - content-aware image distortion (magik effect)\n\n")
		fmt.Fprintf(os.Stderr, "Usage: lqdol [flags] <image.png|image.jpg>\n\n")
		fmt.Fprintf(os.Stderr, "Applies a magik-style content-aware distortion by liquid-rescaling\n")
		fmt.Fprintf(os.Stderr, "the image to a smaller size, then stretching it back.\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() < 1 {
		flag.Usage()
		os.Exit(1)
	}

	if *cpuprofile != "" {
		f, err := os.Create(*cpuprofile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error creating profile: %v\n", err)
			os.Exit(1)
		}
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}

	inputPath := flag.Arg(0)

	// Load input image
	f, err := os.Open(inputPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()

	img, format, err := image.Decode(f)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error decoding image: %v\n", err)
		os.Exit(1)
	}
	f.Close()

	bounds := img.Bounds()
	origW := bounds.Dx()
	origH := bounds.Dy()

	targetW := int(float64(origW) * *widthMul)
	targetH := int(float64(origH) * *heightMul)
	if targetW < 1 {
		targetW = 1
	}
	if targetH < 1 {
		targetH = 1
	}

	fmt.Fprintf(os.Stderr, "%dx%d -> liquid rescale to %dx%d (scale=%.1f) -> resize back to %dx%d\n",
		origW, origH, targetW, targetH, *scale, origW, origH)

	// Step 1: Liquid rescale to smaller size
	start := time.Now()
	carved, err := lqr.LiquidRescale(img, targetW, targetH, int(*scale), 0)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error during liquid rescale: %v\n", err)
		os.Exit(1)
	}
	carveTime := time.Since(start)

	// Step 2: Resize back to original dimensions with Lanczos (CatmullRom is Go's closest)
	start = time.Now()
	result := image.NewNRGBA(image.Rect(0, 0, origW, origH))
	draw.CatmullRom.Scale(result, result.Bounds(), carved, carved.Bounds(), draw.Over, nil)
	resizeTime := time.Since(start)

	fmt.Fprintf(os.Stderr, "done in %v (carve: %v, resize: %v)\n",
		carveTime+resizeTime, carveTime, resizeTime)

	// Determine output path
	outPath := *output
	if outPath == "" {
		ext := filepath.Ext(inputPath)
		base := strings.TrimSuffix(inputPath, ext)
		outPath = base + "_magik" + ext
	}

	// Write output
	out, err := os.Create(outPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error creating output: %v\n", err)
		os.Exit(1)
	}
	defer out.Close()

	switch strings.ToLower(format) {
	case "jpeg":
		err = jpeg.Encode(out, result, &jpeg.Options{Quality: *quality})
	default:
		err = png.Encode(out, result)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error encoding output: %v\n", err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stderr, "wrote %s\n", outPath)
}
