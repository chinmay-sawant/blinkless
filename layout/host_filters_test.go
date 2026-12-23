package layout_test

import (
	"bytes"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// HostFilters leaves a filtered element's images for the host to filter.
func TestHostFiltersLeavesImagesUnfiltered(t *testing.T) {
	t.Parallel()

	pixels := func(filter string, host bool) []byte {
		doc, err := html.Parse([]byte(`<div style="width:40px;height:40px;` +
			`background:linear-gradient(red,red);filter:` + filter + `"></div>`))
		if err != nil {
			t.Fatal(err)
		}

		styled, err := css.Apply(t.Context(), doc, css.Options{WidthPx: 80, HeightPx: 60, Media: "screen"})
		if err != nil {
			t.Fatal(err)
		}

		display, err := layout.DisplayListOptions(t.Context(), styled, layout.Options{HostFilters: host})
		if err != nil {
			t.Fatal(err)
		}

		for i := range display.Ops {
			if display.Ops[i].Kind == layout.DisplayOpImage {
				return bytes.Clone(display.Ops[i].Image)
			}
		}

		t.Fatal("no image op")

		return nil
	}

	plain := pixels("none", false)
	if !bytes.Equal(pixels("invert(1)", true), plain) {
		t.Error("HostFilters: the gradient was filtered by layout")
	}

	if bytes.Equal(pixels("invert(1)", false), plain) {
		t.Error("default: the gradient was not filtered")
	}
}
