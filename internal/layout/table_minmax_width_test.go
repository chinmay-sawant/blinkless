package layout

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

func findTableBoxWidth(t *testing.T, htmlSrc string, availW float64) float64 {
	t.Helper()

	root, err := html.Parse(htmlSrc)
	if err != nil {
		t.Fatal(err)
	}

	res, err := Layout(root, Options{
		Width:      availW,
		Height:     600,
		Background: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, op := range res.Ops {
		if op.Kind == OpFillRect && op.R > 0.9 && op.G < 0.1 && op.B < 0.1 {
			return op.W
		}
	}

	t.Fatal("table red background op not found")
	return 0
}

func TestTableMinAndMaxWidthClamping(t *testing.T) {
	t.Parallel()

	const availW = 500.0

	cases := []struct {
		name  string
		style string
		cell  string
		wantW float64
		tol   float64
	}{
		{
			name:  "definite width clamped by max-width",
			style: "width:100%;max-width:200pt;background:#ff0000",
			cell:  "hello",
			wantW: 200,
			tol:   2,
		},
		{
			name:  "auto width raised to min-width",
			style: "min-width:300pt;background:#ff0000",
			cell:  "x",
			wantW: 300,
			tol:   2,
		},
		{
			name:  "auto width clamped by max-width percent",
			style: "max-width:50%;background:#ff0000",
			cell:  "A very long piece of table cell content that would otherwise expand across the entire 500pt viewport width",
			wantW: 250,
			tol:   2,
		},
		{
			name:  "min-width beats max-width per CSS 2.1",
			style: "width:100pt;min-width:240pt;max-width:180pt;background:#ff0000",
			cell:  "x",
			wantW: 240,
			tol:   2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			src := `<html><body style="margin:0"><table style="border-collapse:collapse;` +
				tc.style + `"><tr><td>` + tc.cell + `</td></tr></table></body></html>`
			gotW := findTableBoxWidth(t, src, availW)
			if math.Abs(gotW-tc.wantW) > tc.tol {
				t.Fatalf("table width = %.2fpt, want %.2fpt (±%.1f)", gotW, tc.wantW, tc.tol)
			}
		})
	}
}
