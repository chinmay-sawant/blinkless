package layout

import (
	"math"
	"testing"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
)

// testMeasureStyleID returns the interned ID for sty at its used text size.
func testMeasureStyleID(t *testing.T, eng *engine, sty *ResolvedStyle) uint64 {
	t.Helper()

	primary := eng.faceFor(sty)
	if primary == nil {
		primary = eng.font
	}

	sizeBits := math.Float64bits(usedFontSize(sty, primary) * eng.scale)

	return eng.measureStyleID(sty, primary, sizeBits)
}

// TestMeasureStyleIDSameStyleOneID pins that a repeated style gets one stable
// ID, in one engine and across two engines with identical descriptors.
func TestMeasureStyleIDSameStyleOneID(t *testing.T) {
	eng1, style1 := sharedTestEngine(t, 1)
	style1.FontSize = 17.125

	before := internedMeasureStyleCount()

	id1 := testMeasureStyleID(t, eng1, style1)
	if id1 == 0 {
		t.Fatal("first style ID = 0, want nonzero")
	}

	if again := testMeasureStyleID(t, eng1, style1); again != id1 {
		t.Fatalf("repeat ID = %d, want %d", again, id1)
	}

	eng2, style2 := sharedTestEngine(t, 1)
	style2.FontSize = 17.125

	if id2 := testMeasureStyleID(t, eng2, style2); id2 != id1 {
		t.Fatalf("second engine ID = %d, want %d", id2, id1)
	}

	if after := internedMeasureStyleCount(); after-before > 1 {
		t.Fatalf("intern entries grew by %d for one style, want at most 1", after-before)
	}
}

// TestMeasureStyleIDDiffersForOpticalVariationEmoji pins that the descriptor
// separates the fields that previously lived as strings on the width key.
func TestMeasureStyleIDDiffersForOpticalVariationEmoji(t *testing.T) {
	eng, base := sharedTestEngine(t, 1)

	baseID := testMeasureStyleID(t, eng, base)
	if baseID == 0 {
		t.Fatal("base style ID = 0, want nonzero")
	}

	variants := []struct {
		name  string
		apply func(*ResolvedStyle)
	}{
		{name: "optical", apply: func(style *ResolvedStyle) { style.editFont().FontOpticalSizing = "none" }},
		{name: "variations", apply: func(style *ResolvedStyle) {
			style.editFont().FontVariationSettings = `"wght" 700`
		}},
		{name: "emoji", apply: func(style *ResolvedStyle) { style.editFont().FontVariantEmoji = "emoji" }},
	}

	seen := map[uint64]string{baseID: "base"}

	for _, variant := range variants {
		style := sharedTestStyleCopy(base)
		variant.apply(style)

		id := testMeasureStyleID(t, eng, style)
		if id == 0 {
			t.Fatalf("%s: style ID = 0, want nonzero", variant.name)
		}

		if other, ok := seen[id]; ok {
			t.Fatalf("%s shares ID %d with %s", variant.name, id, other)
		}

		seen[id] = variant.name
	}
}

// TestSharedTextWidthSeparatesOpticalVariationEmoji proves two styles that
// differ only in optical sizing, variation settings, or emoji presentation
// never read each other's cached width.
func TestSharedTextWidthSeparatesOpticalVariationEmoji(t *testing.T) {
	clearSharedMeasureCaches()
	resetSharedMeasureCounters()

	const text = "descriptor-width-split-label"

	engBase, base := sharedTestEngine(t, 1)
	if width := engBase.measureTextFace(text, base); width <= 0 {
		t.Fatalf("base width = %g, want positive", width)
	}

	variants := []struct {
		name  string
		apply func(*ResolvedStyle)
	}{
		{name: "optical", apply: func(style *ResolvedStyle) { style.editFont().FontOpticalSizing = "none" }},
		{name: "variations", apply: func(style *ResolvedStyle) {
			style.editFont().FontVariationSettings = `"wght" 700`
		}},
		{name: "emoji", apply: func(style *ResolvedStyle) { style.editFont().FontVariantEmoji = "emoji" }},
	}

	for _, variant := range variants {
		t.Run(variant.name, func(t *testing.T) {
			eng, style := sharedTestEngine(t, 1)
			variantStyle := sharedTestStyleCopy(style)
			variant.apply(variantStyle)

			resetSharedMeasureCounters()

			width := eng.measureTextFace(text, variantStyle)
			if width <= 0 {
				t.Fatalf("%s width = %g, want positive", variant.name, width)
			}

			if hits := sharedTextHits.Load(); hits != 0 {
				t.Fatalf("%s shared hits = %d, want 0", variant.name, hits)
			}

			if misses := sharedTextMisses.Load(); misses == 0 {
				t.Fatalf("%s shared misses = 0, want at least one", variant.name)
			}
		})
	}
}

