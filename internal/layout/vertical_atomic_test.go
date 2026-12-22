package layout

import (
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// verticalMixedDoc is a column holding generated content, an inline-block, a
// relative span and an image among plain words.
func verticalMixedDoc(t *testing.T, mode, relative string) *Result {
	t.Helper()

	styles := sheet(t, `
#v { writing-mode: `+mode+`; height: 600pt; font: 10pt/2 serif }
.p { color: #100000 }
.p::before { content: "pre "; color: #200000 } .p::after { content: " post"; color: #300000 }
.ib { display: inline-block; border: 1pt solid green }
.r { `+relative+` text-decoration: underline }
img { width: 18pt; height: 30pt }`)

	root := mustParse(t, `<html><body style="margin:0"><div id="v">alpha <span class="p">bee</span> <span class="ib">box</span> `+
		`<span class="r">rel</span> <img src="i.png"> omega</div></body></html>`)

	res, err := Layout(root, Options{
		Width: testViewport, Height: 800, Sheets: []*css.Stylesheet{styles}, Background: true,
		Images: func(string) ([]byte, error) { return tinyPNG(1, 1), nil },
	})
	if err != nil {
		t.Fatalf("Layout: %v", err)
	}

	return res
}

func verticalTextOp(t *testing.T, res *Result, word string) Op {
	t.Helper()

	for _, op := range res.Ops {
		if op.Kind == OpText && strings.TrimSpace(op.Text) == word {
			return op
		}
	}

	for _, op := range res.Ops {
		if op.Kind == OpText {
			t.Logf("%q %.1f %.1f %v", op.Text, op.X, op.Y, op.RotateDeg)
		}
	}

	t.Fatalf("no text op %q", word)

	return Op{}
}

func TestVerticalMixedContentFlowsDownTheColumn(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{writingModeVerticalRL, writingModeVerticalLR, writingModeSidewaysRL, writingModeSidewaysLR} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			res := verticalMixedDoc(t, mode, "")
			box := boxByID(t, res, "v")
			alpha := verticalTextOp(t, res, "alpha")
			// Distance from the inline start: up for sideways-lr.
			along := func(y float64) float64 {
				if mode == writingModeSidewaysLR {
					return box.y + box.height - y
				}

				return y - box.y
			}

			var image Op

			for _, op := range res.Ops {
				if op.Kind == OpImage {
					image = op
				}
			}

			last := -1.0

			for _, word := range []string{"alpha", "pre", "bee", "post", "box", "rel", "omega"} {
				op := verticalTextOp(t, res, word)
				start := op.Y
				if mode == writingModeSidewaysLR {
					start = op.Y // placeUpwardRun is applied at paint time
				}

				if op.RotateDeg == 0 || math.Abs(op.X-alpha.X) > 2 {
					t.Fatalf("%q left the column: x %.2f deg %v, alpha x %.2f", word, op.X, op.RotateDeg, alpha.X)
				}

				if at := along(start); at <= last {
					t.Fatalf("%q at %.2f does not follow %.2f", word, at, last)
				} else {
					last = at
				}
			}

			rel, omega := verticalTextOp(t, res, "rel"), verticalTextOp(t, res, "omega")
			if image.W != 18 || image.H != 30 {
				t.Fatalf("image %v x %v, want 18 x 30 unrotated", image.W, image.H)
			}

			mid := along(image.Y + image.H/2)
			if mid <= along(rel.Y) || mid >= along(omega.Y) || math.Abs(image.X+image.W/2-alpha.X) > 12 {
				t.Fatalf("image at %.2f,%.2f outside its place in the column", image.X, image.Y)
			}

			if image.X < box.x-0.01 || image.X+image.W > box.x+box.w+0.01 {
				t.Fatalf("image %.2f+%.2f leaves its column (box %.2f+%.2f)", image.X, image.W, box.x, box.w)
			}

			// Sideways text is alphabetic: the image stands on the baseline.
			switch {
			case mode == writingModeSidewaysRL && math.Abs(image.X-omega.X) > 0.01,
				mode == writingModeSidewaysLR && math.Abs(image.X+image.W-omega.X) > 0.01:
				t.Fatalf("image at %.2f is off the baseline %.2f", image.X, omega.X)
			}

			for _, op := range res.Ops {
				if op.Kind == OpLine && op.Width < 1 && op.W != 0 && op.H == 0 && op.W < 40 && op.R == 0 && op.G == 0 {
					t.Fatalf("horizontal underline %+v", op)
				}
			}
		})
	}
}

func TestVerticalRelativeSpanMovesInItsColumn(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{writingModeVerticalRL, writingModeSidewaysLR} {
		static := verticalMixedDoc(t, mode, "")
		moved := verticalMixedDoc(t, mode, "position: relative; left: 8pt; top: 3pt;")

		was, now := verticalTextOp(t, static, "rel"), verticalTextOp(t, moved, "rel")
		if math.Abs(now.X-was.X-8) > 0.01 || math.Abs(now.Y-was.Y-3) > 0.01 {
			t.Fatalf("%s: rel moved %.2f,%.2f, want 8,3", mode, now.X-was.X, now.Y-was.Y)
		}
	}
}

// A vertical block shrunk to fit is wide enough for the columns of the boxes
// inside it, and a short inline-block is only as long as its text.
func TestVerticalInlineBlockSizes(t *testing.T) {
	t.Parallel()

	styles := sheet(t, `body { font: 10pt/2 serif }
#w { display: inline-block; writing-mode: vertical-rl; height: 100pt }
.ib { display: inline-block }`)
	res := layoutHTML(t, `<html><body style="margin:0"><div id="w"><span class="ib" id="long">`+
		verticalWords+`</span> <span class="ib" id="short">a</span></div></body></html>`, styles)
	wrapper, long, short := boxByID(t, res, "w"), boxByID(t, res, "long"), boxByID(t, res, "short")

	if long.x < wrapper.x-0.01 || long.x+long.w > wrapper.x+wrapper.w+0.01 {
		t.Fatalf("inner box %.2f+%.2f leaves the wrapper %.2f+%.2f", long.x, long.w, wrapper.x, wrapper.w)
	}

	if short.height > 10 {
		t.Fatalf("one letter box is %.2f tall", short.height)
	}
}

// An inline-block's margins count once towards the column's length.
func TestVerticalAtomicMarginsCountOnce(t *testing.T) {
	t.Parallel()

	styles := sheet(t, `#v { writing-mode: vertical-rl; height: 100pt; font: 10pt/2 serif }
.ib { display: inline-block; width: 10pt; height: 40pt; margin: 15pt 0 }`)
	res := layoutHTML(t, `<html><body style="margin:0"><div id="v"><span class="ib" id="b"></span>tail</div></body></html>`, styles)

	// 15 + 40 + 15 leaves 30pt, and "tail" is about 14pt long.
	if op := verticalTextOp(t, res, "tail"); math.Abs(op.Y-70) > 0.01 {
		t.Fatalf("tail at %.2f, want 70 in the first column", op.Y)
	}

	if b := boxByID(t, res, "b"); math.Abs(b.y-15) > 0.01 || b.height != 40 {
		t.Fatalf("box at %.2f height %.2f, want 15 and 40", b.y, b.height)
	}
}
