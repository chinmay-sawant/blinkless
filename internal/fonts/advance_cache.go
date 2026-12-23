package fonts

import (
	"math"
	"sync"
)

// maxAdvUnitsCacheEntries bounds the per-Font advance-units cache. A trade
// price table reuses a dozen distinct runes; a large CJK document can exceed
// the cap, in which case new runes compute without storing so the map cannot
// grow with the document.
const maxAdvUnitsCacheEntries = 2048

// initialAdvUnitsCacheEntries sizes a fresh per-Font advance-units map. A
// trade price table reuses a dozen distinct runes; the map grows no further
// than maxAdvUnitsCacheEntries.
const initialAdvUnitsCacheEntries = 64

// maxScaledFaces bounds the scaled faces cached on one Font. A document with a
// dozen sizes stays far below the cap, while a hostile size sweep stops
// storing instead of pinning one entry per distinct size.
const maxScaledFaces = 256

// maxScaledPointsEntries bounds one ScaledFace points-advance map. It mirrors
// maxAdvUnitsCacheEntries so a large CJK document cannot grow the map with
// the document.
const maxScaledPointsEntries = 2048

// initialScaledPointsEntries sizes a fresh ScaledFace points-advance map.
const initialScaledPointsEntries = 64

// cachedAdvanceUnits returns the cached advance width in font units for r.
func (f *Font) cachedAdvanceUnits(runeValue rune) (float64, bool) {
	f.advMu.RLock()
	defer f.advMu.RUnlock()

	if len(f.advUnits) == 0 {
		return 0, false
	}

	units, ok := f.advUnits[runeValue]

	return units, ok
}

// storeAdvanceUnits records the advance width in font units for r unless the
// cache is full.
func (f *Font) storeAdvanceUnits(runeValue rune, units float64) {
	f.advMu.Lock()
	defer f.advMu.Unlock()

	if f.advUnits == nil {
		f.advUnits = make(map[rune]float64, initialAdvUnitsCacheEntries)
	}

	if len(f.advUnits) >= maxAdvUnitsCacheEntries {
		return
	}

	f.advUnits[runeValue] = units
}

// advanceUnitsUncached computes the advance width in font units for r with a
// single cmap lookup, matching Advance.
func (f *Font) advanceUnitsUncached(runeValue rune) float64 {
	if len(f.advance) == 0 {
		return 0
	}

	g := f.GlyphID(runeValue)
	if g == 0 && runeValue > maxLatin1Code {
		// The PDF writer shows '?' for a character no face covers, so
		// measure what it paints: .notdef is narrower and lines would
		// overrun their box.
		g = f.GlyphID('?')
	}

	if int(g) >= len(f.advance) {
		return float64(f.advance[0])
	}

	return float64(f.advance[g])
}

// advanceUnits returns the advance width in font units for r, serving
// repeated runes from the per-Font cache.
func (f *Font) advanceUnits(runeValue rune) float64 {
	if f.asciiReady && uint32(runeValue) < 128 { //nolint:gosec // negative runes wrap above 127
		if len(f.advance) == 0 {
			return 0
		}

		return float64(f.asciiAdv[runeValue])
	}

	if units, ok := f.cachedAdvanceUnits(runeValue); ok {
		return units
	}

	units := f.advanceUnitsUncached(runeValue)
	f.storeAdvanceUnits(runeValue, units)

	return units
}

// ScaledFace is one face at one size with a shared points-advance cache. Face
// and Size are immutable after creation. Advance is safe for concurrent use,
// and SharedScaledFace shares each instance across layouts.
type ScaledFace struct {
	face     *Font
	size     float64
	asciiPts [128]float64
	hasASCII bool
	mu       sync.RWMutex
	points   map[rune]float64
}

// newScaledFace constructs a ScaledFace and precomputes the lock-free ASCII
// advance table using the exact IEEE-754 formula as GlyphAdvancePoints.
func newScaledFace(face *Font, size float64) *ScaledFace {
	scaled := &ScaledFace{
		face: face,
		size: size,
	}
	if face != nil && isValidScaleSize(size) {
		face.ensureParsed()
		if face.asciiReady && face.unitsPerEm > 0 && len(face.advance) > 0 {
			upem := float64(face.unitsPerEm)
			for r := range 128 {
				scaled.asciiPts[r] = float64(face.asciiAdv[r]) / upem * size
			}

			scaled.hasASCII = true
		}
	}

	return scaled
}

