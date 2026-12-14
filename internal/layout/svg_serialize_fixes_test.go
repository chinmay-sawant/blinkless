package layout

import (
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// svgFixSerialize returns the serialized first <svg> of body with the given
// author rules, the payload the rasterizer reads.
func svgFixSerialize(t *testing.T, rules, body string) string {
	t.Helper()

	root := mustParse(t, `<html><body>`+body+`</body></html>`)
	styles := resolveStyles(root, []*css.Stylesheet{sheet(t, `body{margin:0}`+rules)}, "print", 500, 800)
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

func TestSVGGradientOutsideDefsIsWrapped(t *testing.T) {
	t.Parallel()

	out := svgFixSerialize(t, "", `<svg width="10" height="10"><linearGradient id="g"><stop offset="0"/></linearGradient>`+
		`<defs><radialGradient id="r"/></defs></svg>`)

	if !strings.Contains(out, `<defs><linearGradient id="g">`) {
		t.Errorf("loose gradient not wrapped in defs: %s", out)
	}

	if strings.Contains(out, `<defs><defs>`) || strings.Contains(out, `<defs><radialGradient id="r"/></defs></defs>`) {
		t.Errorf("gradient already in defs was wrapped again: %s", out)
	}
}

func TestSVGStylesheetPaintBeatsPresentationAttribute(t *testing.T) {
	t.Parallel()

	out := svgFixSerialize(t, "rect{fill:red;stroke-width:3}",
		`<svg width="10" height="10"><rect width="5" height="5" fill="blue" stroke-width="1"/></svg>`)

	if strings.Contains(out, `fill="blue"`) || !strings.Contains(out, `fill="#ff0000"`) {
		t.Errorf("stylesheet fill did not replace the attribute: %s", out)
	}

	if strings.Contains(out, `stroke-width="1"`) || !strings.Contains(out, `stroke-width="2.25"`) {
		t.Errorf("stylesheet stroke-width did not replace the attribute: %s", out)
	}
}

func TestSVGStylesheetTextAnchorAndShapeRendering(t *testing.T) {
	t.Parallel()

	out := svgFixSerialize(t, "text{text-anchor:middle}rect{shape-rendering:crispEdges}",
		`<svg width="10" height="10"><rect width="5" height="5"/><text x="5" y="5">A</text></svg>`)

	if !strings.Contains(out, `text-anchor="middle"`) || !strings.Contains(out, `shape-rendering="crispEdges"`) {
		t.Errorf("stylesheet text-anchor or shape-rendering not baked: %s", out)
	}
}

func TestSVGInlineGeometryKeepsValidOverLaterBogus(t *testing.T) {
	t.Parallel()

	out := svgFixSerialize(t, "", `<svg width="10" height="10"><circle cx="1" cy="1" r="2" style="cx:7;cx:bogus"/></svg>`)

	if !strings.Contains(out, `cx="7"`) {
		t.Errorf("valid inline cx lost to a later bogus value: %s", out)
	}
}

func TestSVGMarkerShorthandAttributeExpands(t *testing.T) {
	t.Parallel()

	out := svgFixSerialize(t, "", `<svg width="10" height="10"><path d="M0 0 L9 9" marker="url(#m)"/></svg>`)

	for _, prop := range []string{`marker-start="url(#m)"`, `marker-mid="url(#m)"`, `marker-end="url(#m)"`} {
		if !strings.Contains(out, prop) {
			t.Errorf("marker shorthand did not expand to %s: %s", prop, out)
		}
	}
}

func TestMaxSizeShorthandCompetesBySourceOrder(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		rules string
		want  float64
	}{
		{"div{max-width:30pt;max-size:60pt 40pt}", 60},
		{"div{max-size:60pt 40pt;max-width:30pt}", 30},
	} {
		root := mustParse(t, `<html><body><div id="d">x</div></body></html>`)
		styles := resolveStyles(root, []*css.Stylesheet{sheet(t, testCase.rules)}, "print", 500, 800)

		var got float64

		root.Walk(func(node *html.Node) {
			if node.Type == html.ElementNode && node.Attribute("id") == "d" {
				got = styles[node].geometry().MaxWidth
			}
		})

		if got != testCase.want {
			t.Errorf("%s: max-width = %g, want %g", testCase.rules, got, testCase.want)
		}
	}
}
