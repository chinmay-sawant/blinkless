package layout_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// New text in a box whose content decides its width, or anywhere inside one,
// moves what stands beside the box. Each page holds the text in such a place.
func TestRelayoutTextResizesItsContainer(t *testing.T) {
	t.Parallel()

	const head = `<html><head><style>body{margin:0;font-size:14px}.f{display:flex;gap:6px}
.g{display:grid;grid-template-columns:auto 1fr}.ib{display:inline-block}</style></head><body><p id="a">x</p>`

	pages := map[string][2]string{
		"flex item":       {`<div class="f">`, `<b>side</b></div>`},
		"narrow flex row": {`<div class="f" style="width:120px">`, `<b>side</b></div>`},
		"inside an item":  {`<div class="f"><div><section>`, `</section></div><b>side</b></div>`},
		"growing item":    {`<div class="f" style="width:140px"><div style="flex:1">`, `</div><div style="flex:1">other</div></div>`},
		"auto grid track": {`<div class="g">`, `<b>side</b></div>`},
		"inline block":    {`<div>a <span class="ib">`, `</span> b</div>`},
		"inline flex":     {`<div>a <span style="display:inline-flex">`, `</span> b</div>`},
		"float":           {`<div><div style="float:left">`, `</div>text beside</div>`},
		"centered column": {`<div class="f" style="flex-direction:column;align-items:center">`, `<b>side</b></div>`},
		"absolute":        {`<div style="position:relative;height:60px"><div style="position:absolute;right:0">`, `</div></div>`},
		"fit content":     {`<div style="width:fit-content;border:1px solid red">`, `</div>`},
		"nested rows":     {`<div class="f"><div class="f">`, `<i>k</i></div><b>side</b></div>`},
		"minimum width":   {`<div>a <span style="display:inline-block;min-width:10em;padding:3px">`, `</span> b</div>`},
		"table cell":      {`<table><tr><td>`, `</td><td>x</td></tr></table>`},
	}
	texts := []string{
		"a much longer line of text", "a", "two words", "a longer line of text again that has to wrap in most of them",
		"one", "six", "a much longer line of text",
	}

	for name, page := range pages {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			tree, err := html.Parse([]byte(head + page[0] + `<p id="label">start</p><p>z</p>` + page[1] + `<p>end</p></body></html>`))
			if err != nil {
				t.Fatal(err)
			}

			lay := func() *layout.Display { return layRetained(t, mustApply(t, tree, 500, 400, "", "", "")) }
			display := lay()

			for _, text := range texts {
				tree.SetText("label", text)

				next, err := layout.RelayoutElements(
					t.Context(), mustApply(t, tree, 500, 400, "", "", ""), display, []string{"label"}, layout.Options{})
				if err != nil {
					// The host lays the page out again.
					display = lay()

					continue
				}

				display = next
				comparePatchedPage(t, text, display, lay())
			}
		})
	}
}

// New text inside a fixed box is patched by laying out the box around it again,
// not refused.
func TestRelayoutTextInFixedBoxPatches(t *testing.T) {
	t.Parallel()

	for name, style := range map[string]string{"content width": "", "set width": "width:200px"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			tree, err := html.Parse([]byte(`<html><body><div><div style="position:fixed;right:16px;bottom:16px;` + style +
				`"><div><p id="label">All done</p></div></div></div></body></html>`))
			if err != nil {
				t.Fatal(err)
			}

			lay := func() *layout.Display { return layRetained(t, mustApply(t, tree, 500, 400, "", "", "")) }
			display := lay()
			tree.SetText("label", "Done!")

			next, err := layout.RelayoutElements(
				t.Context(), mustApply(t, tree, 500, 400, "", "", ""), display, []string{"label"}, layout.Options{})
			if err != nil {
				t.Fatal(err)
			}

			comparePatchedPage(t, "Done!", next, lay())
		})
	}
}
