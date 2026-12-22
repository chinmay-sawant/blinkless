package layout

import (
	"math"
	"slices"
	"strings"
	"testing"
)

const verticalWords = "alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo lima"

// verticalColumns groups the rotated text ops by their column (x position), in
// paint order, and reports the lowest point any run reaches.
func verticalColumns(t *testing.T, res *Result) ([]float64, string, float64) {
	t.Helper()

	var (
		xs     []float64
		words  []string
		bottom float64
	)

	for _, op := range res.Ops {
		if op.Kind != OpText {
			continue
		}

		if op.RotateDeg != -90 {
			t.Fatalf("%q RotateDeg = %v, want -90", op.Text, op.RotateDeg)
		}

		if !slices.ContainsFunc(xs, func(x float64) bool { return math.Abs(x-op.X) < 0.01 }) {
			xs = append(xs, op.X)
		}

		words = append(words, strings.Fields(op.Text)...)
		bottom = max(bottom, op.Y+op.W)
	}

	return xs, strings.Join(words, " "), bottom
}

func TestVerticalTextWrapsAtBoxHeight(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{writingModeVerticalRL, writingModeVerticalLR} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body style="margin:0"><div id="v" style="writing-mode:`+mode+
				`;height:100pt;font-size:10pt">`+verticalWords+`</div></body></html>`)
			xs, text, bottom := verticalColumns(t, res)

			if len(xs) < 3 {
				t.Fatalf("got %d columns, want at least 3", len(xs))
			}

			if text != verticalWords {
				t.Fatalf("words = %q", text)
			}

			box := boxByID(t, res, "v")
			if bottom > box.y+box.height+0.01 {
				t.Fatalf("text reaches %.2f, box ends at %.2f", bottom, box.y+box.height)
			}

			rtl := mode == writingModeVerticalRL
			for i := 1; i < len(xs); i++ {
				if rtl != (xs[i] < xs[i-1]) {
					t.Fatalf("column x positions %v progress the wrong way for %s", xs, mode)
				}
			}
		})
	}
}

// The box grows sideways to hold every column.
func TestVerticalTextBoxWidthFitsColumns(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{writingModeVerticalRL, writingModeVerticalLR} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body style="margin:0"><div id="v" style="writing-mode:`+mode+
				`;height:100pt;font-size:10pt">`+verticalWords+`</div></body></html>`)
			xs, _, _ := verticalColumns(t, res)
			slices.Sort(xs)
			pitch := xs[1] - xs[0]
			box := boxByID(t, res, "v")

			if want := pitch * float64(len(xs)); math.Abs(box.w-want) > 0.01 {
				t.Fatalf("box width = %.2f, want %d columns of %.2f", box.w, len(xs), pitch)
			}

			if xs[0] < box.x-0.01 || xs[len(xs)-1] > box.x+box.w {
				t.Fatalf("columns %v lie outside the box %.2f..%.2f", xs, box.x, box.x+box.w)
			}
		})
	}
}

// With no definite height the page content height is the limit.
func TestVerticalTextWrapsAtPageHeight(t *testing.T) {
	t.Parallel()

	res := layoutHTMLWithHeight(t, `<html><body style="margin:0"><div style="writing-mode:vertical-rl;font-size:10pt">`+
		verticalWords+`</div></body></html>`, 120)
	xs, text, bottom := verticalColumns(t, res)

	if len(xs) < 2 || text != verticalWords || bottom > 120.01 {
		t.Fatalf("columns=%d bottom=%.2f text=%q", len(xs), bottom, text)
	}
}

// Inline elements share a column, a br starts a new one, and a child block
// inherits the parent's height limit.
func TestVerticalTextInlineRunsAndBreaks(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0"><div style="writing-mode:vertical-rl;height:200pt">`+
		`one <b>two</b> three<br>four</div></body></html>`)
	xs, text, _ := verticalColumns(t, res)

	if len(xs) != 2 || text != "one two three four" {
		t.Fatalf("columns=%v text=%q, want 2 columns", xs, text)
	}

	res = layoutHTML(t, `<html><body style="margin:0"><div style="writing-mode:vertical-rl;height:100pt">`+
		`<p style="margin:0;font-size:10pt">`+verticalWords+`</p></div></body></html>`)
	xs, _, bottom := verticalColumns(t, res)

	if len(xs) < 3 || bottom > 100.01 {
		t.Fatalf("child block: columns=%d bottom=%.2f", len(xs), bottom)
	}
}

func layoutHTMLWithHeight(t *testing.T, src string, height float64) *Result {
	t.Helper()

	res, err := Layout(mustParse(t, src), Options{Width: testViewport, Height: height, Background: true})
	if err != nil {
		t.Fatalf("Layout: %v", err)
	}

	return res
}

// Shrink-to-fit parents size a vertical child from its broken columns.
func TestVerticalTextWidthInShrinkToFitContexts(t *testing.T) {
	t.Parallel()

	const inner = `<div id="v" style="writing-mode:vertical-rl;height:100pt;font-size:10pt;` +
		`padding:0 3pt">` + verticalWords + `</div>`

	cases := map[string]string{
		"flex item":    `<div style="display:flex;align-items:flex-start">` + inner + `</div>`,
		"float":        `<div style="float:left">` + inner + `</div>`,
		"inline-block": `<div style="display:inline-block">` + inner + `</div>`,
		"absolute":     `<div style="position:absolute;left:0;top:0">` + inner + `</div>`,
		"table cell":   `<table><tr><td>` + inner + `</td></tr></table>`,
	}

	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body style="margin:0">`+src+`</body></html>`)
			xs, text, _ := verticalColumns(t, res)
			slices.Sort(xs)
			box := boxByID(t, res, "v")

			if len(xs) < 3 || text != verticalWords {
				t.Fatalf("columns=%d text=%q", len(xs), text)
			}

			pitch := xs[1] - xs[0]
			if want := pitch*float64(len(xs)) + 6; math.Abs(box.w-want) > 0.01 {
				t.Fatalf("box width = %.2f, want %.2f", box.w, want)
			}

			if xs[0] < box.x-0.01 || xs[len(xs)-1]+pitch > box.x+box.w+0.01 {
				t.Fatalf("columns %v lie outside the box %.2f..%.2f", xs, box.x, box.x+box.w)
			}
		})
	}
}

// A link rectangle and an underline run down the column with the text.
func TestVerticalTextLinkAndUnderlineAreVertical(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0"><div style="writing-mode:vertical-rl;height:200pt">`+
		`<a href="https://example.com" style="text-decoration:underline">link</a></div></body></html>`)

	var link, line, text *Op

	for i := range res.Ops {
		switch res.Ops[i].Kind {
		case OpLinkURI:
			link = &res.Ops[i]
		case OpLine:
			line = &res.Ops[i]
		case OpText:
			text = &res.Ops[i]
		}
	}

	if link == nil || line == nil || text == nil {
		t.Fatal("missing link, line or text op")
	}

	if line.W != 0 || math.Abs(line.H-text.W) > 0.01 || line.X >= text.X {
		t.Errorf("underline x=%.2f w=%.2f h=%.2f, want a vertical rule left of x=%.2f", line.X, line.W, line.H, text.X)
	}

	if link.H <= link.W || math.Abs(link.Y-text.Y) > 0.01 {
		t.Errorf("link rect y=%.2f w=%.2f h=%.2f, want a tall rect from y=%.2f", link.Y, link.W, link.H, text.Y)
	}
}
