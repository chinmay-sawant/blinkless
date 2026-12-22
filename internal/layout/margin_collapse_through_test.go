package layout

import (
	"math"
	"testing"
)

// A block's last child bottom margin passes through a parent with no bottom
// edge and reaches the next sibling. The wanted distances are headless Chrome
// getBoundingClientRect values in CSS px between the tops of a and b.
func TestMarginCollapsesThroughParent(t *testing.T) {
	t.Parallel()

	const css = `body{margin:0;font-size:16px;line-height:20px}p{margin:0 0 40px;height:20px}`

	const next = `<p style="margin:0">b</p>`

	cases := map[string]struct {
		html string
		want float64
	}{
		"plain":          {`<div><p>a</p></div>` + next, 60},
		"nested":         {`<div><div><p>a</p></div></div>` + next, 60},
		"list":           {`<ul style="margin:0;padding:0"><li><p>a</p></li></ul>` + next, 60},
		"emptyLast":      {`<div><p>a</p><div></div></div>` + next, 60},
		"minHeightSmall": {`<div style="min-height:5px"><p>a</p></div>` + next, 60},
		"minHeightClamp": {`<div style="min-height:30px"><p>a</p></div>` + next, 30},
		"minHeightBig":   {`<div style="min-height:100px"><p>a</p></div>` + next, 100},
		"maxHeightLoose": {`<div style="max-height:100px"><p>a</p></div>` + next, 60},
		"maxHeightClamp": {`<div style="max-height:10px"><p>a</p></div>` + next, 10},
		"height":         {`<div style="height:20px"><p>a</p></div>` + next, 20},
		"percentAuto":    {`<div style="height:50%"><p>a</p></div>` + next, 60},
		"hidden":         {`<div style="overflow:hidden"><p>a</p></div>` + next, 60},
		"flowRoot":       {`<div style="display:flow-root"><p>a</p></div>` + next, 60},
		"paddingBottom":  {`<div style="padding-bottom:1px"><p>a</p></div>` + next, 61},
		"wrapperPadded":  {`<div style="padding-bottom:1px"><div><p>a</p></div></div>` + next, 61},
		"borderBottom":   {`<div style="border-bottom:1px solid"><p>a</p></div>` + next, 61},
		"flexItem":       {`<div style="display:flex;flex-direction:column"><div><p>a</p></div></div>` + next, 60},
		"gridItem":       {`<div style="display:grid"><div><p>a</p></div></div>` + next, 60},
		"tableCell": {
			`<table style="border-spacing:0"><tr><td style="padding:0"><p>a</p></td></tr></table>` + next, 60,
		},
		"fieldset": {`<fieldset style="border:0;padding:0;margin:0"><p>a</p></fieldset>` + next, 60},
		"negative": {`<div><p style="margin:0 0 -10px">a</p></div>` + next, 10},
		"siblingTop": {
			`<div><p style="margin:16px 0">a</p></div><div><p style="margin:16px 0">b</p></div>`, 36,
		},
		"nestedTop": {
			`<div><p style="margin:16px 0">a</p></div><div><div><p style="margin:30px 0 0">b</p></div></div>`, 50,
		},
		"smallerChildTop": {
			`<p style="margin:0 0 16px">a</p><div style="margin-top:16px"><p style="margin:10px 0 0">b</p></div>`, 36,
		},
		"directThenWrapped": {
			`<p style="margin:0 0 16px">a</p><div><p style="margin:16px 0 0">b</p></div>`, 36,
		},
	}

	for name, tc := range cases {
		res := layoutHTML(t, tc.html, sheet(t, css))

		got := (textY(t, res, "b") - textY(t, res, "a")) / pxToPt(1)
		if math.Abs(got-tc.want) > 0.5 {
			t.Errorf("%s: b is %.2fpx below a, want %.0fpx", name, got, tc.want)
		}
	}
}

// A standalone rebuild of a box that a child's top margin moved down zeroes
// that margin again, so the patch matches the full layout.
func TestRelayoutAbsorbedTopMargin(t *testing.T) {
	t.Parallel()

	root := mustParse(t, `<html><body><p class="lead">a</p>`+
		`<div id="wrap"><p id="inner">b</p></div><p>c</p></body></html>`)
	opts := relayoutOptionsForCSS(t, relayoutFixtureCSS+
		`.lead{margin:0 0 10px}#inner{margin:30px 0 20px}.mark{color:#ff0000}`)

	prev, err := Layout(root, opts)
	if err != nil {
		t.Fatal(err)
	}

	wrap := relayoutNodeByID(t, root, "wrap")
	wrap.Attrs["class"] = "mark"

	patch, err := RelayoutSubtree(t.Context(), prev, wrap, opts)
	if err != nil {
		t.Fatal(err)
	}

	relayoutAssertMatchesFullRelayout(t, root, opts, patch, "wrap")
}

// A block formatting context keeps its last child's margin in its own height,
// so its background covers the margin.
func TestMarginKeptInsideFormattingContext(t *testing.T) {
	t.Parallel()

	const css = `body{margin:0}p{margin:0 0 40px;height:20px}.box{background:#ff0000}`

	cases := map[string]string{
		"flexItem": `<div style="display:flex;flex-direction:column"><div class="box"><p>a</p></div></div>`,
		"gridItem": `<div style="display:grid"><div class="box"><p>a</p></div></div>`,
		"absolute": `<div class="box" style="position:absolute;top:0"><p>a</p></div>`,
		"fieldset": `<fieldset class="box" style="border:0;padding:0;margin:0"><p>a</p></fieldset>`,
	}

	for name, src := range cases {
		res := layoutHTML(t, src, sheet(t, css))
		height := 0.0

		for _, op := range res.Ops {
			if op.Kind == OpFillRect && op.R == 1 && op.G == 0 {
				height = op.H / pxToPt(1)
			}
		}

		if math.Abs(height-60) > 0.5 {
			t.Errorf("%s: box height %.2fpx, want 60px", name, height)
		}
	}
}
