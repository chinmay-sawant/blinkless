package layout_test

import "testing"

// Sites keep ordinary layout, such as hiding a slide-out menu, behind these.
func TestPreferenceMediaQueries(t *testing.T) {
	for query, want := range map[string]bool{
		"(prefers-reduced-motion: no-preference)": true,
		"(prefers-reduced-motion: reduce)":        false,
		"(prefers-reduced-motion)":                false,
		"(prefers-color-scheme: light)":           true,
		"(prefers-color-scheme: dark)":            false,
		"(hover: hover) and (pointer: fine)":      true,
		"(hover: none)":                           false,
	} {
		_, styled := overridePage(t, `<style>p{display:none}@media `+query+`{p{display:block}}</style><p>ITEM</p>`)
		drawn := false
		for _, op := range layRetained(t, styled).Ops {
			drawn = drawn || op.Text == "ITEM"
		}
		if drawn != want {
			t.Errorf("%s matched = %v, want %v", query, drawn, want)
		}
	}
}
