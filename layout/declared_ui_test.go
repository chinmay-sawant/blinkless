package layout_test

import (
	"fmt"
	"testing"
)

// TestDeclaredUIGrammar pins accept, normalize and reject for the seven
// user-interface properties the engine stores for the host: appearance,
// caret-color, cursor, pointer-events, resize, touch-action and user-select.
func TestDeclaredUIGrammar(t *testing.T) {
	t.Parallel()

	runDeclaredCases(t, []declaredCase{
		{"appearance", "none", "none"},
		{"appearance", "AUTO", "auto"},
		{"appearance", "button", "button"},
		{"appearance", "base-select", "base-select"},
		{"appearance", "bogus", ""},

		{"pointer-events", "none", "none"},
		{"pointer-events", "visiblepainted", "visiblePainted"},
		{"pointer-events", "BOUNDING-BOX", "bounding-box"},
		{"pointer-events", "sometimes", ""},

		{"resize", "both", "both"},
		{"resize", "Vertical", "vertical"},
		{"resize", "block", "block"},
		{"resize", "diagonal", ""},

		{"user-select", "all", "all"},
		{"user-select", "NONE", "none"},
		{"user-select", "contain", "contain"},
		{"user-select", "element", ""},

		{"cursor", "pointer", "pointer"},
		{"cursor", "NOT-ALLOWED", "not-allowed"},
		{"cursor", "url(a.png), auto", "url(a.png), auto"},
		{"cursor", "url(a.png) 2 3, auto", "url(a.png) 2 3, auto"},
		{"cursor", "url(a.png), url(b.png) 4 5, move", "url(a.png), url(b.png) 4 5, move"},
		{"cursor", "url(a.png)", ""},
		{"cursor", "url(a.png) 2, auto", ""},
		{"cursor", "url(a.png) x y, auto", ""},
		{"cursor", "pointer,", ""},
		{"cursor", "hand", ""},

		{"caret-color", "auto", "auto"},
		{"caret-color", "red", "red"},
		{"caret-color", "#f00", "#f00"},
		{"caret-color", "red auto", "red auto"},
		{"caret-color", "red blue", "red blue"},
		{"caret-color", "red blue green", ""},
		{"caret-color", "bogus", ""},

		{"touch-action", "auto", "auto"},
		{"touch-action", "none", "none"},
		{"touch-action", "manipulation", "manipulation"},
		{"touch-action", "pan-x pan-y", "pan-x pan-y"},
		{"touch-action", "pan-y pan-x", "pan-x pan-y"},
		{"touch-action", "pinch-zoom pan-up", "pan-up pinch-zoom"},
		{"touch-action", "pan-x pan-left", ""},
		{"touch-action", "auto pan-x", ""},
		{"touch-action", "bogus", ""},
	})
}

// TestDeclaredUIInheritance checks which of the seven inherit. cursor,
// caret-color and pointer-events do; appearance, resize, touch-action and
// user-select do not.
func TestDeclaredUIInheritance(t *testing.T) {
	t.Parallel()

	page := fmt.Sprintf(`<!DOCTYPE html><html><body>
<div style="%s"><div id="kid">x</div></div></body></html>`,
		"cursor: pointer; caret-color: red; pointer-events: none; "+
			"appearance: none; resize: both; touch-action: none; user-select: none")

	kid := boxByID(t, renderDisplay(t, page, ""), "kid").Declared

	for prop, want := range map[string]string{
		"cursor": "pointer", "caret-color": "red", "pointer-events": "none",
		"appearance": "", "resize": "", "touch-action": "", "user-select": "",
	} {
		if got := kid[prop]; got != want {
			t.Errorf("child %s = %q, want %q", prop, got, want)
		}
	}
}

// TestDeclaredUIKeywordsReset checks inherit, initial and a later bad value.
func TestDeclaredUIKeywordsReset(t *testing.T) {
	t.Parallel()

	runDeclaredCases(t, []declaredCase{
		{"cursor", "initial", ""},
		{"user-select", "unset", ""},
	})

	page := `<!DOCTYPE html><html><body><div style="cursor: pointer">
<div id="a" style="cursor: inherit">x</div>
<div id="b" style="cursor: pointer; cursor: bogus">x</div></div></body></html>`
	display := renderDisplay(t, page, "")

	if got := boxByID(t, display, "a").Declared["cursor"]; got != "pointer" {
		t.Errorf("cursor: inherit = %q, want pointer", got)
	}

	if got := boxByID(t, display, "b").Declared["cursor"]; got != "pointer" {
		t.Errorf("a later invalid cursor must keep the earlier one, got %q", got)
	}
}
