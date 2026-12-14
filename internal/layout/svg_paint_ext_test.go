package layout

import (
	"image"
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

// svgPaintExtAt returns the pixel at a logical position of the 64x40 test svg.
func svgPaintExtAt(img image.Image, x, y float64) color.NRGBA {
	b := img.Bounds()
	px := b.Min.X + int(x*float64(b.Dx())/64)
	py := b.Min.Y + int(y*float64(b.Dy())/40)

	return color.NRGBAModel.Convert(img.At(px, py)).(color.NRGBA)
}

func svgPaintExtPainted(img image.Image, x, y float64) bool { return svgPaintExtAt(img, x, y).A > 128 }

// TestSvgPaintExtShapingAttrs checks that the shaping longhands reach the
// serialized shape as attributes, with the spec spellings mapped.
func TestSvgPaintExtShapingAttrs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, css string
		want      []string
		absent    []string
	}{
		{"alignment", `#r{stroke-alignment:inner}`, []string{`stroke-alignment="inner"`}, nil},
		{"align inset", `#r{stroke-align:inset}`, []string{`stroke-alignment="inner"`}, nil},
		{"align outset", `#r{stroke-align:outset}`, []string{`stroke-alignment="outer"`}, nil},
		{"align center wins", `#r{stroke-alignment:inner;stroke-align:center}`, nil, []string{`stroke-alignment`}},
		{"center", `#r{stroke-alignment:center}`, nil, []string{`stroke-alignment`}},
		{"justify", `#r{stroke-dash-justify:stretch gaps}`, []string{`stroke-dash-justify="stretch gaps"`}, nil},
		{"dashadjust", `#r{stroke-dashadjust:compress}`, []string{`stroke-dash-justify="compress"`}, nil},
		{"justify none", `#r{stroke-dash-justify:none;stroke-dashadjust:stretch}`, nil, []string{`stroke-dash-justify`}},
		{"corner", `#r{stroke-dash-corner:3px}`, []string{`stroke-dash-corner="3px"`}, nil},
		{"dashcorner", `#r{stroke-dashcorner:2px}`, []string{`stroke-dash-corner="2px"`}, nil},
		{"corner none", `#r{stroke-dash-corner:none}`, nil, []string{`stroke-dash-corner`}},
		{"tiles", `#r{fill-repeat:space;fill-size:10px 12px;fill-position:center;fill-origin:stroke-box}`,
			[]string{`fill-repeat="space"`, `fill-size="10px 12px"`, `fill-position="center"`, `fill-origin="stroke-box"`}, nil},
		{"stroke tiles", `#r{stroke-repeat:no-repeat;stroke-size:8px}`, []string{`stroke-repeat="no-repeat"`, `stroke-size="8px"`}, nil},
		{"first layer only", `#r{fill-size:10px 12px, 5px}`, []string{`fill-size="10px 12px"`}, []string{`5px`}},
		{"break is not written on a shape", `#r{fill-break:slice;stroke-break:clone}`, nil, []string{`fill-break`, `stroke-break`}},
	}

	for _, tc := range cases {
		xml, _ := svgPaintRender(t, tc.css, svgPaintExtRect)
		tag := svgPaintExtRectTag(xml)

		for _, want := range tc.want {
			if !strings.Contains(tag, want) {
				t.Errorf("%s: %q missing from %s", tc.name, want, tag)
			}
		}

		for _, absent := range tc.absent {
			if strings.Contains(tag, absent) {
				t.Errorf("%s: %q should be absent from %s", tc.name, absent, tag)
			}
		}
	}

	// A group's value reaches its shape.
	xml, _ := svgPaintRender(t, `#g1{stroke-alignment:outer}`, `<g id="g1">`+svgPaintExtRect+`</g>`)
	if !strings.Contains(svgPaintExtRectTag(xml), `stroke-alignment="outer"`) {
		t.Errorf("group stroke-alignment did not reach the rect: %s", xml)
	}
}

// TestSvgPaintExtStrokeAlignmentPaints rasterizes a stroked rect through the
// whole path: the stylesheet value must move the stroke across the edge.
func TestSvgPaintExtStrokeAlignmentPaints(t *testing.T) {
	t.Parallel()

	// A 48x24 rect at (8,8) with a 6 wide stroke: the left edge is x=8.
	base := `#r{fill:none;stroke:#cc0000;stroke-width:6;`

	for _, tc := range []struct {
		decl                 string
		outside, inside, mid bool // painted at x=6 (2 outside), x=10 (2 inside), x=32 (middle)
	}{
		{"", true, true, false},
		{"stroke-alignment:inner", false, true, false},
		{"stroke-align:inset", false, true, false},
		{"stroke-alignment:outer", true, false, false},
		{"stroke-align:outset", true, false, false},
	} {
		_, img := svgPaintRender(t, base+tc.decl+`}`, svgPaintExtRect)

		got := [3]bool{svgPaintExtPainted(img, 6, 20), svgPaintExtPainted(img, 10, 20), svgPaintExtPainted(img, 32, 20)}
		if want := [3]bool{tc.outside, tc.inside, tc.mid}; got != want {
			t.Errorf("%q: painted at x=6,10,32 = %v, want %v", tc.decl, got, want)
		}
	}
}

