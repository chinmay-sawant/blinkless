package css

import (
	"slices"
	"testing"
)

func TestParseImportLayerPrelude(t *testing.T) {
	t.Parallel()

	tests := []struct {
		src  string
		want ImportRule
	}{
		{`@import url(a.css);`, ImportRule{URL: "a.css"}},
		{`@import url(a.css) print;`, ImportRule{URL: "a.css", Media: "print"}},
		{`@import url(a.css) layer;`, ImportRule{URL: "a.css", HasLayer: true}},
		{`@import url(a.css) layer(base);`, ImportRule{URL: "a.css", HasLayer: true, Layer: "base"}},
		{`@import url(a.css) LAYER( base ) print;`, ImportRule{URL: "a.css", HasLayer: true, Layer: "base", Media: "print"}},
		{`@import url(a.css) layered;`, ImportRule{URL: "a.css", Media: "layered"}},
		{`@import url(a.css) layer();`, ImportRule{URL: "a.css", Media: "layer()"}},
		{`@import url(a.css) layer(   ) print;`, ImportRule{URL: "a.css", Media: "layer(   ) print"}},
	}

	for _, tc := range tests {
		sheet, err := Parse(tc.src)
		if err != nil {
			t.Fatalf("%q: %v", tc.src, err)
		}

		if len(sheet.Imports) != 1 || sheet.Imports[0] != tc.want {
			t.Errorf("%q: Imports = %+v, want [%+v]", tc.src, sheet.Imports, tc.want)
		}
	}
}

// TestWrapInLayer pins that an imported sheet joins one layer: its unlayered
// rules take the layer, and the layers it declares nest under it in order.
func TestWrapInLayer(t *testing.T) {
	t.Parallel()

	sheet, err := Parse(`@layer inner{p{height:1px}} p{height:2px}`)
	if err != nil {
		t.Fatal(err)
	}

	sheet.WrapInLayer("lib")

	if want := []string{"lib.inner", "lib"}; !slices.Equal(sheet.LayerRankNames(), want) {
		t.Fatalf("LayerRankNames = %v, want %v", sheet.LayerRankNames(), want)
	}

	// inner is rank 1; the sheet's own rules sit in lib, rank 2, and win.
	if got := []int{sheet.Rules[0].Layer, sheet.Rules[1].Layer}; got[0] != 1 || got[1] != 2 {
		t.Fatalf("rule layers = %v, want [1 2]", got)
	}

	anon, err := Parse(`p{height:3px}`)
	if err != nil {
		t.Fatal(err)
	}

	anon.WrapInLayer("")

	if anon.Rules[0].Layer != 1 {
		t.Fatalf("anonymous layer rank = %d, want 1", anon.Rules[0].Layer)
	}
}

func TestWrapInLayerAnonymousClearsInnerNames(t *testing.T) {
	t.Parallel()

	sheet, err := Parse(`@layer base{p{color:red}} @layer theme{p{color:blue}} p{color:green}`)
	if err != nil {
		t.Fatal(err)
	}

	sheet.WrapInLayer("")

	if want := []string{"", "", ""}; !slices.Equal(sheet.LayerRankNames(), want) {
		t.Fatalf("LayerRankNames = %q, want %q", sheet.LayerRankNames(), want)
	}

	if len(sheet.Layers) != 0 {
		t.Fatalf("Layers = %v, want empty", sheet.Layers)
	}

	if got := []int{sheet.Rules[0].Layer, sheet.Rules[1].Layer, sheet.Rules[2].Layer}; !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("rule layers = %v, want [1 2 3]", got)
	}
}

func TestNestedLayerBlockPreservesInnerRank(t *testing.T) {
	t.Parallel()

	sheet, err := Parse(`@layer outer { @layer inner { p { color: red } } p { color: blue } }`)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"outer.inner", "outer"}; !slices.Equal(sheet.LayerRankNames(), want) {
		t.Fatalf("LayerRankNames = %v, want %v", sheet.LayerRankNames(), want)
	}

	if len(sheet.Rules) != 2 {
		t.Fatalf("len(Rules) = %d, want 2", len(sheet.Rules))
	}

	if sheet.Rules[0].Layer >= sheet.Rules[1].Layer || sheet.Rules[0].Layer == 0 {
		t.Fatalf("inner layer rank %d should be non-zero and lower than outer rank %d",
			sheet.Rules[0].Layer, sheet.Rules[1].Layer)
	}
}
