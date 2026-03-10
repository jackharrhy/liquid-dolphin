package main

import (
	"bytes"
	"embed"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/jackharrhy/liquid-dolphin/lqr"
	"golang.org/x/image/draw"
)

//go:embed index.html
var static embed.FS

type magikResponse struct {
	Before    string  `json:"before"`
	After     string  `json:"after"`
	OrigW     int     `json:"origW"`
	OrigH     int     `json:"origH"`
	CarvedW   int     `json:"carvedW"`
	CarvedH   int     `json:"carvedH"`
	CarveMs   float64 `json:"carveMs"`
	ResizeMs  float64 `json:"resizeMs"`
	TotalMs   float64 `json:"totalMs"`
	WidthMul  float64 `json:"widthMul"`
	HeightMul float64 `json:"heightMul"`
	DeltaX    int     `json:"deltaX"`
	Rigidity  float64 `json:"rigidity"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func parseFloat(r *http.Request, key string, def float64) float64 {
	s := r.FormValue(key)
	if s == "" {
		return def
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return def
	}
	return v
}

func parseInt(r *http.Request, key string, def int) int {
	s := r.FormValue(key)
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return v
}

func handleMagik(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// 32MB max
	r.ParseMultipartForm(32 << 20)

	file, _, err := r.FormFile("image")
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(errorResponse{Error: "no image provided"})
		return
	}
	defer file.Close()

	widthMul := parseFloat(r, "widthMul", 0.5)
	heightMul := parseFloat(r, "heightMul", 0.5)
	deltaX := parseInt(r, "deltaX", 1)
	rigidity := parseFloat(r, "rigidity", 0)

	// Clamp
	if widthMul <= 0 || widthMul > 2 {
		widthMul = 0.5
	}
	if heightMul <= 0 || heightMul > 2 {
		heightMul = 0.5
	}
	if deltaX < 0 {
		deltaX = 0
	}
	if deltaX > 100 {
		deltaX = 100
	}
	if rigidity < 0 {
		rigidity = 0
	}

	// Decode input image
	img, _, err := image.Decode(file)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(errorResponse{Error: "failed to decode image: " + err.Error()})
		return
	}

	bounds := img.Bounds()
	origW := bounds.Dx()
	origH := bounds.Dy()

	// Encode "before" as JPEG
	var beforeBuf bytes.Buffer
	jpeg.Encode(&beforeBuf, img, &jpeg.Options{Quality: 90})
	beforeB64 := base64.StdEncoding.EncodeToString(beforeBuf.Bytes())

	targetW := int(float64(origW) * widthMul)
	targetH := int(float64(origH) * heightMul)
	if targetW < 1 {
		targetW = 1
	}
	if targetH < 1 {
		targetH = 1
	}

	// Step 1: Liquid rescale
	carveStart := time.Now()
	carved, err := lqr.LiquidRescale(img, targetW, targetH, deltaX, float32(rigidity))
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(errorResponse{Error: "liquid rescale failed: " + err.Error()})
		return
	}
	carveTime := time.Since(carveStart)

	carvedBounds := carved.Bounds()

	// Step 2: Resize back to original dimensions
	resizeStart := time.Now()
	result := image.NewNRGBA(image.Rect(0, 0, origW, origH))
	draw.CatmullRom.Scale(result, result.Bounds(), carved, carved.Bounds(), draw.Over, nil)
	resizeTime := time.Since(resizeStart)

	// Encode "after" as JPEG
	var afterBuf bytes.Buffer
	jpeg.Encode(&afterBuf, result, &jpeg.Options{Quality: 90})
	afterB64 := base64.StdEncoding.EncodeToString(afterBuf.Bytes())

	totalMs := float64(carveTime+resizeTime) / float64(time.Millisecond)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(magikResponse{
		Before:    beforeB64,
		After:     afterB64,
		OrigW:     origW,
		OrigH:     origH,
		CarvedW:   carvedBounds.Dx(),
		CarvedH:   carvedBounds.Dy(),
		CarveMs:   float64(carveTime) / float64(time.Millisecond),
		ResizeMs:  float64(resizeTime) / float64(time.Millisecond),
		TotalMs:   totalMs,
		WidthMul:  widthMul,
		HeightMul: heightMul,
		DeltaX:    deltaX,
		Rigidity:  rigidity,
	})

	log.Printf("%dx%d -> %dx%d -> %dx%d in %.0fms (carve: %.0fms, resize: %.0fms)",
		origW, origH, carvedBounds.Dx(), carvedBounds.Dy(), origW, origH,
		totalMs,
		float64(carveTime)/float64(time.Millisecond),
		float64(resizeTime)/float64(time.Millisecond),
	)
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	http.Handle("/", http.FileServer(http.FS(static)))
	http.HandleFunc("/api/magik", handleMagik)

	fmt.Printf("lqdol-web listening on %s\n", *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