// TestSvgPaintExtDashJustifyPaints fits a dashed line through the stylesheet.
func TestSvgPaintExtDashJustifyPaints(t *testing.T) {
	t.Parallel()

	const line = `<path id="r" d="M4 20 H60" fill="none" stroke="#000000" stroke-width="1" stroke-dasharray="6 3"/>`

	// Base dashes: 4-10, 13-19, 22-28 ... Stretching the gaps gives a period
	// of 10: dashes at 4-10, 14-20 ... 54-60.
	_, base := svgPaintRender(t, `#r{x:0}`, line)
	_, fitted := svgPaintRender(t, `#r{stroke-dash-justify:stretch gaps}`, line)
	_, alias := svgPaintRender(t, `#r{stroke-dashadjust:stretch gaps}`, line)

	if svgPaintExtPainted(base, 19.5, 20) || !svgPaintExtPainted(fitted, 19.5, 20) {
		t.Error("19.5 sits in a base gap and in a stretched dash")
	}

	if svgPaintExtPainted(base, 56.5, 20) || !svgPaintExtPainted(fitted, 56.5, 20) {
		t.Error("56.5 sits in a base gap and in the last stretched dash")
	}

	if svgPaintPixelsOf(alias) != svgPaintPixelsOf(fitted) {
		t.Error("stroke-dashadjust and stroke-dash-justify should paint the same dashes")
	}
}

// TestSvgPaintExtDashCornerPaints covers a corner in a gap through the
// stylesheet. The rect is 40x20 at (8,8) with dashes "2 10".
func TestSvgPaintExtDashCornerPaints(t *testing.T) {
	t.Parallel()

	const rect = `<rect id="r" x="8" y="8" width="40" height="20" fill="none" stroke="#000000" stroke-width="1" ` +
		`stroke-dasharray="2 10"/>`

	_, base := svgPaintRender(t, `#r{x:0}`, rect)
	_, six := svgPaintRender(t, `#r{stroke-dash-corner:6px}`, rect)
	_, alias := svgPaintRender(t, `#r{stroke-dashcorner:6px}`, rect)

	// A 6px dash is centered on the vertex: 3px along each side.
	for _, pt := range [][2]float64{{48, 8}, {46, 8}, {48, 10}} {
		if svgPaintExtPainted(base, pt[0], pt[1]) || !svgPaintExtPainted(six, pt[0], pt[1]) || !svgPaintExtPainted(alias, pt[0], pt[1]) {
			t.Errorf("corner point %v painted: base %v, 6px %v, alias %v; want false, true, true",
				pt, svgPaintExtPainted(base, pt[0], pt[1]), svgPaintExtPainted(six, pt[0], pt[1]), svgPaintExtPainted(alias, pt[0], pt[1]))
		}
	}
}

func svgPaintPixelsOf(img image.Image) int {
	n := 0
	b := img.Bounds()

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a>>8 >= 128 {
				n++
			}
		}
	}

	return n
}

// TestSvgPaintExtGradientTilesPaint repeats a fill-image gradient. The rect is
// 48x24 at (8,8); the gradient runs red to blue left to right.
func TestSvgPaintExtGradientTilesPaint(t *testing.T) {
	t.Parallel()

	red := func(img image.Image, x float64) bool {
		c := svgPaintExtAt(img, x, 20)
		return c.A > 128 && int(c.R) > int(c.B)+60
	}
	blue := func(img image.Image, x float64) bool {
		c := svgPaintExtAt(img, x, 20)
		return c.A > 128 && int(c.B) > int(c.R)+60
	}

	_, plain := svgPaintRender(t, `#r{fill-image:url(#g)}`, svgPaintExtRect)
	if !red(plain, 10) || !blue(plain, 54) || blue(plain, 24) {
		t.Fatal("untiled fill-image should run red to blue once")
	}

	// Tiles 12 wide start at 8, 20, 32, 44.
	_, tiled := svgPaintRender(t, `#r{fill-image:url(#g);fill-size:12px 24px}`, svgPaintExtRect)
	for _, start := range []float64{8, 20, 32, 44} {
		if !red(tiled, start+1) || !blue(tiled, start+11) {
			t.Errorf("tile at %g should run red to blue", start)
		}
	}

	_, once := svgPaintRender(t, `#r{fill-image:url(#g);fill-size:24px 24px;fill-repeat:no-repeat;fill-position:right}`, svgPaintExtRect)
	if svgPaintExtPainted(once, 20, 20) || !red(once, 33) || !blue(once, 54) {
		t.Error("no-repeat at the right: empty on the left half, one tile from x=32")
	}

	// A color fill has nothing to repeat: the same picture with and without.
	_, flat := svgPaintRender(t, `#r{fill:#00aa00}`, svgPaintExtRect)
	_, flatTiled := svgPaintRender(t, `#r{fill:#00aa00;fill-size:12px 24px;fill-repeat:space}`, svgPaintExtRect)

	if svgPaintPixelsOf(flat) != svgPaintPixelsOf(flatTiled) {
		t.Error("tiling properties changed a color fill")
	}
}

