package svg

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"math"
	"strings"
	"testing"
	"time"
)

// emulateTagsForTest takes the canvas semaphore because emulateTags can reach
// canvas Path.Settle, which keeps mutable package-level state.
func emulateTagsForTest(data []byte) []byte {
	canvasSem <- struct{}{}
	defer unlockCanvas()

	return emulateTags(data)
}

func TestRasterizeContextStopsWaitingForMutex(t *testing.T) {
	canvasSem <- struct{}{}
	t.Cleanup(unlockCanvas)

	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
	t.Cleanup(cancel)

	started := time.Now()
	src := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"/>`)
	png, width, height, err := RasterizeContext(ctx, src, 16)

	if err == nil || png != nil || width != 0 || height != 0 {
		t.Fatal("rasterize waited for a held mutex")
	}

	if time.Since(started) > time.Second {
		t.Fatal("mutex wait ignored the caller deadline")
	}
}

func TestRasterizeContextNilContext(t *testing.T) {
	t.Parallel()

	//nolint:staticcheck // a nil context is exactly what this test passes
	_, _, _, err := RasterizeContext(nil, []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 16)
	if !errors.Is(err, ErrNilContext) {
		t.Fatalf("error = %v, want ErrNilContext", err)
	}
}

func TestLockCanvasCancelWakesImmediately(t *testing.T) {
	canvasSem <- struct{}{}
	t.Cleanup(unlockCanvas)

	ctx, cancel := context.WithCancel(t.Context())
	errc := make(chan error, 1)

	go func() { errc <- lockCanvas(ctx) }()

	time.Sleep(20 * time.Millisecond)

	started := time.Now()

	cancel()

	err := <-errc
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}

	if time.Since(started) > 500*time.Millisecond {
		t.Fatal("cancellation woke the waiter slowly")
	}
}

func TestEmulateTagsStopsAtTagCap(t *testing.T) {
	t.Parallel()

	var body bytes.Buffer

	body.WriteString(`<svg fill-rule="evenodd">`)

	for range maxEmulateTags + 2 {
		body.WriteString(`<rect fill-rule="evenodd"/>`)
	}

	body.WriteString(`</svg>`)

	if emulateTagsForTest(body.Bytes()) != nil {
		t.Fatal("tag cap still rewrote the document")
	}
}

func TestCanvasDPMMBoundsBothAxes(t *testing.T) {
	t.Parallel()

	for _, dims := range [][4]float64{{10, 1000000, 100, 100}, {1000000, 10, 100, 200}} {
		dpmm := canvasDPMM(dims[0], dims[1], int(dims[2]), int(dims[3]))
		if dims[0]*dpmm > dims[2]+1e-6 || dims[1]*dpmm > dims[3]+1e-6 {
			t.Fatalf("canvasDPMM%v = %v exceeds target bounds", dims, dpmm)
		}
	}
}

func TestRasterizeMismatchedAspectRatioBounded(t *testing.T) {
	t.Parallel()

	src := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1" height="100000" viewBox="0 0 100 100">` +
		`<rect width="100" height="100"/></svg>`)
	data, _, _, err := Rasterize(src, math.MaxInt)
	// Extreme canvas aspect ratios can round the short edge to zero. Either
	// a bounded raster or a structured error is acceptable.
	if errors.Is(err, errCanvasZeroPixel) {
		return
	}

	if err != nil {
		t.Fatalf("Rasterize returned unexpected error: %v", err)
	}

	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode raster dimensions: %v", err)
	}

	if config.Width > maxRasterSide || config.Height > maxRasterSide ||
		int64(config.Width)*int64(config.Height) > maxRasterSide*maxRasterSide {
		t.Fatalf("raster dimensions %dx%d exceed pixel budget", config.Width, config.Height)
	}
}

// TestEmulateScansStayLinearOnRepeatedAngleBrackets checks that a long run of
// '<' closed by one '>' is scanned once, not once per '<'.
func TestEmulateScansStayLinearOnRepeatedAngleBrackets(t *testing.T) {
	t.Parallel()

	const runs = 200000

	data := []byte("<svg>polygon" + strings.Repeat("<", runs) + ">")
	started := time.Now()

	if got := emulatePresentationForTest(data); !bytes.Equal(got, data) {
		t.Fatal("emulatePresentation changed an input with no rewritable tag")
	}

	if emulateTagsForTest(data) != nil {
		t.Fatal("emulateTags rewrote an input with no rewritable tag")
	}

	if got := emulateCollectFloods(append([]byte("<filter>feFlood"), data...)); len(got) != 0 {
		t.Fatalf("floods = %v, want none", got)
	}

	if got := emulateCollectClips(append([]byte("<clipPath>"), data...)); len(got) != 0 {
		t.Fatalf("clips = %v, want none", got)
	}

	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("tag scans took %v on %d repeated '<'", elapsed, runs)
	}
}

// TestEmulateTagsRewritesAfterSkippedTag checks that moving past an unmodified
// tag still reaches a later qualifying tag.
func TestEmulateTagsRewritesAfterSkippedTag(t *testing.T) {
	t.Parallel()

	data := []byte(`<svg><g id="a"><path d="M60 5 L95 75 L10 30 L110 30 L25 75 Z" fill-rule="evenodd"/></g></svg>`)

	got := emulateTagsForTest(data)
	if got == nil {
		t.Fatal("emulateTags left a qualifying path untouched")
	}
}

func TestRasterizeMemoHitsForRewrittenSVG(t *testing.T) {
	t.Parallel()

	// Contains a <text> element so outlineSVGText/stripSVGTextElements rewrites data.
	src := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect width="80" height="40" fill="#eee"/><text x="10" y="25" font-size="14">Memo</text></svg>`)

	png1, w1, h1, err := Rasterize(src, 128)
	if err != nil {
		t.Fatalf("first Rasterize: %v", err)
	}

	memoPNG, memoW, memoH, ok := memoizedRaster(src, 128)
	if !ok {
		t.Fatal("memoizedRaster missed for rewritten SVG input")
	}

	if !bytes.Equal(memoPNG, png1) || memoW != w1 || memoH != h1 {
		t.Fatalf("memo entry mismatch: got (%d bytes, %v, %v), want (%d bytes, %v, %v)",
			len(memoPNG), memoW, memoH, len(png1), w1, h1)
	}
}

func TestStripAndOutlineHandleNamespacedSVGText(t *testing.T) {
	t.Parallel()

	src := []byte(`<svg:svg xmlns:svg="http://www.w3.org/2000/svg" width="100" height="40"><svg:rect width="100" height="40" fill="#fff"/><svg:text x="10" y="25" font-size="14">Hello<svg:tspan dx="4">World</svg:tspan></svg:text></svg:svg>`)

	stripped := stripSVGTextElements(src)
	if bytes.Contains(stripped, []byte("Hello")) || bytes.Contains(stripped, []byte("svg:text")) || bytes.Contains(stripped, []byte("svg:tspan")) {
		t.Fatalf("stripSVGTextElements did not remove namespaced text: %s", stripped)
	}

	outlined := outlineSVGText(src)
	if bytes.Contains(outlined, []byte("svg:text")) {
		t.Fatalf("outlineSVGText did not rewrite namespaced text: %s", outlined)
	}
}
