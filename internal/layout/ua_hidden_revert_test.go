package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// TestDisplayRevertKeepsHidden checks that display: revert goes back to the
// user-agent display: none of a hidden element and of a closed dialog.
func TestDisplayRevertKeepsHidden(t *testing.T) {
	t.Parallel()

	for element, body := range map[string]string{
		"div":    `<div hidden>a</div>`,
		"dialog": `<dialog>a</dialog>`,
	} {
		root, err := html.Parse(`<html><body>` + body + `</body></html>`)
		if err != nil {
			t.Fatal(err)
		}

		styles := resolveStyles(root, []*css.Stylesheet{sheet(t, element+` { display: revert }`)},
			"screen", testViewport, 800)

		if got := styles[findElementByName(root, element)].Display; got != cssDisplayNone {
			t.Errorf("%s display %q, want %q", element, got, cssDisplayNone)
		}
	}
}