// TestSvgPaintExtStrokeImageTiles repeats a stroke-image gradient on a closed shape.
func TestSvgPaintExtStrokeImageTiles(t *testing.T) {
	t.Parallel()

	_, img := svgPaintRender(t,
		`#r{fill:none;stroke-image:url(#g);stroke-width:6;stroke-size:12px 12px}`, svgPaintExtRect)

	// The top edge spans y 5-11 and x 5-59; 12 wide tiles start at 8, 20, 32, 44 (and 56, and -4).
	c := svgPaintExtAt(img, 21, 8)
	d := svgPaintExtAt(img, 31, 8)

	if !(int(c.R) > int(c.B)+60 && int(d.B) > int(d.R)+60) {
		t.Errorf("tile at 20: start %+v should be red, end %+v blue", c, d)
	}
}

// TestSvgPaintExtShapingInlineStyle: a longhand in the element's own style
// attribute reaches the shape too, not only a stylesheet rule.
func TestSvgPaintExtShapingInlineStyle(t *testing.T) {
	t.Parallel()

	for _, style := range []string{
		"stroke-alignment:inner", "stroke-dash-corner:3px", "stroke-dash-justify:stretch", "fill-repeat:space", "stroke-size:9px",
	} {
		name, _, _ := strings.Cut(style, ":")
		xml, _ := svgPaintRender(t, `body{margin:0}`, `<rect x="8" y="8" width="48" height="24" style="`+style+`"/>`)

		if !strings.Contains(svgPaintExtRectTag(xml), name+"=") {
			t.Errorf("inline %s did not reach the shape: %s", style, xml)
		}
	}
}

// TestSvgPaintExtCSSGradientPaints: a CSS linear-gradient() or radial-gradient()
// in stroke-image or fill-image paints the shape, and an inline style
// stroke:url(#g) or fill:url(#g) paints too.
func TestSvgPaintExtCSSGradientPaints(t *testing.T) {
	t.Parallel()

	redToBlue := func(img image.Image, x, y float64) (bool, bool) {
		c := svgPaintExtAt(img, x, y)
		return c.A > 128 && int(c.R) > int(c.B)+60, c.A > 128 && int(c.B) > int(c.R)+60
	}

	// Stroke on the top edge, y 5-11: red on the left, blue on the right.
	xml, img := svgPaintRender(t,
		`#r{fill:none;stroke-width:6;stroke-image:linear-gradient(90deg,#ff0000,#0000ff)}`, svgPaintExtRect)
	left, _ := redToBlue(img, 12, 8)
	_, right := redToBlue(img, 52, 8)

	if !left || !right {
		t.Errorf("linear-gradient stroke-image: left red=%v right blue=%v\n%s", left, right, xml)
	}

	_, img = svgPaintRender(t, `#r{fill-image:radial-gradient(circle,#ff0000,#0000ff)}`, svgPaintExtRect)
	centre, _ := redToBlue(img, 32, 20)
	_, edge := redToBlue(img, 10, 10)

	if !centre || !edge {
		t.Errorf("radial-gradient fill-image: centre red=%v corner blue=%v", centre, edge)
	}

	_, img = svgPaintRender(t, `body{margin:0}`,
		`<rect x="8" y="8" width="48" height="24" style="fill:none;stroke:url(#g);stroke-width:6"/>`)
	left, _ = redToBlue(img, 12, 8)
	_, right = redToBlue(img, 52, 8)

	if !left || !right {
		t.Errorf("inline style stroke:url(#g): left red=%v right blue=%v", left, right)
	}

	_, img = svgPaintRender(t, `body{margin:0}`, `<rect x="8" y="8" width="48" height="24" style="fill:url(#g)"/>`)
	left, _ = redToBlue(img, 12, 20)
	_, right = redToBlue(img, 52, 20)

	if !left || !right {
		t.Errorf("inline style fill:url(#g): left red=%v right blue=%v", left, right)
	}
}
