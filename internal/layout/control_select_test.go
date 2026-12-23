package layout

import (
	"slices"
	"testing"
)

// paintedRuns lists the text of every text op.
func paintedRuns(res *Result) []string {
	var out []string

	for _, op := range res.Ops {
		if op.Kind == OpText {
			out = append(out, op.Text)
		}
	}

	return out
}

func TestClosedSelectPaintsSelectedOptionAndArrow(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><select><option>One</option><option selected>Two</option>`+
		`<option>A much longer third</option></select></body></html>`, sheet(t, ``))

	if got := paintedRuns(res); !slices.Equal(got, []string{"Two"}) {
		t.Fatalf("text %q", got)
	}

	lines := 0

	for _, op := range res.Ops {
		if op.Kind == OpLine && op.LineInset == 0 {
			lines++
		}
	}

	box := findBox(t, res, htmlSelect)
	// 19px tall, and wide enough for the longest option, not the selected one.
	if lines < 2 || !near(box.height, pxToPt(19)) || box.w < 80 {
		t.Fatalf("lines %d, box %.2fx%.2f", lines, box.w, box.height)
	}
}

func TestListBoxPaintsRows(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><select size="3"><optgroup label="Fruit"><option>Apple</option>`+
		`<option selected>Pear</option></optgroup><option>Hidden</option></select></body></html>`, sheet(t, ``))

	if got := paintedRuns(res); !slices.Equal(got, []string{"Fruit", "Apple", "Pear"}) {
		t.Fatalf("text %q", got)
	}

	if box := findBox(t, res, htmlSelect); !near(box.height, pxToPt(3*17+2)) {
		t.Fatalf("height %.2f", box.height)
	}

	if textOpWith(res, "Apple").X <= textOpWith(res, "Fruit").X {
		t.Fatal("grouped option is not indented")
	}
}

func TestPlaceholdersPaintGrey(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><textarea placeholder="Write here"></textarea>`+
		`<textarea placeholder="unused">typed</textarea><input placeholder="Name">`+
		`<input type="password" value="abc" placeholder="pw"></body></html>`, sheet(t, ``))

	for _, want := range []string{"Write here", "Name"} {
		op := textOpWith(res, want)
		if op == nil || !near(op.R, placeholderColor[0]) {
			t.Fatalf("%q: %+v", want, op)
		}
	}

	if textOpWith(res, "unused") != nil || textOpWith(res, "abc") != nil || textOpWith(res, "\u2022\u2022\u2022") == nil {
		t.Fatalf("text %q", paintedRuns(res))
	}
}

// Controls of one tag name must not share a memoized style: each kind has its
// own user-agent face.
func TestSelectKindsKeepTheirOwnFace(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><select><option>a</option></select>`+
		`<select size="3"><option>a</option></select></body></html>`, sheet(t, ``))

	var faces []float64

	for _, op := range res.Ops {
		// Wider than the list box's scrollbar parts.
		if op.Kind == OpFillRect && op.W > pxToPt(listBoxScrollbarPx+1) {
			faces = append(faces, op.R)
		}
	}

	if len(faces) != 2 || near(faces[0], 1) || !near(faces[1], 1) {
		t.Fatalf("face reds %v", faces)
	}
}

// A textarea sits on its bottom edge with or without text in it.
func TestTextareaBaselineIgnoresContent(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><textarea></textarea><textarea>val</textarea>`+
		`<textarea placeholder="p"></textarea></body></html>`, sheet(t, ``))

	var tops []float64

	for _, op := range res.Ops {
		if op.Kind == OpFillRect {
			tops = append(tops, op.Y)
		}
	}

	if len(tops) != 3 || !near(tops[0], tops[1]) || !near(tops[0], tops[2]) {
		t.Fatalf("textarea tops %v", tops)
	}
}
