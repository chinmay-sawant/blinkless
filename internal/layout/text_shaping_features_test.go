package layout

import "testing"

// shapingStyle builds a style whose font group carries the given values.
func shapingStyle(edit func(*styleFont)) *ResolvedStyle {
	style := &ResolvedStyle{groups: &styleGroupBuilder{}}
	edit(style.editFont())

	return style
}

// TestTextShapingFeaturesRequestedMatchesFeatureString holds the early exit to
// the full computation: for every property that feeds the feature string, the
// answer is the same as asking whether the built string has a non-kern tag.
func TestTextShapingFeaturesRequestedMatchesFeatureString(t *testing.T) {
	t.Parallel()

	cases := map[string]func(*styleFont){
		"default":           func(*styleFont) {},
		"kerning normal":    func(f *styleFont) { f.FontKerning = fontKerningNormal },
		"kerning none":      func(f *styleFont) { f.FontKerning = fontKerningNone },
		"small caps":        func(f *styleFont) { f.FontVariantCaps = fontVariantCapsSmall },
		"ligatures off":     func(f *styleFont) { f.FontVariantLigatures = "none" },
		"ligatures normal":  func(f *styleFont) { f.FontVariantLigatures = fontVariantNormal },
		"tabular":           func(f *styleFont) { f.FontVariantNumeric = "tabular-nums" },
		"superscript":       func(f *styleFont) { f.FontVariantPosition = verticalAlignSuper },
		"east asian":        func(f *styleFont) { f.FontVariantEastAsian = "jis04" },
		"feature settings":  func(f *styleFont) { f.FontFeatureSettings = `"liga" 0` },
		"kern feature only": func(f *styleFont) { f.FontFeatureSettings = `"kern" 1` },
		"feature normal":    func(f *styleFont) { f.FontFeatureSettings = fontVariantNormal },
		"alternates swash":  func(f *styleFont) { f.FontVariantAlternates = "swash(fancy)" },
		"alternates normal": func(f *styleFont) { f.FontVariantAlternates = fontVariantNormal },
	}

	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			style := shapingStyle(edit)
			want := fontShapingLanguage(style) != "" || textRenderingHasShapingRequest(style) ||
				fontShapingNonKernFeatures(fontShapingFeatureSettings(style))

			if got := textShapingFeaturesRequested(style); got != want {
				t.Errorf("textShapingFeaturesRequested = %v, the feature string says %v", got, want)
			}
		})
	}
}

// TestTextShapingFeaturesRequestedDefaultStyleDoesNotAllocate keeps the
// per-text-run check free of allocations for a style that asks for nothing.
func TestTextShapingFeaturesRequestedDefaultStyleDoesNotAllocate(t *testing.T) {
	style := shapingStyle(func(f *styleFont) { f.FontKerning = fontKerningAuto })

	if allocs := testing.AllocsPerRun(100, func() { _ = textShapingFeaturesRequested(style) }); allocs != 0 {
		t.Errorf("textShapingFeaturesRequested allocates %v times for a default style, want 0", allocs)
	}
}
