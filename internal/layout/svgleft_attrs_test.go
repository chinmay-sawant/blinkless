package layout

import (
	"bytes"
	"image/png"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// svgLeftSerialize serializes one svg that holds inner, under a stylesheet.
func svgLeftSerialize(t *testing.T, sheetText, inner string) string {
	t.Helper()

	root := mustParse(t, `<html><body><svg width="64" height="28" viewBox="0 0 64 28" xmlns="http://www.w3.org/2000/svg">`+
		inner+`</svg></body></html>`)
	styles := resolveStyles(root, []*css.Stylesheet{sheet(t, `body{margin:0}`+sheetText)}, "print", 500, 800)
	eng := &engine{styles: styles, scale: 1}

	var svgNode *html.Node

	root.Walk(func(node *html.Node) {
		if svgNode == nil && node.Type == html.ElementNode && node.Name == "svg" {
			svgNode = node
		}
	})

	if svgNode == nil {
		t.Fatal("svg missing")
	}

	return string(eng.serializeInlineSVG(svgNode))
}

// TestSvgLeftoversBakeFromStylesheet: each of the five names reaches the
// serialized SVG from a stylesheet rule, and the same markup without the rule
// does not carry the attribute. The canvas ignores all five, so there is no
// pixel claim.
func TestSvgLeftoversBakeFromStylesheet(t *testing.T) {
	t.Parallel()

	cases := []struct{ name, sheet, inner, attr string }{
		{
			"text-rendering", `text{text-rendering:optimizeSpeed}`,
			`<text x="2" y="12">hi</text>`, `text-rendering="optimizeSpeed"`,
		},
		{
			"glyph-orientation-vertical", `text{glyph-orientation-vertical:90}`,
			`<text x="2" y="12">hi</text>`, `glyph-orientation-vertical="90deg"`,
		},
		{
			"baseline-shift", `tspan{baseline-shift:super}`,
			`<text x="2" y="12">a<tspan>b</tspan></text>`, `baseline-shift="super"`,
		},
		{
			"lighting-color", `feDiffuseLighting{lighting-color:#336699}`,
			`<filter id="f"><feDiffuseLighting/></filter><rect width="4" height="4" filter="url(#f)"/>`,
			`lighting-color="#336699"`,
		},
		{
			"marker-side", `path{marker-side:match-parent}`,
			`<path d="M0 0L10 10"/>`, `marker-side="match-parent"`,
		},
	}

	for _, c := range cases {
		with := svgLeftSerialize(t, c.sheet, c.inner)
		without := svgLeftSerialize(t, "", c.inner)

		if !strings.Contains(with, c.attr) {
			t.Errorf("%s: serialized SVG lacks %s, got %s", c.name, c.attr, with)
		}

		if strings.Contains(without, c.name+"=") {
			t.Errorf("%s: attribute present without the rule: %s", c.name, without)
		}
	}
}

// TestSvgLeftoversInlineNoDuplicate: an inline text-rendering is written once.
func TestSvgLeftoversInlineNoDuplicate(t *testing.T) {
	t.Parallel()

	out := svgLeftSerialize(t, "", `<text x="2" y="12" style="text-rendering:optimizeLegibility">hi</text>`)
	if strings.Count(out, "text-rendering=") != 1 {
		t.Errorf("want one text-rendering attribute, got %s", out)
	}
}

// alpha8 folds one 16-bit RGBA channel to 8 bits. RGBA channels top at
// 0xffff, so the shift already fits uint8; the clamp keeps the conversion
// provably in range for any caller value.
func alpha8(a uint32) uint8 {
	hi := a >> 8
	if hi > 0xff {
		return 0xff
	}

	return uint8(hi)
}

func TestSvgDominantBaselineAndMaskTypeRaster(t *testing.T) {
	t.Parallel()

	textRasterBounds := func(extraStyle string) (int, int) {
		t.Helper()

		res := layoutHTML(t, `<html><body style="margin:0">`+
			`<svg width="80" height="40" viewBox="0 0 80 40" xmlns="http://www.w3.org/2000/svg">`+
			`<text x="10" y="20" font-size="18" font-family="Liberation Sans" style="fill:#000000;`+extraStyle+`">H</text>`+
			`</svg></body></html>`)
		imgs := opsOfKind(res, OpImage)
		if len(imgs) != 1 || len(imgs[0].Image) == 0 {
			t.Fatalf("expected 1 rasterized svg image, got %d", len(imgs))
		}

		img, err := png.Decode(bytes.NewReader(imgs[0].Image))
		if err != nil {
			t.Fatalf("decode png: %v", err)
		}

		bd := img.Bounds()
		minY, maxY := bd.Max.Y, bd.Min.Y-1

		for y := bd.Min.Y; y < bd.Max.Y; y++ {
			for x := bd.Min.X; x < bd.Max.X; x++ {
				_, _, _, a := img.At(x, y).RGBA()
				if a > 0x2000 {
					if y < minY {
						minY = y
					}

					if y > maxY {
						maxY = y
					}
				}
			}
		}

		return minY, maxY
	}

	baseTop, baseBot := textRasterBounds("")
	centTop, centBot := textRasterBounds("dominant-baseline:central;")

	if baseBot <= baseTop || centBot <= centTop {
		t.Fatalf("missing glyph ink: base=(%d,%d) cent=(%d,%d)", baseTop, baseBot, centTop, centBot)
	}

	if centBot <= baseBot+2 {
		t.Errorf("dominant-baseline:central did not shift glyph downward: baseBot=%d centBot=%d", baseBot, centBot)
	}

	maskRightAlpha := func(maskType string) uint8 {
		t.Helper()

		res := layoutHTML(t, `<html><body style="margin:0">`+
			`<svg width="140" height="38" viewBox="0 0 140 38" xmlns="http://www.w3.org/2000/svg">`+
			`<defs><linearGradient id="g" x1="0" x2="1"><stop offset="0" stop-color="#ffffff"/><stop offset="1" stop-color="#333333"/></linearGradient>`+
			`<mask id="k" style="mask-type:`+maskType+`;"><rect width="140" height="38" fill="url(#g)"/></mask></defs>`+
			`<rect width="140" height="38" fill="#1f4b99" mask="url(#k)"/>`+
			`</svg></body></html>`)
		imgs := opsOfKind(res, OpImage)
		if len(imgs) != 1 || len(imgs[0].Image) == 0 {
			t.Fatalf("expected 1 rasterized mask svg image, got %d", len(imgs))
		}

		img, err := png.Decode(bytes.NewReader(imgs[0].Image))
		if err != nil {
			t.Fatalf("decode mask png: %v", err)
		}

		bd := img.Bounds()
		_, _, _, a := img.At(bd.Min.X+130*bd.Dx()/140, bd.Min.Y+bd.Dy()/2).RGBA()

		return alpha8(a)
	}

	alphaRight := maskRightAlpha("alpha")
	lumRight := maskRightAlpha("luminance")

	if alphaRight < 250 {
		t.Errorf("mask-type:alpha right alpha = %d, want >= 250", alphaRight)
	}

	if lumRight > 90 || lumRight < 30 {
		t.Errorf("mask-type:luminance right alpha = %d, want faded (~51, in 30..90)", lumRight)
	}
}
