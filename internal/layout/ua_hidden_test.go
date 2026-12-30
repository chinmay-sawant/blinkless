package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// TestHiddenAttributeAndDialogDisplay checks the display the HTML rendering
// rules give hidden elements and dialogs. All cases share one page, so siblings
// that differ only in the attribute must not share a memoized style.
func TestHiddenAttributeAndDialogDisplay(t *testing.T) {
	t.Parallel()

	root, err := html.Parse(`<html><body>
<div id="plain">a</div>
<div id="hidden" hidden>b</div>
<div id="after">c</div>
<div id="hidden-value" hidden="hidden">d</div>
<div id="found" hidden="until-found">e</div>
<div id="author" class="shown" hidden>f</div>
<input id="input" hidden>
<ul id="list" hidden><li>g</li></ul>
<dialog id="closed">h</dialog>
<dialog id="open" open>i</dialog>
<dialog id="open-hidden" open hidden>j</dialog>
<dialog id="author-dialog" class="shown">k</dialog>
</body></html>`)
	if err != nil {
		t.Fatal(err)
	}

	styles := resolveStyles(root, []*css.Stylesheet{sheet(t, `.shown { display: flex }`)}, "screen", testViewport, 800)
	got := map[string]string{}

	for node, style := range styles {
		if id := node.Attribute("id"); id != "" {
			got[id] = style.Display
		}
	}

	for id, want := range map[string]string{
		"plain":         displayBlock,
		"hidden":        cssDisplayNone,
		"after":         displayBlock,
		"hidden-value":  cssDisplayNone,
		"found":         displayBlock,
		"author":        displayFlex,
		"input":         cssDisplayNone,
		"list":          cssDisplayNone,
		"closed":        cssDisplayNone,
		"open":          displayBlock,
		"open-hidden":   cssDisplayNone,
		"author-dialog": displayFlex,
	} {
		if got[id] != want {
			t.Errorf("#%s display %q, want %q", id, got[id], want)
		}
	}
}
