package layout

import (
	"strings"
	"testing"
)

// Space-separated colors and color alpha on SVG fill-color, fill-image,
// stroke-color and stroke-image. The attribute the rasterizer reads is always
// a hex color; the alpha is written as fill-opacity or stroke-opacity.

func TestSvgPaintExtSpaceSyntaxFill(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"rgb(0 255 0)", "hsl(120 100% 50%)", "rgb(0% 100% 0%)", "hsl(120deg 100% 50% / 100%)"} {
		xml, img := svgPaintRender(t, `#r{fill-color:`+value+`}`, svgPaintExtRect)

		rect := svgPaintExtRectTag(xml)
		if !strings.Contains(rect, `fill="#00ff00"`) || strings.Contains(rect, "fill-opacity") {
			t.Errorf("%s: serialized %s, want a plain #00ff00 fill", value, rect)
		}

		if got := svgPaintExtAt(img, 32, 20); got.G < 240 || got.R > 20 || got.B > 20 || got.A < 250 {
			t.Errorf("%s: rect center %+v, want opaque green", value, got)
		}
	}

	// fill-image takes the same syntax.
	xml, img := svgPaintRender(t, `#r{fill-image:rgb(0 0 255)}`, svgPaintExtRect)
	if rect := svgPaintExtRectTag(xml); !strings.Contains(rect, `fill="#0000ff"`) {
		t.Errorf("fill-image rgb(): %s", rect)
	}

	if got := svgPaintExtAt(img, 32, 20); got.B < 240 || got.A < 250 {
		t.Errorf("fill-image rect center %+v, want opaque blue", got)
	}
}

func TestSvgPaintExtFillAlpha(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		value string
		alpha float64
		attr  string
	}{
		{"rgba(255,0,0,.5)", 0.5, `fill-opacity="0.5"`},
		{"rgb(255 0 0 / 50%)", 0.5, `fill-opacity="0.5"`},
		{"hsla(0,100%,50%,.25)", 0.25, `fill-opacity="0.25"`},
		{"#ff000080", 128.0 / 255, `fill-opacity="0.501961"`},
		{"transparent", 0, `fill-opacity="0"`},
	} {
		xml, img := svgPaintRender(t, `#r{fill-color:`+tc.value+`}`, svgPaintExtRect)

		rect := svgPaintExtRectTag(xml)
		if !strings.Contains(rect, `fill="#`) || !strings.Contains(rect, tc.attr) {
			t.Errorf("%s: serialized %s, want %s", tc.value, rect, tc.attr)
		}

		got := svgPaintExtAt(img, 32, 20)
		want := tc.alpha * 255

		if d := float64(got.A) - want; d < -4 || d > 4 {
			t.Errorf("%s: rect center alpha %d, want about %.0f (%+v)", tc.value, got.A, want, got)
		}

		if tc.alpha > 0 && (got.R < 240 || got.G > 20 || got.B > 20) {
			t.Errorf("%s: rect center %+v, want red", tc.value, got)
		}
	}
}

func TestSvgPaintExtStrokeAlpha(t *testing.T) {
	t.Parallel()

	xml, img := svgPaintRender(t, `#r{fill:none;stroke-color:rgb(0 0 255 / 50%);stroke-width:8}`, svgPaintExtRect)

	rect := svgPaintExtRectTag(xml)
	if !strings.Contains(rect, `stroke="#0000ff"`) || !strings.Contains(rect, `stroke-opacity="0.5"`) {
		t.Fatalf("serialized %s, want a #0000ff stroke at 0.5", rect)
	}

	// The stroke runs along the top edge at y = 8; the middle of the rect is
	// unfilled.
	got := svgPaintExtAt(img, 32, 8)
	if got.B < 240 || got.A < 120 || got.A > 136 {
		t.Errorf("stroke pixel %+v, want blue at alpha about 128", got)
	}

	if inside := svgPaintExtAt(img, 32, 20); inside.A != 0 {
		t.Errorf("unfilled center %+v", inside)
	}

	// stroke-image takes the same syntax and alpha.
	xml, _ = svgPaintRender(t, `#r{stroke-image:hsl(120 100% 50% / 25%);stroke-width:4}`, svgPaintExtRect)
	if rect := svgPaintExtRectTag(xml); !strings.Contains(rect, `stroke="#00ff00"`) || !strings.Contains(rect, `stroke-opacity="0.25"`) {
		t.Errorf("stroke-image: %s", rect)
	}
}

func TestSvgPaintExtAlphaWithOpacity(t *testing.T) {
	t.Parallel()

	// An opacity the stylesheet sets multiplies with the color alpha.
	xml, img := svgPaintRender(t, `#r{fill-color:rgba(255,0,0,.5);fill-opacity:.5}`, svgPaintExtRect)
	if rect := svgPaintExtRectTag(xml); !strings.Contains(rect, `fill-opacity="0.25"`) || strings.Count(rect, "fill-opacity") != 1 {
		t.Errorf("stylesheet fill-opacity: %s, want one fill-opacity of 0.25", rect)
	}

	if got := svgPaintExtAt(img, 32, 20); got.A < 60 || got.A > 68 {
		t.Errorf("center alpha %d, want about 64", got.A)
	}

	// An ordinary fill wins over the whole paint, alpha included.
	xml, _ = svgPaintRender(t, `#r{fill:#00ff00;fill-color:rgba(255,0,0,.5)}`, svgPaintExtRect)
	if rect := svgPaintExtRectTag(xml); strings.Contains(rect, "fill-opacity") {
		t.Errorf("ordinary fill still got the color alpha: %s", rect)
	}

	// An opaque color writes no opacity.
	xml, _ = svgPaintRender(t, `#r{fill-color:rgb(255 0 0 / 100%)}`, svgPaintExtRect)
	if rect := svgPaintExtRectTag(xml); strings.Contains(rect, "fill-opacity") {
		t.Errorf("opaque color wrote an opacity: %s", rect)
	}

	// An opacity written on the element itself is left as authored.
	xml, _ = svgPaintRender(t, `#r{fill-color:rgba(255,0,0,.5)}`, `<rect id="r" x="8" y="8" width="48" height="24" style="fill-opacity:0.8"/>`)
	if rect := svgPaintExtRectTag(xml); strings.Count(rect, "fill-opacity") != 1 || !strings.Contains(rect, "0.8") {
		t.Errorf("inline fill-opacity: %s", rect)
	}
}

func TestSvgPaintExtAlphaInherits(t *testing.T) {
	t.Parallel()

	xml, img := svgPaintRender(t, `#g1{fill-color:rgb(0 255 0 / 50%)}`, `<g id="g1">`+svgPaintExtRect+`</g>`)
	if !strings.Contains(xml, `fill="#00ff00"`) || !strings.Contains(xml, `fill-opacity="0.5"`) {
		t.Fatalf("group paint did not reach the shape: %s", xml)
	}

	if got := svgPaintExtAt(img, 32, 20); got.G < 240 || got.A < 120 || got.A > 136 {
		t.Errorf("child pixel %+v, want green at alpha about 128", got)
	}
}
