package layout

import (
	"image/color"
	"strings"
	"testing"
)

const svgPaintExtRect = `<rect id="r" x="8" y="8" width="48" height="24"/>`

// svgPaintExtRectTag returns the serialized rect element, so a check does not
// match the stop colors in the shared defs.
func svgPaintExtRectTag(xml string) string {
	_, rest, _ := strings.Cut(xml, "<rect")
	tag, _, _ := strings.Cut(rest, ">")

	return tag
}

// TestSvgPaintExtFillColorPaints checks that fill-color and fill-image reach
// the rasterizer as the fill attribute, and that an ordinary fill wins.
func TestSvgPaintExtFillColorPaints(t *testing.T) {
	t.Parallel()

	xml, img := svgPaintRender(t, `#r{fill-color:#ff0000}`, svgPaintExtRect)
	if !strings.Contains(xml, `fill="#ff0000"`) {
		t.Fatalf("fill-color not written as fill: %s", xml)
	}

	if got := color.NRGBAModel.Convert(img.At(img.Bounds().Dx()/2, img.Bounds().Dy()/2)).(color.NRGBA); got.R < 200 || got.G > 60 {
		t.Errorf("rect center not red: %+v", got)
	}

	// An ordinary fill beats fill-color.
	xml, _ = svgPaintRender(t, `#r{fill:#00ff00;fill-color:#ff0000}`, svgPaintExtRect)
	if rect := svgPaintExtRectTag(xml); strings.Contains(rect, `#ff0000`) || !strings.Contains(rect, `fill="#00ff00"`) {
		t.Errorf("fill-color overrode fill: %s", rect)
	}

	// fill-image beats fill-color and can name a gradient.
	xml, _ = svgPaintRender(t, `#r{fill-color:#ff0000;fill-image:url(#g)}`, svgPaintExtRect)
	if rect := svgPaintExtRectTag(xml); !strings.Contains(rect, `fill="url(#g)"`) || strings.Contains(rect, `#ff0000`) {
		t.Errorf("fill-image should win over fill-color: %s", rect)
	}

	// An external image cannot paint: fill-color stays.
	xml, _ = svgPaintRender(t, `#r{fill-color:#ff0000;fill-image:url(x.png)}`, svgPaintExtRect)
	if rect := svgPaintExtRectTag(xml); !strings.Contains(rect, `fill="#ff0000"`) {
		t.Errorf("external fill-image should fall back to fill-color: %s", rect)
	}
}

// TestSvgPaintExtStrokeColorPaints checks stroke-color and stroke-image.
func TestSvgPaintExtStrokeColorPaints(t *testing.T) {
	t.Parallel()

	xml, _ := svgPaintRender(t, `#r{stroke-color:#0000ff, #ff0000;stroke-width:2}`, svgPaintExtRect)
	if !strings.Contains(xml, `stroke="#0000ff"`) {
		t.Errorf("first stroke-color not written as stroke: %s", xml)
	}

	xml, _ = svgPaintRender(t, `#r{stroke:#00ff00;stroke-color:#0000ff;stroke-width:2}`, svgPaintExtRect)
	if rect := svgPaintExtRectTag(xml); strings.Contains(rect, `#0000ff`) {
		t.Errorf("stroke-color overrode stroke: %s", rect)
	}

	xml, _ = svgPaintRender(t, `#r{stroke-image:url(#g) none;stroke-width:2}`, svgPaintExtRect)
	if !strings.Contains(xml, `stroke="url(#g) none"`) {
		t.Errorf("stroke-image url paint not written: %s", xml)
	}
}

// TestSvgPaintExtInherits checks that a group's fill-color reaches a child.
func TestSvgPaintExtInherits(t *testing.T) {
	t.Parallel()

	xml, _ := svgPaintRender(t, `#g1{fill-color:#ff0000}`, `<g id="g1">`+svgPaintExtRect+`</g>`)
	if strings.Count(xml, `fill="#ff0000"`) < 1 {
		t.Errorf("fill-color on a group did not reach the shape: %s", xml)
	}
}
