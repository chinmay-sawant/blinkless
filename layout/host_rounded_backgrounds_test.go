package layout_test

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

func makeTestJPEG(t *testing.T, w, h int) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 180, A: 255})
		}
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

// TestHostRoundedBackgroundsKeepsOriginalImageAndSetsRadii verifies that
// HostRoundedBackgrounds passes circular border-radius on OpImage instead of
// decoding and re-encoding a rounded PNG on CPU, including left-flush icons
// inside wider rounded boxes (like Spotify pick cards).
func TestHostRoundedBackgroundsKeepsOriginalImageAndSetsRadii(t *testing.T) {
	t.Parallel()

	rawJPEG := makeTestJPEG(t, 128, 128)
	resolver := func(src string) ([]byte, error) {
		if src == "cover" {
			return rawJPEG, nil
		}

		return nil, os.ErrNotExist
	}

	cases := []struct {
		name  string
		html  string
		wantR [4]bool // which corners should have non-zero radius
	}{
		{
			name:  "full box cover",
			html:  `<div style="width:120px;height:120px;border-radius:10px;background-image:url(cover);background-size:100% 100%;background-repeat:no-repeat"></div>`,
			wantR: [4]bool{true, true, true, true},
		},
		{
			name:  "left-flush icon inside wider rounded box",
			html:  `<div style="width:240px;height:56px;border-radius:8px;background-image:url(cover);background-size:56px 56px;background-repeat:no-repeat"></div>`,
			wantR: [4]bool{true, false, false, true},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			doc, err := html.Parse([]byte(tc.html))
			if err != nil {
				t.Fatal(err)
			}

			styled, err := css.Apply(t.Context(), doc, css.Options{WidthPx: 300, HeightPx: 200, Media: "screen"})
			if err != nil {
				t.Fatal(err)
			}

			disp, err := layout.DisplayListOptions(t.Context(), styled, layout.Options{
				Images:                 resolver,
				HostRoundedBackgrounds: true,
			})
			if err != nil {
				t.Fatal(err)
			}

			var found *layout.DisplayOp
			for i := range disp.Ops {
				if disp.Ops[i].Kind == layout.DisplayOpImage {
					found = &disp.Ops[i]
					break
				}
			}

			if found == nil {
				t.Fatal("expected DisplayOpImage")
			}

			imgBytes, _, _ := found.ImageBytes()
			if !bytes.Equal(imgBytes, rawJPEG) {
				t.Fatalf("HostRoundedBackgrounds re-encoded image: got %d bytes, want original %d-byte JPEG", len(imgBytes), len(rawJPEG))
			}

			if !found.IsJPEG {
				t.Fatal("expected IsJPEG=true on untouched JPEG op")
			}

			gotR := [4]bool{
				found.RadiusTopLeft > 0,
				found.RadiusTopRight > 0,
				found.RadiusBottomRight > 0,
				found.RadiusBottomLeft > 0,
			}
			if gotR != tc.wantR {
				t.Fatalf("radii non-zero = %v, want %v (TL=%.1f TR=%.1f BR=%.1f BL=%.1f)",
					gotR, tc.wantR, found.RadiusTopLeft, found.RadiusTopRight, found.RadiusBottomRight, found.RadiusBottomLeft)
			}
		})
	}
}
