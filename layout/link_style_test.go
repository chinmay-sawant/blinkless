package layout

import (
	"context"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
)

func layoutForPatch(t *testing.T, doc *html.Document) (*css.Document, *Display) {
	t.Helper()

	styled, err := css.Apply(context.Background(), doc, css.Options{WidthPx: 400, HeightPx: 300})
	if err != nil {
		t.Fatal(err)
	}

	display, err := DisplayListOptions(context.Background(), styled, Options{RetainState: true})
	if err != nil {
		t.Fatal(err)
	}

	return styled, display
}

// The link color and underline belong to an anchor with an href only, whatever
// anchor of the same parent came first.
func TestPlainAnchorNextToLink(t *testing.T) {
	t.Parallel()

	for _, body := range []string{`<p><a>plain</a> <a href="#x">link</a></p>`, `<p><a href="#x">link</a> <a>plain</a></p>`} {
		doc, err := html.Parse([]byte(body))
		if err != nil {
			t.Fatal(err)
		}

		_, display := layoutForPatch(t, doc)
		blue := map[string]bool{}

		for idx := range display.Ops {
			if op := &display.Ops[idx]; op.Text != "" {
				blue[op.Text] = op.B > 0
			}
		}

		if blue["plain"] || !blue["link"] {
			t.Errorf("%s: blue text is %v, want only the link", body, blue)
		}
	}
}
