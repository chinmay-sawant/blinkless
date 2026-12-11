package fonts

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"github.com/chinmay-sawant/blinkless/internal/fonts/assets"
)

func TestParseCPALRejectsHighColorOffset(t *testing.T) {
	t.Parallel()

	tbl := make([]byte, cpalHeaderSize+uint16Bytes)
	binary.BigEndian.PutUint16(tbl[2:4], 1)
	binary.BigEndian.PutUint16(tbl[4:6], 1)
	binary.BigEndian.PutUint16(tbl[6:8], 1)
	binary.BigEndian.PutUint32(tbl[8:12], 0x80000000)

	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("CPAL parse panicked: %v", recovered)
		}
	}()

	if palettes := parseCPAL(tbl); palettes != nil {
		t.Fatalf("parseCPAL = %+v, want nil", palettes)
	}

	// int32 wrap is what a 32-bit int(uint32) does with this offset.
	rawOff := uint32(0x80000000)
	negative := int(int32(rawOff)) //nolint:gosec // models the 32-bit conversion under test

	if negative >= 0 {
		t.Fatal("fixture did not model a wrapped 32-bit offset")
	}

	if _, ok := parseCPALPalette(tbl, cpalHeaderSize, negative, 1, 1, 0, 0); ok {
		t.Fatal("parseCPALPalette accepted a negative color offset")
	}

	fnt := &Font{tables: map[string][]byte{"CPAL": tbl, "COLR": {0}}}
	if _, _, _, ok := fnt.PaletteSolidFill("0"); ok {
		t.Fatal("palette helper indexed a hostile color offset")
	}
}

func TestHmtxRejectsMetricCountAboveGlyphCount(t *testing.T) {
	t.Parallel()

	fnt := &Font{
		numGlyphs:   1,
		numHMetrics: 2,
		tables:      map[string][]byte{"hmtx": make([]byte, 8)},
	}

	if err := fnt.parseHmtx(); err == nil {
		t.Fatal("accepted numHMetrics greater than numGlyphs")
	}
}

func TestCompositeGlyphCycleStops(t *testing.T) {
	t.Parallel()

	glyf := make([]byte, 16)
	binary.BigEndian.PutUint16(glyf[0:2], 0xFFFF)
	binary.BigEndian.PutUint16(glyf[10:12], glyfArgsXYValues)
	binary.BigEndian.PutUint16(glyf[12:14], 0)

	loca := make([]byte, 4)
	binary.BigEndian.PutUint16(loca[2:4], uint16(len(glyf)/2)) //nolint:gosec // the fixture glyf is 16 bytes

	fnt := &Font{
		tables:        map[string][]byte{"glyf": glyf, "loca": loca},
		indexToLocFmt: 0,
	}

	if contours := fnt.GlyphContours(0); len(contours) != 0 {
		t.Fatalf("self-referential composite returned %d contours", len(contours))
	}
}

