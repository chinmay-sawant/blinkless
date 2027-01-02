package layout_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// TestRelayoutKeepsAncestorClip patches labels below clipping boxes the patch
// does not rebuild. Every box reports the clip of the boxes above it, so the
// patched ones must report the clip a full layout gives them.
func TestRelayoutKeepsAncestorClip(t *testing.T) {
	t.Parallel()

	tree, err := html.Parse([]byte(`<html><head><style>
  body { margin: 0; } .line { height: 20px; }
  #outer { height: 90px; overflow: auto; } #mid { height: 50px; overflow: hidden; }
  #shut { height: 0; overflow: hidden; }
</style></head><body>` +
		`<div id="outer"><div id="mid"><div id="row" class="line"><b>one</b></div></div><div id="plain" class="line">two</div></div>` +
		`<div id="shut"><div id="hidden" class="line">gone</div></div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}

	display := layRetained(t, mustApply(t, tree, 400, 300, "", "", ""))

	for _, id := range []string{"row", "plain", "mid", "hidden"} {
		tree.SetText(id, "changed "+id)

		styled := mustApply(t, tree, 400, 300, "", "", "")

		patch, err := layout.RelayoutElement(t.Context(), styled, display, id, layout.Options{})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}

		display = patch.Display
		comparePatchedPage(t, id, display, layRetained(t, styled))
	}
}
