package layout_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// TestRelayoutElementsAncestorTextMatchesFreshLayout pins ancestor box text
// after a batch whose old child texts occur more than once, so no ancestor can
// splice them and each is rebuilt.
func TestRelayoutElementsAncestorTextMatchesFreshLayout(t *testing.T) {
	t.Parallel()

	tree, err := html.Parse([]byte(`<style>span{display:block;width:100px;height:20px}</style><div id="list"><div><span id="a">same</span></div>` +
		`<div><span id="b">same</span></div><div><span id="c">same</span></div>` +
		// The ancestor-splice path needs more than 64 boxes.
		strings.Repeat(`<div>filler</div>`, 80) + `</div>`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	styled := mustApply(t, tree, 400, 300, "", "", "")
	start := layRetained(t, styled)

	ids := []string{"a", "b"}
	for _, id := range ids {
		if !tree.SetText(id, "next-"+id) {
			t.Fatalf("SetText found no element with id %s", id)
		}
	}

	got, err := layout.RelayoutElements(t.Context(), styled, start, ids, layout.Options{})
	if err != nil {
		t.Fatalf("RelayoutElements: %v", err)
	}

	texts := func(display *layout.Display) []string {
		var out []string
		for _, box := range display.Boxes {
			out = append(out, box.Text)
		}

		return out
	}

	want := layRetained(t, mustApply(t, tree, 400, 300, "", "", ""))
	if !slices.Equal(texts(got), texts(want)) {
		t.Fatalf("box texts = %q, want %q", texts(got), texts(want))
	}
}
