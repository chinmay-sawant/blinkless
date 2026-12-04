package layout_test

import (
	"fmt"
	"testing"
)

// TestDeclaredScrollGrammar checks that all 34 scroll, scroll-snap,
// overscroll, and scrollbar properties accept valid syntax, normalize cleanly,
// and reject invalid values.
func TestDeclaredScrollGrammar(t *testing.T) {
	t.Parallel()

	good := map[string]string{
		"overflow-anchor":             "none",
		"overscroll-behavior":         "contain none",
		"overscroll-behavior-block":   "chain",
		"overscroll-behavior-inline":  "contain",
		"overscroll-behavior-x":       "none",
		"overscroll-behavior-y":       "auto",
		"scroll-axis-lock":            "none",
		"scroll-behavior":             "smooth",
		"scroll-initial-target":       "nearest",
		"scroll-marker-group":         "tabs before",
		"scroll-margin-block":         "-8px 16px",
		"scroll-margin-block-end":     "12px",
		"scroll-margin-block-start":   "0",
		"scroll-margin-inline":        "4px 8px",
		"scroll-margin-inline-end":    "6px",
		"scroll-margin-inline-start":  "-2px",
		"scroll-padding":              "10px 20px 30px auto",
		"scroll-padding-block":        "8px 12%",
		"scroll-padding-block-end":    "auto",
		"scroll-padding-block-start":  "16px",
		"scroll-padding-bottom":       "5%",
		"scroll-padding-inline":       "0 10px",
		"scroll-padding-inline-end":   "4px",
		"scroll-padding-inline-start": "2px",
		"scroll-padding-left":         "8px",
		"scroll-padding-right":        "auto",
		"scroll-padding-top":          "12px",
		"scroll-snap-align":           "start center",
		"scroll-snap-stop":            "always",
		"scroll-snap-type":            "y mandatory",
		"scroll-target-group":         "auto",
		"scrollbar-color":             "#1e40af #e2e8f0",
		"scrollbar-gutter":            "both-edges stable",
		"scrollbar-width":             "thin",
	}
	want := map[string]string{
		"scroll-marker-group": "before tabs",
		"scrollbar-gutter":    "stable both-edges",
	}

	for prop, value := range good {
		display := renderDisplay(t, `<div id="a">x</div>`, fmt.Sprintf("#a{%s:%s}", prop, value))

		expected := value
		if w, ok := want[prop]; ok {
			expected = w
		}

		if got := boxByID(t, display, "a").Declared[prop]; got != expected {
			t.Errorf("%s: %q declared, got %q want %q", prop, value, got, expected)
		}
	}

	bad := map[string]string{
		"overflow-anchor":     "always",
		"overscroll-behavior": "contain none auto",
		"scroll-behavior":     "instant",
		"scroll-marker-group": "none before",
		"scroll-margin-block": "10%",
		"scroll-padding":      "-4px",
		"scroll-padding-top":  "-1px",
		"scroll-snap-align":   "top",
		"scroll-snap-stop":    "never",
		"scroll-snap-type":    "mandatory",
		"scrollbar-color":     "red",
		"scrollbar-gutter":    "both-edges",
		"scrollbar-width":     "thick",
	}

	for prop, value := range bad {
		display := renderDisplay(t, `<div id="a">x</div>`, fmt.Sprintf("#a{%s:%s}", prop, value))
		if got := boxByID(t, display, "a").Declared[prop]; got != "" {
			t.Errorf("%s: invalid %q was kept as %q", prop, value, got)
		}
	}
}

// TestDeclaredScrollShorthandsAndInheritance checks shorthand expansion for
// overscroll-behavior, scroll-margin-block/inline, and scroll-padding*, plus
// scrollbar-color inheritance.
func TestDeclaredScrollShorthandsAndInheritance(t *testing.T) {
	t.Parallel()

	sheet := `#p{overscroll-behavior:contain none;scroll-margin-block:10px 20px;` +
		`scroll-padding:4px 8px 12px;scrollbar-color:#111 #eee;scrollbar-width:thin}`
	display := renderDisplay(t, `<div id="p"><div id="c">x</div></div>`, sheet)

	p := boxByID(t, display, "p").Declared
	if p["overscroll-behavior-x"] != "contain" || p["overscroll-behavior-y"] != "none" {
		t.Errorf("overscroll-behavior shorthand: x=%q y=%q", p["overscroll-behavior-x"], p["overscroll-behavior-y"])
	}

	if p["scroll-margin-block-start"] != "10px" || p["scroll-margin-block-end"] != "20px" {
		t.Errorf("scroll-margin-block shorthand: start=%q end=%q", p["scroll-margin-block-start"], p["scroll-margin-block-end"])
	}

	if p["scroll-padding-top"] != "4px" || p["scroll-padding-right"] != "8px" ||
		p["scroll-padding-bottom"] != "12px" || p["scroll-padding-left"] != "8px" {
		t.Errorf("scroll-padding 3-value shorthand: %+v", p)
	}

	c := boxByID(t, display, "c").Declared
	if c["scrollbar-color"] != "#111 #eee" {
		t.Errorf("scrollbar-color should inherit, child got %q", c["scrollbar-color"])
	}

	if c["scrollbar-width"] != "" {
		t.Errorf("scrollbar-width should not inherit, child got %q", c["scrollbar-width"])
	}
}