// TestCompositeGlyphFanOutIsBounded builds a glyph that includes itself twice.
// The depth cap alone allows 2^32 calls for it, so this test hangs without the
// component budget.
func TestCompositeGlyphFanOutIsBounded(t *testing.T) {
	t.Parallel()

	glyf := make([]byte, 22)
	binary.BigEndian.PutUint16(glyf[0:2], 0xFFFF)
	binary.BigEndian.PutUint16(glyf[10:12], glyfArgsXYValues|glyfMoreComponents)
	binary.BigEndian.PutUint16(glyf[12:14], 0)
	binary.BigEndian.PutUint16(glyf[16:18], glyfArgsXYValues)
	binary.BigEndian.PutUint16(glyf[18:20], 0)

	loca := make([]byte, 4)
	binary.BigEndian.PutUint16(loca[2:4], uint16(len(glyf)/2)) //nolint:gosec // the fixture glyf is 22 bytes

	fnt := &Font{
		tables:        map[string][]byte{"glyf": glyf, "loca": loca},
		indexToLocFmt: 0,
	}

	done := make(chan int, 1)

	go func() { done <- len(fnt.GlyphContours(0)) }()

	select {
	case got := <-done:
		if got != 0 {
			t.Fatalf("self-including composite returned %d contours", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("composite fan-out was not bounded")
	}
}

func TestLazyFontAdvanceInPoints(t *testing.T) {
	t.Parallel()

	fnt := newLazyFont(assets.UnicodeFallbackRegular)
	got := fnt.AdvanceInPoints('a', 12)

	if want := fnt.GlyphAdvancePoints('a', 12); got <= 0 || got != want {
		t.Fatalf("first lazy AdvanceInPoints = %v, want %v", got, want)
	}
}

func TestCmap12RejectsNonUnicodeRange(t *testing.T) {
	t.Parallel()

	state := make([]byte, 28)
	binary.BigEndian.PutUint32(state[12:], 1)

	for _, codepoint := range []uint32{0xfffffffe, 0xffffffff} {
		binary.BigEndian.PutUint32(state[16:], codepoint)
		binary.BigEndian.PutUint32(state[20:], codepoint)

		fnt := &Font{cmap: make(map[uint32]uint16)}
		if err := fnt.parseCmap12(state); err == nil {
			t.Fatal("accepted codepoints outside Unicode")
		}
	}
}

func TestTableDirectoryUnsignedOffsets(t *testing.T) {
	t.Parallel()

	for _, offset := range []uint32{0x7fffffff, 0x80000000, 0xffffffff} {
		data := make([]byte, sfntOffsetTableSize+sfntTableRecordSize)
		binary.BigEndian.PutUint16(data[4:], 1)
		binary.BigEndian.PutUint32(data[sfntOffsetTableSize+8:], offset)
		binary.BigEndian.PutUint32(data[sfntOffsetTableSize+12:], 16)

		if _, err := parseTableDirectory(data); err == nil {
			t.Fatalf("accepted out-of-range offset %x", offset)
		}
	}
}

func TestCmapSubtableOffsetOverflow(t *testing.T) {
	t.Parallel()

	fnt := &Font{cmap: make(map[uint32]uint16)}
	mergeCmapSubtables(fnt, make([]byte, 4), []cmapSubtable{{platform: 3, encoding: 1, offset: 0x7fffffff}})

	if len(fnt.cmap) != 0 {
		t.Fatal("invalid offset populated cmap")
	}
}

func TestCmap12RepeatedRangesHaveWorkBudget(t *testing.T) {
	t.Parallel()

	state := make([]byte, 16+12*16)
	binary.BigEndian.PutUint32(state[12:], 16)

	for i := range 16 {
		binary.BigEndian.PutUint32(state[16+i*12+4:], maxCmapGroupSpan)
	}

	fnt := &Font{cmap: make(map[uint32]uint16)}
	if err := fnt.parseCmap12(state); err == nil {
		t.Fatal("accepted repeated expansions past the work budget")
	}
}

func TestCmap12GlyphArithmeticDoesNotWrap(t *testing.T) {
	t.Parallel()

	state := make([]byte, 28)
	binary.BigEndian.PutUint32(state[12:], 1)
	binary.BigEndian.PutUint32(state[16:], 65)
	binary.BigEndian.PutUint32(state[20:], 66)
	binary.BigEndian.PutUint32(state[24:], 0xffffffff)

	fnt := &Font{cmap: make(map[uint32]uint16), numGlyphs: 2}
	if err := fnt.parseCmap12(state); err != nil {
		t.Fatal(err)
	}

	if len(fnt.cmap) != 0 {
		t.Fatal("overflowed glyph arithmetic created a bogus mapping")
	}
}

// TestZeroFontAdvances proves a failed or empty font yields zero advances
// instead of panicking or producing Inf/NaN.
func TestZeroFontAdvances(t *testing.T) {
	t.Parallel()

	empty := &Font{}

	if got := empty.Advance('a'); got != 0 {
		t.Fatalf("Advance = %v, want 0", got)
	}

	if got := empty.AdvanceInPoints('a', 12); got != 0 {
		t.Fatalf("AdvanceInPoints = %v, want 0", got)
	}

	if got := empty.GlyphAdvancePoints('a', 12); got != 0 {
		t.Fatalf("GlyphAdvancePoints = %v, want 0", got)
	}

	if empty.glyphOutline(0) != nil {
		t.Fatal("glyphOutline on empty font must be nil")
	}
}

// TestCmap12GroupSpanCap proves a group spanning billions of codepoints is
// rejected instead of expanding into the cmap.
func TestCmap12GroupSpanCap(t *testing.T) {
	t.Parallel()

	fnt := &Font{
		cmap: make(map[uint32]uint16),
	}

	state := make([]byte, 28)
	state[12] = 0
	state[13] = 0
	state[14] = 0
	state[15] = 1

	// start=0, end=0xFFFFFFFF, startGlyph=0.
	state[20] = 0xFF
	state[21] = 0xFF
	state[22] = 0xFF
	state[23] = 0xFF

	if err := fnt.parseCmap12(state); err == nil {
		t.Fatal("parseCmap12 accepted a group spanning 2^32 codepoints")
	}

	if len(fnt.cmap) != 0 {
		t.Fatalf("cmap has %d entries after rejected group", len(fnt.cmap))
	}
}

// TestCmapSubtablesTruncated proves a short cmap directory parses without
// indexing out of range.
func TestCmapSubtablesTruncated(t *testing.T) {
	t.Parallel()

	if subs := parseCmapSubtables([]byte{0, 0}); subs != nil {
		t.Fatalf("parseCmapSubtables(short) = %v, want nil", subs)
	}

	// Declares two records but carries one.
	tbl := []byte{0, 0, 0, 2, 0, 3, 0, 1, 0, 0, 0, 0}

	if subs := parseCmapSubtables(tbl); len(subs) != 1 {
		t.Fatalf("parseCmapSubtables(truncated) = %d records, want 1", len(subs))
	}
}

// TestTableDirectoryOverlap proves aliased tables are rejected.
func TestTableDirectoryOverlap(t *testing.T) {
	t.Parallel()

	data := buildTwoTableDirectory(t, 64, 32, 64, 32)

	if _, err := parseTableDirectory(data); err == nil {
		t.Fatal("parseTableDirectory accepted overlapping tables")
	}
}

// TestTableDirectoryTooMany proves an absurd table count is rejected.
func TestTableDirectoryTooMany(t *testing.T) {
	t.Parallel()

	data := make([]byte, sfntOffsetTableSize)
	data[0], data[1], data[2], data[3] = 0, 1, 0, 0
	data[4] = byte(maxFontTables + 1)

	if _, err := parseTableDirectory(data); err == nil {
		t.Fatal("parseTableDirectory accepted too many tables")
	}
}

// oversizeShapeSlop pushes one run just past maxShapeRunBytes with a single
// strings.Repeat, keeping the regression test bounded and fast.
const oversizeShapeSlop = 16

// TestOversizeShapeRunFallsBack proves the maxShapeRunBytes cap in
// tryShapeOpenType is safe: a >1MB run against a real GSUB face with an
// effectful feature returns the documented fallback instead of hanging,
// exhausting memory, or panicking. The salt control maps small "a" to U+0251
// on this face, so an unchanged result on the big run must come from the cap.
// Latin needs no shaping, so the fallback is the input unchanged.
func TestOversizeShapeRunFallsBack(t *testing.T) {
	if testing.Short() {
		t.Skip("wall-clock fallback budget on an oversized run; skipped by make test-quick")
	}

	t.Parallel()

	fnt := bundledDejaVu(t)
	feats := ParseFontFeatureSettings(`"salt" 1`)

	if len(feats) != 1 {
		t.Fatalf("salt features = %d, want 1", len(feats))
	}

	if ShapeTextFontWithFeatures("a", fnt, feats) == "a" {
		t.Fatal("control: salt must reshape small a on this face")
	}

	big := strings.Repeat("a", maxShapeRunBytes+oversizeShapeSlop)

	if _, ok := tryShapeOpenType(big, fnt, feats, ""); ok {
		t.Fatal("tryShapeOpenType accepted an oversized run")
	}

	start := time.Now()
	got := ShapeTextFontWithFeatures(big, fnt, feats)
	elapsed := time.Since(start)

	if got != big {
		t.Fatalf("oversized Latin run: len %d, want %d unchanged", len(got), len(big))
	}

	if elapsed > 5*time.Second {
		t.Fatalf("oversized fallback took %v, want under 5s", elapsed)
	}

	t.Logf("oversized run (%d bytes) fell back unchanged in %v", len(big), elapsed)
}

// buildTwoTableDirectory builds a minimal SFNT header with two tables at the
// given offset/length pairs over a zero body.
func buildTwoTableDirectory(t *testing.T, off1, len1, off2, len2 int) []byte {
	t.Helper()

	bodyLen := off2 + len2 + 16
	data := make([]byte, sfntOffsetTableSize+2*sfntTableRecordSize+bodyLen)

	data[0], data[1], data[2], data[3] = 0, 1, 0, 0
	data[4], data[5] = 0, 2

	putTable := func(rec int, tag string, off, length int) {
		base := sfntOffsetTableSize + rec*sfntTableRecordSize
		copy(data[base:], tag)
		// Fixture offsets and lengths are small positive ints.
		binary.BigEndian.PutUint32(data[base+8:], uint32(off))     //nolint:gosec // small positive test fixture value
		binary.BigEndian.PutUint32(data[base+12:], uint32(length)) //nolint:gosec // small positive test fixture value
	}

	putTable(0, "head", off1, len1)
	putTable(1, "maxp", off2, len2)

	return data
}

func TestCompositeGlyphPointBudgetCapsAllocations(t *testing.T) {
	t.Parallel()

	// Build a tiny simple glyph (glyph 1) with 1000 points via flag repeat,
	// requiring zero delta bytes (X_SAME | Y_SAME).
	simple := make([]byte, glyfHeaderSize+2+2+8)
	binary.BigEndian.PutUint16(simple[0:], 1)    // numContours = 1
	binary.BigEndian.PutUint16(simple[10:], 999) // endPts[0] = 999 -> 1000 points
	binary.BigEndian.PutUint16(simple[12:], 0)   // instructionLength = 0
	flagByte := byte(glyfOnCurve | glyfRepeatFlag | glyfXSameOrPos | glyfYSameOrPos)
	// 4 repeat entries of 1+249 = 250 points each -> 1000 points.
	for i := range 4 {
		simple[14+2*i] = flagByte
		simple[14+2*i+1] = 249
	}

	// Build a composite glyph (glyph 2) referencing glyph 1 200 times (200,000 points).
	const repeats = 200
	comp := make([]byte, glyfHeaderSize+repeats*6)
	binary.BigEndian.PutUint16(comp[0:], 0xffff) // numContours = -1 (composite)
	for i := range repeats {
		off := glyfHeaderSize + i*6
		flags := uint16(glyfArgsXYValues)
		if i+1 < repeats {
			flags |= glyfMoreComponents
		}
		binary.BigEndian.PutUint16(comp[off:], flags)
		binary.BigEndian.PutUint16(comp[off+2:], 1) // child glyph 1
	}

	glyf := append(append([]byte(nil), simple...), comp...)
	loca := make([]byte, 4*4) // 3 glyphs (0, 1, 2) -> 4 uint32 offsets
	// glyph 0: [0, 0), glyph 1: [0, len(simple)), glyph 2: [len(simple), len(glyf))
	binary.BigEndian.PutUint32(loca[4:], 0)
	binary.BigEndian.PutUint32(loca[8:], uint32(len(simple))) //nolint:gosec // small test slice
	binary.BigEndian.PutUint32(loca[12:], uint32(len(glyf)))  //nolint:gosec // small test slice

	fnt := &Font{
		indexToLocFmt: 1,
		cmap:          map[uint32]uint16{'A': 2},
		tables: map[string][]byte{
			"glyf": glyf,
			"loca": loca,
		},
	}

	contours := fnt.GlyphContours('A')
	totalPts := 0
	for _, c := range contours {
		totalPts += len(c)
	}

	if totalPts == 0 || totalPts > maxGlyphPoints {
		t.Fatalf("total points = %d, want in (0, %d]", totalPts, maxGlyphPoints)
	}
}
