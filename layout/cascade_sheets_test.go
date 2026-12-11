package layout_test

import "testing"

// pHeight lays out the page and returns the height of the element with id p.
func pHeight(t *testing.T, page string) float64 {
	t.Helper()

	for _, b := range displayAt(t, page, 400, 300, "", "", "").Boxes {
		if b.ID == "p" {
			return b.H
		}
	}

	t.Fatal("no box with id p")

	return 0
}

// TestCascadeOrderAcrossSheets: the later sheet wins at equal specificity, even
// when the earlier sheet has more rules than the later one's rule number.
func TestCascadeOrderAcrossSheets(t *testing.T) {
	t.Parallel()

	page := `<style>body{margin:0}div{margin:0}div{height:10px}div{height:20px}div{height:30px}</style>` +
		`<style>div{height:50px}</style><div id="p"></div>`

	if got := pHeight(t, page); got != 50 {
		t.Fatalf("height = %v, want 50 from the later sheet", got)
	}
}

// TestLayerOrderAcrossSheets: layers rank by first appearance across sheets.
// Sheet one declares a before b; sheet two lists b first, but b still wins.
func TestLayerOrderAcrossSheets(t *testing.T) {
	t.Parallel()

	page := `<style>body{margin:0}@layer a, b;</style>` +
		`<style>@layer b{div{height:1px}} @layer a{div{height:2px}}</style><div id="p"></div>`

	if got := pHeight(t, page); got != 1 {
		t.Fatalf("height = %v, want 1 from layer b (declared after a)", got)
	}
}
