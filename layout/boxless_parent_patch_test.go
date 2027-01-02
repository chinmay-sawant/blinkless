package layout

import (
	"context"
	"testing"

	"github.com/chinmay-sawant/blinkless/html"
)

// An element whose parent has no box, an inline element or display: contents,
// still inherits from it when it is patched.
func TestPatchInheritsFromBoxlessParent(t *testing.T) {
	t.Parallel()

	for _, body := range []string{
		`<section class="it none"><div id="x">t</div></section>`,
		`<em class="it">a<div id="x">t</div></em>`,
		`<section class="it none"><table><td><span id="x">t</span></td></table></section>`,
	} {
		doc, err := html.Parse([]byte(`<style>.it{font-style:italic;color:#c00}.none{display:contents}.pad{letter-spacing:0}</style>` + body))
		if err != nil {
			t.Fatal(err)
		}

		_, before := layoutForPatch(t, doc)

		doc.SetAttribute("x", "class", "pad")
		styled, want := layoutForPatch(t, doc)

		got, err := RelayoutElements(context.Background(), styled, before, []string{"x"}, Options{RetainState: true})
		if err != nil {
			t.Fatalf("%s: %v", body, err)
		}

		if problem := diffDisplays(&Display{Ops: got.Ops, result: want.result}, &Display{Ops: want.Ops, result: want.result}); problem != "" {
			t.Errorf("%s: %s", body, problem)
		}
	}
}
