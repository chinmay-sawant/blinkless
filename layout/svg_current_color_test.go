package layout_test

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// TestInlineSVGCurrentColor checks that currentColor in an inline SVG is the
// element's own CSS color, wherever the paint is declared. The canvas reads
// only literal colors and paints any other as black.
func TestInlineSVGCurrentColor(t *testing.T) {
	t.Parallel()

	const shape = `d="M0 0h20v20H0z"`

	for name, body := range map[string]string{
		"fill attribute":    `<path fill="currentColor" ` + shape + `/>`,
		"lower case":        `<path fill="currentcolor" ` + shape + `/>`,
		"fill on a group":   `<g fill="currentColor"><path ` + shape + `/></g>`,
		"fill in a style":   `<path style="fill:currentColor" ` + shape + `/>`,
		"fill in a sheet":   `<path class="ink" ` + shape + `/>`,
		"stroke attribute":  `<path fill="none" stroke="currentColor" stroke-width="20" d="M0 10h20"/>`,
		"stroke in a style": `<path style="fill:none;stroke:currentColor" stroke-width="20" d="M0 10h20"/>`,
		"use of a symbol": `<symbol id="s" viewBox="0 0 20 20"><path fill="currentColor" ` + shape + `/></symbol>` +
			`<use href="#s" width="20" height="20"/>`,
		"color on the element": `<path class="red" fill="currentColor" ` + shape + `/>`,
		"color on the group":   `<g class="red" fill="currentColor"><path ` + shape + `/></g>`,
		"stop color in a gradient": `<linearGradient id="g"><stop offset="0" stop-color="currentColor"/>` +
			`<stop offset="1" stop-color="currentColor"/></linearGradient><path fill="url(#g)" ` + shape + `/>`,
	} {
		outer := "rgb(200,10,20)"
		if name == "color on the element" || name == "color on the group" {
			outer = "blue"
		}

		red, green, blue := svgCenterColor(t, `<style>body{color:`+outer+`} .red{color:rgb(200,10,20)} .ink{fill:currentColor}</style>`+
			`<svg width="20" height="20" viewBox="0 0 20 20">`+body+`</svg>`)
		if red != 200 || green != 10 || blue != 20 {
			t.Errorf("%s: center is rgb(%d,%d,%d), want rgb(200,10,20)", name, red, green, blue)
		}
	}
}

// TestInlineSVGRootCurrentColor is the form most icon sets use: the paint is on
// the svg element and the shapes inherit it.
func TestInlineSVGRootCurrentColor(t *testing.T) {
	t.Parallel()

	for name, icon := range map[string]string{
		"fill":   `<svg fill="currentColor" width="20" height="20" viewBox="0 0 20 20"><path d="M0 0h20v20H0z"/></svg>`,
		"stroke": `<svg fill="none" stroke="currentColor" stroke-width="20" width="20" height="20" viewBox="0 0 20 20"><path d="M0 10h20"/></svg>`,
	} {
		red, green, blue := svgCenterColor(t, `<p style="color:rgb(200,10,20)">`+icon+`</p>`)
		if red != 200 || green != 10 || blue != 20 {
			t.Errorf("%s: center is rgb(%d,%d,%d), want rgb(200,10,20)", name, red, green, blue)
		}
	}
}

// svgCenterColor returns the color in the middle of the page's only image.
func svgCenterColor(t *testing.T, source string) (red, green, blue uint8) {
	t.Helper()

	display := displayOf(t, "<!DOCTYPE html>"+source)

	for index := range display.Ops {
		op := &display.Ops[index]
		if op.Kind != layout.DisplayOpImage {
			continue
		}

		raw, _, _ := op.ImageBytes()

		picture, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("decode: %v", err)
		}

		bounds := picture.Bounds()
		r, g, b, _ := picture.At((bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2).RGBA()

		return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8) //nolint:gosec // 16-bit channels shifted to 8
	}

	t.Fatal("the page has no image")

	return 0, 0, 0
}
