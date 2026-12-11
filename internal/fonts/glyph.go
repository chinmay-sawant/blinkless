package fonts

import (
	"encoding/binary"
)

// GlyphPoint is one TrueType contour point in font units.
type GlyphPoint struct {
	X, Y float64
	On   bool // on-curve
}

// GlyphContours returns the outline contours for rune r in font units
// (y-up). Missing glyphs return nil.
func (f *Font) GlyphContours(r rune) [][]GlyphPoint {
	g := f.GlyphID(r)
	if g == 0 && r != 0 {
		return nil
	}

	budget := maxCompositeComponents
	pointBudget := maxGlyphPoints

	return f.glyphContoursID(g, 0, 0, 1, 1, 0, &budget, &pointBudget)
}

// maxCompositeDepth stops a composite glyph that includes itself, or a
// chain longer than a real face uses, from recursing until the stack dies.
const maxCompositeDepth = 32

// maxCompositeComponents bounds the components one glyph may expand to. The
// depth cap alone does not: a composite listing itself twice would still make
// 2^32 calls. A real face uses a handful of components per glyph.
const maxCompositeComponents = 4096

// maxGlyphPoints bounds the total contour points allocated across all simple
// components of one glyph so a small composite font cannot trigger gigabyte
// allocations by repeating a large simple glyph thousands of times.
const maxGlyphPoints = 65536

func (f *Font) glyphContoursID(
	glyphID uint16, deltaX, deltaY, scaleX, scaleY float64, depth int, budget, pointBudget *int,
) [][]GlyphPoint {
	if depth > maxCompositeDepth || *budget <= 0 || *pointBudget <= 0 {
		return nil
	}

	*budget--

	raw := f.glyphOutline(glyphID)
	if len(raw) < glyfHeaderSize {
		return nil
	}

	numContours := int16(binary.BigEndian.Uint16(raw[0:2])) //nolint:gosec // numContours is int16 per glyf spec
	if numContours < 0 {
		return f.compositeContours(raw, deltaX, deltaY, scaleX, scaleY, depth, budget, pointBudget)
	}

	return f.simpleContours(raw, int(numContours), deltaX, deltaY, scaleX, scaleY, pointBudget)
}

// decodeAxis reads the delta-encoded coordinates for one axis of a simple
// glyph. shortFlag/signFlag select the X or Y encoding bits; the shared byte
// position advances as the format requires (X deltas precede Y deltas).
func decodeAxis(raw, flags []byte, pos, nPts int, shortFlag, signFlag byte) ([]float64, int, bool) {
	vals := make([]float64, nPts)

	var posVal int16

	for idx := range nPts {
		flag := flags[idx]
		if flag&shortFlag != 0 { // *_SHORT_VECTOR
			if pos >= len(raw) {
				return nil, pos, false
			}

			val := int16(raw[pos])
			pos++

			if flag&signFlag == 0 {
				val = -val
			}

			posVal += val
		} else if flag&signFlag == 0 { // signed 16-bit delta
			if pos+2 > len(raw) {
				return nil, pos, false
			}

			posVal += int16(binary.BigEndian.Uint16(raw[pos:])) //nolint:gosec // delta is int16 per glyf spec
			pos += 2
		}

		vals[idx] = float64(posVal)
	}

	return vals, pos, true
}

// readEndPts reads the end-point indices of a simple glyph's contours.
func readEndPts(raw []byte, numContours int) ([]int, bool) {
	if numContours == 0 || len(raw) < glyfHeaderSize+uint16Bytes*numContours {
		return nil, false
	}

	endPts := make([]int, numContours)
	for i := range numContours {
		endPts[i] = int(binary.BigEndian.Uint16(raw[glyfHeaderSize+uint16Bytes*i:]))
	}

	return endPts, true
}

// decodeGlyphFlags expands the (possibly repeated) point-flag bytes,
// skipping the instruction block that follows them.
func decodeGlyphFlags(raw []byte, pos, nPts int) ([]byte, int, bool) {
	if pos+2 > len(raw) {
		return nil, pos, false
	}

	insLen := int(binary.BigEndian.Uint16(raw[pos:]))

	pos += uint16Bytes + insLen
	if pos > len(raw) {
		return nil, pos, false
	}

	flags := make([]byte, nPts)

	for idx := 0; idx < nPts; {
		if pos >= len(raw) {
			return nil, pos, false
		}

		flag := raw[pos]
		pos++
		flags[idx] = flag
		idx++

		if flag&glyfRepeatFlag != 0 { // REPEAT
			if pos >= len(raw) {
				return nil, pos, false
			}

			rep := int(raw[pos])
			pos++

			for r := 0; r < rep && idx < nPts; r++ {
				flags[idx] = flag
				idx++
			}
		}
	}

	return flags, pos, true
}

// assembleContours groups the decoded point coordinates into contours.
func assembleContours(
	endPts []int,
	xsVal, ysVal []float64,
	flags []byte,
	scaleX, scaleY, deltaX, deltaY float64,
) [][]GlyphPoint {
	out := make([][]GlyphPoint, 0, len(endPts))

	start := 0
	for _, end := range endPts {
		if end < start || end >= len(xsVal) {
			break
		}

		c := make([]GlyphPoint, 0, end-start+1)
		for i := start; i <= end; i++ {
			c = append(c, GlyphPoint{X: xsVal[i]*scaleX + deltaX, Y: ysVal[i]*scaleY + deltaY, On: flags[i]&glyfOnCurve != 0})
		}

		out = append(out, c)
		start = end + 1
	}

	return out
}

