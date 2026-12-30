package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// TestLogicalAndPhysicalSidesShareTheCascade checks that a logical and a
// physical declaration for the same side compete like any two declarations:
// by importance, specificity and source order, not by name.
func TestLogicalAndPhysicalSidesShareTheCascade(t *testing.T) {
	t.Parallel()

	type sides struct{ left, right float64 } // points

	margin := func(s *ResolvedStyle) sides { return sides{s.MarginLeft, s.MarginRight} }
	padding := func(s *ResolvedStyle) sides { return sides{s.PaddingLeft, s.PaddingRight} }
	inset := func(s *ResolvedStyle) sides { return sides{s.positioning().Left, s.positioning().Right} }

	cases := []struct {
		name  string
		sheet string
		got   func(*ResolvedStyle) sides
		want  sides
	}{
		{"logical more specific", `div { padding-left: 40px } div.a { padding-inline: 8px }`, padding, sides{6, 6}},
		{"physical more specific", `div.a { padding-left: 40px } div { padding-inline: 8px }`, padding, sides{30, 6}},
		{"logical in a later rule", `div { padding: 40px } div { padding-inline-start: 8px }`, padding, sides{6, 30}},
		{"physical in a later rule", `div { padding-inline-start: 8px } div { padding: 40px }`, padding, sides{30, 30}},
		{"logical later in one rule", `div { padding: 40px; padding-inline-start: 8px }`, padding, sides{6, 30}},
		{"physical later in one rule", `div { padding-inline-start: 8px; padding: 40px }`, padding, sides{30, 30}},
		{"invalid physical later", `div { padding-inline: 8px; padding-left: bogus }`, padding, sides{6, 6}},
		{"important logical", `div { padding-inline: 8px !important; padding: 40px }`, padding, sides{6, 6}},
		{"important in one rule", `div { padding-inline: 8px !important; padding: 40px !important }`, padding, sides{30, 30}},
		{"pair after its side", `div { padding-inline-start: 40px; padding-inline: 8px }`, padding, sides{6, 6}},
		{"side after its pair", `div { padding-inline: 8px; padding-inline-start: 40px }`, padding, sides{30, 6}},
		{"right to left", `div { direction: rtl; padding: 40px; padding-inline-start: 8px }`, padding, sides{30, 6}},
		{"vertical block axis", `div { writing-mode: vertical-rl; padding: 40px; padding-block-start: 8px }`, padding, sides{30, 6}},
		{"layers", `@layer a, b; @layer b { div { padding-inline: 8px } } @layer a { div { padding-left: 40px } }`, padding, sides{6, 6}},
		{"margins", `div { margin: 40px; margin-inline-end: 8px }`, margin, sides{30, 6}},
		{"insets", `div { left: 40px; right: 40px; inset-inline-start: 8px }`, inset, sides{6, 30}},
		{"inset shorthand", `div { inset-inline: 8px; inset: 40px }`, inset, sides{30, 30}},
	}

	for _, testCase := range cases {
		style := logicalOrderStyle(t, testCase.sheet, `<div class="a">x</div>`, "div")
		if got := testCase.got(style); got != testCase.want {
			t.Errorf("%s: %s\n left and right %v, want %v", testCase.name, testCase.sheet, got, testCase.want)
		}
	}
}

// TestLogicalOrderInlineStyle checks the order inside a style attribute.
func TestLogicalOrderInlineStyle(t *testing.T) {
	t.Parallel()

	for body, want := range map[string]float64{
		`<div style="margin: 40px; margin-inline-start: 8px">x</div>`: 6,
		`<div style="margin-inline-start: 8px; margin: 40px">x</div>`: 30,
	} {
		if got := logicalOrderStyle(t, `div { margin-left: 1px }`, body, "div").MarginLeft; got != want {
			t.Errorf("%s: left margin %.2fpt, want %.2fpt", body, got, want)
		}
	}
}

// TestLogicalOrderUserAgentList checks that both kinds of author padding beat
// the browser's own padding-inline-start on a list.
func TestLogicalOrderUserAgentList(t *testing.T) {
	t.Parallel()

	for _, declaration := range []string{"padding: 0", "padding-left: 0", "padding-inline: 0", "padding-inline-start: 0"} {
		style := logicalOrderStyle(t, "ul { "+declaration+" }", `<ul><li>x</li></ul>`, "ul")
		if style.PaddingLeft != 0 {
			t.Errorf("%s: left padding %.2fpt, want 0", declaration, style.PaddingLeft)
		}
	}
}

// TestLogicalOrderAll checks that a side set by the all property is not
// written over by a weaker logical one.
func TestLogicalOrderAll(t *testing.T) {
	t.Parallel()

	for declaration, want := range map[string]float64{
		"all: inherit": 15,
		"all: initial": 0,
		"all: inherit; padding-inline-start: 4px": 3,
	} {
		style := logicalOrderStyle(t, `div { padding-left: 20px } p { padding-inline-start: 8px } div p { `+declaration+` }`,
			`<div><p>x</p></div>`, "p")
		if style.PaddingLeft != want {
			t.Errorf("%s: left padding %.2fpt, want %.2fpt", declaration, style.PaddingLeft, want)
		}
	}
}

// TestLogicalOrderAutoMargins checks that the losing side leaves no auto flag.
func TestLogicalOrderAutoMargins(t *testing.T) {
	t.Parallel()

	style := logicalOrderStyle(t, `div { margin: 0 auto; margin-inline-start: 8px }`, `<div>x</div>`, "div")
	if style.MarginLeft != 6 || style.geometry().MarginLeftAuto || !style.geometry().MarginRightAuto {
		t.Errorf("left %.2fpt auto %v, right auto %v; want 6pt, false, true",
			style.MarginLeft, style.geometry().MarginLeftAuto, style.geometry().MarginRightAuto)
	}

	style = logicalOrderStyle(t, `div { margin-left: 8px; margin-inline: auto }`, `<div>x</div>`, "div")
	if !style.geometry().MarginLeftAuto || !style.geometry().MarginRightAuto {
		t.Error("a later margin-inline: auto does not center")
	}
}

func logicalOrderStyle(t *testing.T, sheetText, body, element string) *ResolvedStyle {
	t.Helper()

	root, err := html.Parse(`<html><body>` + body + `</body></html>`)
	if err != nil {
		t.Fatal(err)
	}

	styles := resolveStyles(root, []*css.Stylesheet{sheet(t, sheetText)}, "screen", testViewport, 800)

	return styles[findElementByName(root, element)]
}
