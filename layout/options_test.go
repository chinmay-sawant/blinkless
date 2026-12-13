package layout_test

import (
	"context"
	"math"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

func findBoxByID(t *testing.T, disp *layout.Display, id string) layout.Box {
	t.Helper()

	for _, box := range disp.Boxes {
		if box.ID == id {
			return box
		}
	}

	t.Fatalf("box %q not found in %d boxes", id, len(disp.Boxes))

	return layout.Box{}
}

func TestDisplayListOptionsZoom(t *testing.T) {
	t.Parallel()

	doc, err := html.Parse([]byte(`<!doctype html><html><body style="margin:0"><div id="target" style="width:100px;height:40px"></div></body></html>`))
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}

	styled, err := css.Apply(context.Background(), doc, css.Options{
		WidthPx:  400,
		HeightPx: 300,
	})
	if err != nil {
		t.Fatalf("css.Apply: %v", err)
	}

	baseDisp, err := layout.DisplayListOptions(context.Background(), styled, layout.Options{})
	if err != nil {
		t.Fatalf("DisplayListOptions default: %v", err)
	}

	zoomedDisp, err := layout.DisplayListOptions(context.Background(), styled, layout.Options{Zoom: 2})
	if err != nil {
		t.Fatalf("DisplayListOptions Zoom=2: %v", err)
	}

	baseBox := findBoxByID(t, baseDisp, "target")
	zoomedBox := findBoxByID(t, zoomedDisp, "target")

	if math.Abs(baseBox.W-100) > 1 {
		t.Fatalf("baseline box width = %g, want ~100", baseBox.W)
	}

	if math.Abs(zoomedBox.W-200) > 1 {
		t.Fatalf("zoom=2 box width = %g, want ~200", zoomedBox.W)
	}

	// Print media normally shrinks overflowing content via fitPrintWidth,
	// but an explicit Zoom must be honored without overriding it.
	printStyled, err := css.Apply(context.Background(), doc, css.Options{
		WidthPx:  150,
		HeightPx: 300,
		Media:    "print",
	})
	if err != nil {
		t.Fatalf("css.Apply print: %v", err)
	}

	printZoomed, err := layout.DisplayListOptions(context.Background(), printStyled, layout.Options{Zoom: 2})
	if err != nil {
		t.Fatalf("DisplayListOptions print Zoom=2: %v", err)
	}

	printBox := findBoxByID(t, printZoomed, "target")
	if math.Abs(printBox.W-200) > 1 {
		t.Fatalf("print zoom=2 box width = %g, want ~200 (not shrunk by fitPrintWidth)", printBox.W)
	}
}

func TestDisplayListOptionsInvalidZoom(t *testing.T) {
	t.Parallel()

	doc, err := html.Parse([]byte(`<!doctype html><html><body><p>hi</p></body></html>`))
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}

	styled, err := css.Apply(context.Background(), doc, css.Options{
		WidthPx:  400,
		HeightPx: 300,
	})
	if err != nil {
		t.Fatalf("css.Apply: %v", err)
	}

	for _, tc := range []struct {
		name string
		zoom float64
	}{
		{name: "negative", zoom: -1},
		{name: "nan", zoom: math.NaN()},
		{name: "pos-inf", zoom: math.Inf(1)},
		{name: "neg-inf", zoom: math.Inf(-1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if _, err := layout.DisplayListOptions(context.Background(), styled, layout.Options{Zoom: tc.zoom}); err == nil {
				t.Fatalf("expected error for Zoom=%v, got nil", tc.zoom)
			}
		})
	}
}

func TestDisplayListOptionsNoBackground(t *testing.T) {
	t.Parallel()

	doc, err := html.Parse([]byte(`<!doctype html><html><body style="margin:0;background:#00ff00"><div style="width:100px;height:40px;background:#ff0000">hi</div></body></html>`))
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}

	styled, err := css.Apply(context.Background(), doc, css.Options{
		WidthPx:  400,
		HeightPx: 300,
	})
	if err != nil {
		t.Fatalf("css.Apply: %v", err)
	}

	withBg, err := layout.DisplayListOptions(context.Background(), styled, layout.Options{})
	if err != nil {
		t.Fatalf("DisplayListOptions with background: %v", err)
	}

	withoutBg, err := layout.DisplayListOptions(context.Background(), styled, layout.Options{NoBackground: true})
	if err != nil {
		t.Fatalf("DisplayListOptions NoBackground: %v", err)
	}

	countFillRects := func(disp *layout.Display) int {
		n := 0
		for _, op := range disp.Ops {
			if op.Kind == layout.DisplayOpFillRect {
				n++
			}
		}

		return n
	}

	if got := countFillRects(withBg); got == 0 {
		t.Fatal("expected background fill ops when NoBackground is false")
	}

	if got := countFillRects(withoutBg); got != 0 {
		t.Fatalf("expected 0 fill ops when NoBackground is true, got %d", got)
	}
}