func (f *Font) simpleContours(
	raw []byte, numContours int, deltaX, deltaY, scaleX, scaleY float64, pointBudget *int,
) [][]GlyphPoint {
	endPts, valid := readEndPts(raw, numContours)
	if !valid {
		return nil
	}

	nPts := endPts[numContours-1] + 1
	if nPts > *pointBudget {
		return nil
	}

	*pointBudget -= nPts

	flags, pos, valid := decodeGlyphFlags(raw, glyfHeaderSize+uint16Bytes*numContours, nPts)
	if !valid {
		return nil
	}

	xsVal, pos, valid := decodeAxis(raw, flags, pos, nPts, glyfXShortVector, glyfXSameOrPos)
	if !valid {
		return nil
	}

	ysVal, _, valid := decodeAxis(raw, flags, pos, nPts, glyfYShortVector, glyfYSameOrPos)
	if !valid {
		return nil
	}

	return assembleContours(endPts, xsVal, ysVal, flags, scaleX, scaleY, deltaX, deltaY)
}

// readComponentArgs decodes a composite component's argument words.
func readComponentArgs(raw []byte, pos int, flags uint16) (float64, float64, int, bool) {
	if flags&glyfArgWords != 0 { // ARG_1_AND_2_ARE_WORDS
		if pos+uint32Bytes > len(raw) {
			return 0, 0, pos, false
		}

		axVal, ayVal := 0.0, 0.0
		if flags&glyfArgsXYValues != 0 { // ARGS_ARE_XY_VALUES
			axVal = float64(int16(binary.BigEndian.Uint16(raw[pos:])))   //nolint:gosec // args are int16 per glyf spec
			ayVal = float64(int16(binary.BigEndian.Uint16(raw[pos+2:]))) //nolint:gosec // args are int16 per glyf spec
		}

		return axVal, ayVal, pos + uint32Bytes, true
	}

	if pos+int16Bytes > len(raw) {
		return 0, 0, pos, false
	}

	axVal, ayVal := 0.0, 0.0
	if flags&glyfArgsXYValues != 0 {
		axVal = float64(int8(raw[pos]))   //nolint:gosec // composite XY offsets are signed bytes; reinterpretation is intended
		ayVal = float64(int8(raw[pos+1])) //nolint:gosec // composite XY offsets are signed bytes; reinterpretation is intended
	}

	return axVal, ayVal, pos + int16Bytes, true
}

// decodeCompositeComponent reads a composite glyph component's offset and
// scale values from raw at pos, returning them plus the next position.
func decodeCompositeComponent(raw []byte, pos int, flags uint16) (float64, float64, float64, float64, int, bool) {
	axVal, ayVal, next, ok := readComponentArgs(raw, pos, flags)
	if !ok {
		return 0, 0, 1, 1, next, false
	}

	csxVal, csyVal := 1.0, 1.0
	pos = next

	switch {
	case flags&glyfHaveScale != 0: // WE_HAVE_A_SCALE
		if pos+scaleBytes > len(raw) {
			return 0, 0, 1, 1, pos, false
		}

		s := f2dot14(raw, pos)
		csxVal, csyVal = s, s
		pos += scaleBytes
	case flags&glyfHaveXYScale != 0: // WE_HAVE_AN_X_AND_Y_SCALE
		if pos+xyScaleBytes > len(raw) {
			return 0, 0, 1, 1, pos, false
		}

		csxVal = f2dot14(raw, pos)
		csyVal = f2dot14(raw, pos+scaleBytes)
		pos += xyScaleBytes
	case flags&glyfHaveTwoByTwo != 0: // WE_HAVE_A_TWO_BY_TWO
		if pos+twoByTwoBytes > len(raw) {
			return 0, 0, 1, 1, pos, false
		}
		// approximate with x/y scales only
		csxVal = f2dot14(raw, pos)
		csyVal = f2dot14(raw, pos+twoByTwoSecondOff)
		pos += twoByTwoBytes
	}

	return axVal, ayVal, csxVal, csyVal, pos, true
}

// f2dot14 decodes a TrueType F2DOT14 scale value.
func f2dot14(raw []byte, pos int) float64 {
	//nolint:gosec // scale is F2DOT14 per glyf spec
	return float64(int16(binary.BigEndian.Uint16(raw[pos:]))) / f2dot14Scale
}

func (f *Font) compositeContours(
	raw []byte, deltaX, deltaY, scaleX, scaleY float64, depth int, budget, pointBudget *int,
) [][]GlyphPoint {
	var out [][]GlyphPoint

	pos := glyfHeaderSize
	for pos+uint32Bytes <= len(raw) {
		flags := binary.BigEndian.Uint16(raw[pos:])
		child := binary.BigEndian.Uint16(raw[pos+2:])

		axVal, ayVal, csxVal, csyVal, next, ok := decodeCompositeComponent(raw, pos+uint32Bytes, flags)
		if !ok {
			break
		}

		pos = next

		sub := f.glyphContoursID(
			child, deltaX+axVal*scaleX, deltaY+ayVal*scaleY, scaleX*csxVal, scaleY*csyVal, depth+1, budget, pointBudget,
		)
		out = append(out, sub...)

		if flags&glyfMoreComponents == 0 { // MORE_COMPONENTS
			break
		}
	}

	return out
}