// Face returns the underlying face.
func (s *ScaledFace) Face() *Font {
	if s == nil {
		return nil
	}

	return s.face
}

// Size returns the requested size in points.
func (s *ScaledFace) Size() float64 {
	if s == nil {
		return 0
	}

	return s.size
}

// Advance returns the advance width in points for r at the face size, serving
// repeated runes from the shared points cache.
func (s *ScaledFace) Advance(runeValue rune) float64 {
	if s == nil || s.face == nil {
		return 0
	}

	if s.hasASCII && uint32(runeValue) < 128 { //nolint:gosec // negative runes wrap above 127
		return s.asciiPts[runeValue]
	}

	s.mu.RLock()

	if len(s.points) > 0 {
		if value, ok := s.points[runeValue]; ok {
			s.mu.RUnlock()

			return value
		}
	}

	s.mu.RUnlock()

	value := s.face.GlyphAdvancePoints(runeValue, s.size)

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.points == nil {
		s.points = make(map[rune]float64, initialScaledPointsEntries)
	}

	if existing, ok := s.points[runeValue]; ok {
		return existing
	}

	if len(s.points) >= maxScaledPointsEntries {
		return value
	}

	s.points[runeValue] = value

	return value
}

// MeasureSimpleASCII sums point advances for a printable ASCII string (0x20..0x7E)
// covered entirely by this face. It returns ok=false if any byte is outside
// printable ASCII or lacks a glyph in s.face, letting the caller fall back to
// the general rune loop. The sum is left-to-right IEEE-754 float64 addition,
// bit-exact with calling Advance per rune.
func (s *ScaledFace) MeasureSimpleASCII(text string) (width float64, spaceCount int, ok bool) {
	if s == nil || !s.hasASCII {
		return 0, 0, false
	}

	glyphs := &s.face.asciiGlyph
	pts := &s.asciiPts

	for i := range len(text) {
		b := text[i]
		if b < 0x20 || b >= 0x7f {
			return 0, 0, false
		}

		if b == ' ' {
			spaceCount++
		} else if glyphs[b] == 0 {
			return 0, 0, false
		}

		width += pts[b]
	}

	return width, spaceCount, true
}

// SharedScaledFace returns the shared scaled face for one resolved face at one
// size. Identical requests return the same pointer, so their points-advance
// caches survive across layouts. A nil face or a non-positive or non-finite
// size bypasses the cache with a transient instance. When the face already
// holds maxScaledFaces sizes, the call also returns a transient instance that
// still measures correctly.
//
// The cache lives on the Font, not in a process-global map, so an unloaded
// font (and the scaled faces that point back at it) is garbage collected as
// one unit instead of being pinned by a global key.
func SharedScaledFace(face *Font, size float64) *ScaledFace {
	if face == nil || !isValidScaleSize(size) {
		return &ScaledFace{
			face: face,
			size: size,
		}
	}

	bits := math.Float64bits(size)

	face.scaledMu.RLock()
	cached, ok := face.scaledFaces[bits]
	face.scaledMu.RUnlock()

	if ok {
		return cached
	}

	face.scaledMu.Lock()
	defer face.scaledMu.Unlock()

	if cached, ok := face.scaledFaces[bits]; ok {
		return cached
	}

	scaled := newScaledFace(face, size)

	if len(face.scaledFaces) >= maxScaledFaces {
		return scaled
	}

	if face.scaledFaces == nil {
		face.scaledFaces = make(map[uint64]*ScaledFace)
	}

	face.scaledFaces[bits] = scaled

	return scaled
}

// isValidScaleSize reports whether size can key the shared cache: finite and
// positive, matching the layout zoom contract.
func isValidScaleSize(size float64) bool {
	if math.IsNaN(size) || math.IsInf(size, 0) {
		return false
	}

	return size > 0
}
