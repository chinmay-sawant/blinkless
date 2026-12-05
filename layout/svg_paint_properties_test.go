package layout_test

import (
	"fmt"
	"testing"
)

// TestSvgPaintPropertiesExport checks that each of the 20 fill and stroke
// extension properties reaches Box.Declared in canonical form, inherits, and
// drops an invalid value.
func TestSvgPaintPropertiesExport(t *testing.T) {
	t.Parallel()

	good := map[string]string{
		"fill-break":          "clone",
		"fill-color":          "#FF0000",
		"fill-image":          "url(#a), none",
		"fill-origin":         "stroke-box",
		"fill-position":       "left 10px top 20%",
		"fill-repeat":         "no-repeat",
		"fill-size":           "cover",
		"stroke-align":        "inset",
		"stroke-alignment":    "outer",
		"stroke-break":        "slice",
		"stroke-color":        "red, blue",
		"stroke-dash-corner":  "4px",
		"stroke-dash-justify": "dashes stretch",
		"stroke-dashadjust":   "compress gaps",
		"stroke-dashcorner":   "none",
		"stroke-image":        "url(#a) red",
		"stroke-origin":       "match-parent",
		"stroke-position":     "center",
		"stroke-repeat":       "repeat space",
		"stroke-size":         "10px auto",
	}
	want := map[string]string{
		"fill-color":          "#ff0000",
		"stroke-dash-justify": "stretch dashes",
	}

	for prop, value := range good {
		display := renderDisplay(t, `<div id="a"><div id="b">x</div></div>`, fmt.Sprintf("#a{%s:%s}", prop, value))

		expected := value
		if w, ok := want[prop]; ok {
			expected = w
		}

		if got := boxByID(t, display, "a").Declared[prop]; got != expected {
			t.Errorf("%s: %q declared, got %q want %q", prop, value, got, expected)
		}

		if got := boxByID(t, display, "b").Declared[prop]; got != expected {
			t.Errorf("%s should inherit, child has %q", prop, got)
		}
	}

	bad := map[string]string{
		"fill-break":          "fill",
		"fill-color":          "notacolor",
		"fill-image":          "url(#a",
		"fill-position":       "left bogus",
		"fill-repeat":         "repeat-x repeat",
		"fill-size":           "-5px",
		"stroke-align":        "outer",
		"stroke-alignment":    "outset",
		"stroke-color":        "red,,blue",
		"stroke-dash-corner":  "10%",
		"stroke-dash-justify": "stretch compress",
		"stroke-dashadjust":   "dashes",
	}

	for prop, value := range bad {
		display := renderDisplay(t, `<div id="a">x</div>`, fmt.Sprintf("#a{%s:%s}", prop, value))
		if got := boxByID(t, display, "a").Declared[prop]; got != "" {
			t.Errorf("%s: invalid %q was kept as %q", prop, value, got)
		}
	}
}