// TestMeasureStyleInternBoundClearsAndAdvances pins #4: when the table hits
// bound it clears old entries (releasing pinned registries) while keeping next
// monotonically increasing so IDs never collide and caching stays active.
func TestMeasureStyleInternBoundClearsAndAdvances(t *testing.T) {
	t.Parallel()

	table := &measureStyleTable{
		ids:  make(map[textMeasureDesc]uint64),
		next: 1,
	}

	first := textMeasureDesc{weight: 400, registry: pdf.NewRegistry()}
	second := textMeasureDesc{weight: 500, registry: pdf.NewRegistry()}
	third := textMeasureDesc{weight: 600, registry: pdf.NewRegistry()}

	if id := table.intern(first, 2); id != 1 {
		t.Fatalf("first intern = %d, want 1", id)
	}

	if id := table.intern(first, 2); id != 1 {
		t.Fatalf("repeat intern = %d, want 1", id)
	}

	if id := table.intern(second, 2); id != 2 {
		t.Fatalf("second intern = %d, want 2", id)
	}

	// Hitting bound clears the map (unpinning first and second) and assigns 3.
	if id := table.intern(third, 2); id != 3 {
		t.Fatalf("post-bound intern = %d, want 3", id)
	}

	if got := len(table.ids); got != 1 {
		t.Fatalf("interned entries after clear = %d, want 1", got)
	}

	// Re-interning third hits the live cache; re-interning first gets a fresh
	// ID (4) that never collides with old ID 1.
	if id := table.intern(third, 2); id != 3 {
		t.Fatalf("repeat post-bound intern = %d, want 3", id)
	}

	if id := table.intern(first, 2); id != 4 {
		t.Fatalf("re-interned first = %d, want 4", id)
	}
}

// TestMeasureStyleIDSeparatesFontRegistries pins that the same style gets a
// different ID under a different document font registry, because glyph
// fallback for a missing rune reads the registry. Two engines with no
// registry still share one ID.
func TestMeasureStyleIDSeparatesFontRegistries(t *testing.T) {
	engPlain, stylePlain := sharedTestEngine(t, 1)
	stylePlain.FontSize = 17.375
	plainID := testMeasureStyleID(t, engPlain, stylePlain)

	engOther, styleOther := sharedTestEngine(t, 1)
	styleOther.FontSize = 17.375

	if otherID := testMeasureStyleID(t, engOther, styleOther); otherID != plainID {
		t.Fatalf("two engines without a registry: IDs %d and %d, want equal", plainID, otherID)
	}

	engReg, styleReg := sharedTestEngine(t, 1)
	styleReg.FontSize = 17.375
	engReg.registry = pdf.NewRegistry()

	regID := testMeasureStyleID(t, engReg, styleReg)
	if regID == 0 || regID == plainID {
		t.Fatalf("engine with registry: ID %d, want nonzero and different from %d", regID, plainID)
	}

	engReg2, styleReg2 := sharedTestEngine(t, 1)
	styleReg2.FontSize = 17.375
	engReg2.registry = pdf.NewRegistry()

	if reg2ID := testMeasureStyleID(t, engReg2, styleReg2); reg2ID == regID {
		t.Fatalf("two distinct registries share ID %d, want different IDs", regID)
	}
}
