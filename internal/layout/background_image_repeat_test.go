package layout

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// TestBackgroundRepeatKeepsTileImagesAfterEdgeCrop pins the shared-payload bug:
// tileBackgroundRepeat shallow-copies baseOp, so cropping the clipped edge tile
// used to mutate the shared opExtra image and turn every tile into the same
// 1x1 transparent crop. The interior tiles must still carry the full gradient.
func TestBackgroundRepeatKeepsTileImagesAfterEdgeCrop(t *testing.T) {
	t.Parallel()

	sheet, err := css.Parse(`
.box {
  width: 40pt; height: 40pt;
  border: 1pt solid #12263f;
  background-color: #dbeafe;
  background-image: radial-gradient(circle, #e4572e 5px, transparent 6px);
  background-size: 20pt 20pt;
  background-repeat: repeat;
}
`)
	if err != nil {
		t.Fatal(err)
	}

	root, err := html.Parse(`<html><body><div class="box"></div></body></html>`)
	if err != nil {
		t.Fatal(err)
	}

	result, err := Layout(root, Options{
		Width: 200, Height: 200, Background: true,
		Sheets: []*css.Stylesheet{sheet},
	})
	if err != nil {
		t.Fatal(err)
	}

	tiles := 0
	fullTiles := 0
	extras := map[*opExtra]struct{}{}
	for _, op := range result.Ops {
		if op.Kind != OpImage || !op.IsBackground {
			continue
		}

		tiles++

		if op.opExtra != nil && op.opExtra != emptyExtra {
			if _, dup := extras[op.opExtra]; dup {
				t.Fatalf("tile %d shares its opExtra with another tile", tiles)
			}

			extras[op.opExtra] = struct{}{}
		}

		data, _, _ := op.ImageBytes()
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("tile image does not decode: %v", err)
		}

		if cfg.Width > 1 && cfg.Height > 1 {
			fullTiles++
		}
	}

	if tiles < 4 {
		t.Fatalf("background tiles = %d, want repeated grid", tiles)
	}

	if fullTiles == 0 {
		t.Fatalf("all %d tiles carry a 1x1 crop, want full gradient tiles", tiles)
	}
}

// BenchmarkBackgroundRepeatRadialGradient measures a page of repeated
// gradient tiles, including edge tile cropping and per-tile extra slab setup.
func BenchmarkBackgroundRepeatRadialGradient(b *testing.B) {
	sheet, err := css.Parse(`
.box {
  width: 100pt; height: 40pt;
  border: 1pt solid #12263f;
  background-color: #dbeafe;
  background-image: radial-gradient(circle, #e4572e 3px, transparent 4px);
  background-size: 20pt 20pt;
  background-repeat: repeat;
}
`)
	if err != nil {
		b.Fatal(err)
	}

	var body string
	for range 20 {
		body += `<div class="box"></div>`
	}

	source := `<html><body>` + body + `</body></html>`
	opts := Options{Width: 800, Height: 600, Background: true, Sheets: []*css.Stylesheet{sheet}}

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		root, err := html.Parse(source)
		if err != nil {
			b.Fatal(err)
		}

		if _, err := Layout(root, opts); err != nil {
			b.Fatal(err)
		}
	}
}
