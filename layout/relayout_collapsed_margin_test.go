package layout_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// collapsedMarginPages hold a #label whose margins its parent zeroed in the
// full layout: the parent took them through its top edge, or trimmed them. Two
// pages leave the margins alone.
func collapsedMarginPages() map[string]string {
	const rules = `<style>body{margin:0}p{margin:12px 6px 9px}.t{padding:3px;background:#eef}</style>`

	return map[string]string{
		"first child": rules + `<div><p id="label">aaaa</p><p>tail</p></div>`,
		"body child":  rules + `<p id="label">aaaa</p><p>tail</p>`,
		"nested":      rules + `<div><div><p id="label">aaaa</p></div><p>tail</p></div>`,
		"wrapper":     rules + `<div><div id="label" class="o" style="margin-top:20px"><p>aaaa</p></div><p>tail</p></div>`,
		"after empty": rules + `<div><p></p><p id="label">aaaa</p><p>tail</p></div>`,
		"not first":   rules + `<div><p>head</p><p id="label">aaaa</p><p>tail</p></div>`,
		"padded":      rules + `<div class="t"><p id="label">aaaa</p><p>tail</p></div>`,
		"margin trim": rules + `<div class="t" style="margin-trim:block"><p id="label">aaaa</p></div>`,
		"inline trim": rules + `<div class="t" style="margin-trim:inline"><p id="label">aaaa</p></div>`,
	}
}

func patchLabel(
	t *testing.T, tree *html.Document, styled *css.Document, prev *layout.Display, text string,
) *layout.Display {
	t.Helper()

	if !tree.SetText("label", text) {
		t.Fatal("SetText found no element with id label")
	}

	next, err := css.Relayout(t.Context(), styled, 400, 300, "", "", "")
	if err != nil {
		t.Fatalf("relayout style: %v", err)
	}

	patched, err := layout.RelayoutElements(
		t.Context(), next, prev, []string{"label"}, layout.Options{RetainState: true},
	)
	if err != nil {
		t.Fatalf("patch to %q: %v", text, err)
	}

	compareDisplaysIgnoringOpIDs(t, patched, layRetained(t, next))

	return patched
}

// TestRelayoutCollapsedMarginMatchesFull pins that a patch keeps the margins
// the parent zeroed, so the reported boxes equal a full layout and a text of
// the same size stays on the paint-only path, patch after patch. The wrapper
// page replaces a paragraph with text, so its first patch moves boxes.
func TestRelayoutCollapsedMarginMatchesFull(t *testing.T) {
	t.Parallel()

	for name, source := range collapsedMarginPages() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			tree, err := html.Parse([]byte(source))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}

			styled := mustApply(t, tree, 400, 300, "", "", "")
			display := layRetained(t, styled)

			for _, text := range []string{"bbbb", "aaaa", "bbbb"} {
				boxes := &display.Boxes[0]

				display = patchLabel(t, tree, styled, display, text)
				if name != "wrapper" && &display.Boxes[0] != boxes {
					t.Fatalf("patch to %q rebuilt the box list", text)
				}
			}
		})
	}
}

// TestRelayoutCollapsedMarginEmptied empties the label and fills it again. An
// empty block loses its bottom margin to the parent too, so the patch must
// hand the change to the parent or refuse it.
func TestRelayoutCollapsedMarginEmptied(t *testing.T) {
	t.Parallel()

	for name, source := range collapsedMarginPages() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			for _, rule := range []string{"", `<style>#label{line-height:0;font-size:0}</style>`} {
				tree, err := html.Parse([]byte(rule + source))
				if err != nil {
					t.Fatalf("parse: %v", err)
				}

				styled := mustApply(t, tree, 400, 300, "", "", "")
				display := layRetained(t, styled)

				for _, text := range []string{"", "aaaa", ""} {
					if !tree.SetText("label", text) {
						t.Fatal("SetText found no element with id label")
					}

					next, err := css.Relayout(t.Context(), styled, 400, 300, "", "", "")
					if err != nil {
						t.Fatalf("relayout style: %v", err)
					}

					full := layRetained(t, next)

					patched, err := layout.RelayoutElements(
						t.Context(), next, display, []string{"label"}, layout.Options{RetainState: true},
					)
					if err != nil {
						display = full

						continue
					}

					compareDisplaysIgnoringOpIDs(t, patched, full)
					display = patched
				}
			}
		})
	}
}
