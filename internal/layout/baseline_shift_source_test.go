package layout

import "testing"

func textOpY(t *testing.T, res *Result, text string) float64 {
	t.Helper()

	for _, op := range opsOfKind(res, OpText) {
		if op.Text == text {
			return op.Y
		}
	}

	t.Fatalf("no text op %q", text)

	return 0
}

// baseline-shift lifts an inline box above the line baseline.
func TestBaselineShiftRaisesInlineText(t *testing.T) {
	t.Parallel()

	plain := textOpY(t, layoutHTML(t, `<html><body style="margin:0;font-size:16px">A<span>up</span>B</body></html>`), "up")
	shifted := textOpY(t, layoutHTML(t, `<html><body style="margin:0;font-size:16px">A<span style="baseline-shift:8px">up</span>B</body></html>`), "up")

	if plain-shifted < 4 {
		t.Fatalf("baseline-shift:8px moved the run %.2fpt up, want a clear rise (plain %.2f shifted %.2f)", plain-shifted, plain, shifted)
	}
}

// baseline-source:last aligns a flex item by its last line, so a two-line
// item drops its first line above the row baseline.
func TestBaselineSourceLastAlignsFlexItemOnLastLine(t *testing.T) {
	t.Parallel()

	doc := func(source string) *Result {
		return layoutHTML(t, `<html><body style="margin:0;font-size:16px"><div style="display:flex;align-items:baseline">`+
			`<span>Ag</span><span style="line-height:20px;baseline-source:`+source+`">Qq<br>Rr</span></div></body></html>`)
	}

	first, last := doc("first"), doc("last")

	if got, want := textOpY(t, first, "Ag"), textOpY(t, first, "Qq"); got != want {
		t.Errorf("baseline-source:first: Ag at %.2f, first line at %.2f, want equal", got, want)
	}

	if got, want := textOpY(t, last, "Ag"), textOpY(t, last, "Rr"); got != want {
		t.Errorf("baseline-source:last: Ag at %.2f, last line at %.2f, want equal", got, want)
	}
}

// The clamp marker follows the last word directly; the wrap space is dropped.
func TestBlockEllipsisMarkerHasNoLeadingSpace(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0"><p style="width:120px;font-size:16px;line-clamp:2;block-ellipsis:auto">`+
		`alpha beta gamma delta epsilon zeta eta theta iota kappa</p></body></html>`)

	for _, op := range opsOfKind(res, OpText) {
		if len(op.Text) > 3 && op.Text[len(op.Text)-3:] == "…" && op.Text[len(op.Text)-4] == ' ' {
			t.Fatalf("clamped line %q has a space before the ellipsis", op.Text)
		}
	}
}

// An auto-width box gets its mask gradient rendered at the laid-out width, not
// at the one-point placeholder the descriptor used before layout.
func TestMaskGradientRenderedAtLaidOutWidth(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0"><div style="width:150px"><div id="m" style="height:20px;`+
		`background:#000;mask-image:linear-gradient(90deg,#000 60%,transparent 100%)"></div></div></body></html>`)

	for idx := range res.Ops {
		group := res.Ops[idx].Group()
		if group == nil || group.Mask == nil {
			continue
		}

		if got := group.Mask.Layers[0].PixelWidth; got < 50 {
			t.Fatalf("mask gradient raster is %dpx wide, want about the box width", got)
		}

		return
	}

	t.Fatal("no mask group found")
}
