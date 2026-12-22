package fonts

import "github.com/go-text/typesetting/font/opentype/tables"

// addSingleSubstitutions records the one-to-one replacements subtable makes
// for the glyphs cmap reaches. Glyphs already recorded are kept.
func addSingleSubstitutions(
	forms map[uint16]uint16, subtable tables.GSUBLookup, cmap map[uint32]uint16, numGlyphs int,
) {
	single, ok := subtable.(tables.SingleSubs)
	if !ok || single.Data == nil {
		return
	}

	coverage := single.Data.Cov()

	for _, glyph := range cmap {
		if _, done := forms[glyph]; done {
			continue
		}

		at, covered := coverage.Index(glyph)
		if !covered {
			continue
		}

		var form int

		switch data := single.Data.(type) {
		case tables.SingleSubstData1:
			form = int(uint16(int(glyph) + int(data.DeltaGlyphID))) //nolint:gosec // the spec adds modulo 65536
		case tables.SingleSubstData2:
			if at >= len(data.SubstituteGlyphIDs) {
				continue
			}

			form = int(data.SubstituteGlyphIDs[at])
		}

		if form > 0 && form < numGlyphs && form != int(glyph) {
			forms[glyph] = uint16(form) //nolint:gosec // bounded by numGlyphs
		}
	}
}
