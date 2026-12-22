package fonts

// CFF outlines are rewritten as TrueType outlines right after WOFF2
// reconstruction, so every later consumer (shaping, rasterizers, the PDF
// writer and its subsetter) sees an ordinary glyf font. The CFF bytes are
// untrusted. Every offset is bounds checked, and the charstring interpreter
// runs on a work budget, because nested subroutine calls can otherwise expand
// a small font into practically endless work.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"

	ps "github.com/go-text/typesetting/font/cff/interpreter"
	ot "github.com/go-text/typesetting/font/opentype"
)

var (
	errCFF       = errors.New("fonts: malformed or unsupported CFF table")
	errCFFBudget = errors.New("fonts: CFF outlines exceed the work limit")
)

const (
	// cffWorkBudget caps the charstring work of one font: one unit per
	// operator plus one per operand on the stack. A 65,535 glyph CJK face
	// needs a few million units.
	cffWorkBudget = 16 << 20
	// cffMaxSegments caps the path segments of one glyph.
	cffMaxSegments = 1 << 14
	// cffMaxPoints and cffMaxContours are the glyf format limits.
	cffMaxPoints   = math.MaxUint16
	cffMaxContours = math.MaxInt16
	// cffMaxLocalSubrs caps the local subroutines of all font DICTs together.
	cffMaxLocalSubrs = 1 << 18
	// cffMaxPieces caps the quadratics that replace one cubic.
	cffMaxPieces = 16

	cffMaxp1Size    = 32
	cffMaxp1Version = 0x00010000
	cffSfntVersion  = 0x00010000
	cffHeaderMin    = 4

	// DICT operators; two-byte operators are offset by cffEscaped.
	cffEscaped       = 1 << 8
	cffOpCharStrings = 17
	cffOpPrivate     = 18
	cffOpSubrs       = 19
	cffOpROS         = cffEscaped | 30
	cffOpFDArray     = cffEscaped | 36
	cffOpFDSelect    = cffEscaped | 37
)

// cffFont is the part of a CFF table that outline conversion needs.
type cffFont struct {
	charStrings [][]byte
	globalSubrs [][]byte
	localSubrs  [][][]byte // one set per font DICT
	fdSelect    []byte     // font DICT per glyph; nil when there is only one
}

// convertCFFTables replaces the "CFF " table of a reconstructed WOFF2 font
// with glyf and loca tables and rewrites maxp, head and the hmtx side
// bearings to match.
func convertCFFTables(tables []woff2Table, parts [][]byte) (outTables []woff2Table, outParts [][]byte, err error) {
	defer func() {
		// The charstring helpers index the operand stack without checks.
		if recover() != nil {
			outTables, outParts, err = nil, nil, errCFF
		}
	}()

	index := make(map[string][]byte, len(tables))
	for i, table := range tables {
		index[table.tag] = parts[i]
	}

	head := slices.Clone(index[headTableTag])
	maxp := index["maxp"]

	if len(head) < headTableMinSize || len(maxp) < 6 {
		return nil, nil, errCFF
	}

	font, err := parseCFF(index["CFF "])
	if err != nil {
		return nil, nil, err
	}

	numGlyphs := int(binary.BigEndian.Uint16(maxp[4:6]))
	if numGlyphs == 0 || numGlyphs > len(font.charStrings) {
		return nil, nil, errCFF
	}

	tolerance := math.Max(1, float64(binary.BigEndian.Uint16(head[18:20]))/1000)

	glyphs, err := font.glyfOutlines(numGlyphs, tolerance)
	if err != nil {
		return nil, nil, err
	}

	loca := make([]uint32, numGlyphs+1)
	glyf := make([]byte, 0, glyphs.size)

	for _, outline := range padOutlines(glyphs.outlines, loca) {
		glyf = append(glyf, outline...)
	}

	binary.BigEndian.PutUint16(head[50:52], 1) // long loca

	rebuilt := map[string][]byte{
		headTableTag: head,
		"maxp":       glyphs.maxp(numGlyphs),
		"glyf":       glyf,
		"loca":       encodeUint32Slice(loca),
	}

	if hmtx, hhea := index["hmtx"], index["hhea"]; len(hhea) >= hheaTableMinSize {
		rebuilt["hmtx"] = withSideBearings(hmtx, int(binary.BigEndian.Uint16(hhea[34:36])), glyphs.xMins)
	}

	for i, table := range tables {
		switch table.tag {
		case "CFF ", "VORG", "glyf", "loca":
			continue
		}

		data := parts[i]
		if replacement, ok := rebuilt[table.tag]; ok {
			data = replacement
		}

		outTables, outParts = append(outTables, table), append(outParts, data)
	}

	for _, tag := range []string{"glyf", "loca"} {
		outTables, outParts = append(outTables, woff2Table{tag: tag}), append(outParts, rebuilt[tag])
	}

	return outTables, outParts, nil
}

type cffGlyphs struct {
	outlines              [][]byte
	xMins                 []int16
	size                  int
	maxPoints, maxContour int
}

func (g *cffGlyphs) maxp(numGlyphs int) []byte {
	out := make([]byte, cffMaxp1Size)
	binary.BigEndian.PutUint32(out[0:4], cffMaxp1Version)
	binary.BigEndian.PutUint16(out[4:6], uint16(numGlyphs))     //nolint:gosec // read from a uint16
	binary.BigEndian.PutUint16(out[6:8], uint16(g.maxPoints))   //nolint:gosec // capped at cffMaxPoints
	binary.BigEndian.PutUint16(out[8:10], uint16(g.maxContour)) //nolint:gosec // capped at cffMaxContours
	binary.BigEndian.PutUint16(out[14:16], 2)                   // maxZones

	return out
}

// withSideBearings returns a copy of hmtx whose left side bearings equal the
// new glyph xMin values.
func withSideBearings(hmtx []byte, numLong int, xMins []int16) []byte {
	out := slices.Clone(hmtx)

	for glyph, xMin := range xMins {
		at := glyph*bytesPerHMetric + uint16Bytes
		if glyph >= numLong {
			at = numLong*bytesPerHMetric + (glyph-numLong)*uint16Bytes
		}

		if at+uint16Bytes <= len(out) {
			binary.BigEndian.PutUint16(out[at:], uint16(xMin)) //nolint:gosec // two's complement bit pattern
		}
	}

	return out
}

func (f *cffFont) glyfOutlines(numGlyphs int, tolerance float64) (*cffGlyphs, error) {
	out := &cffGlyphs{outlines: make([][]byte, numGlyphs), xMins: make([]int16, numGlyphs)}
	handler := &cffCharstring{budget: cffWorkBudget}

	var machine ps.Machine

	for glyph := range numGlyphs {
		fd := 0
		if f.fdSelect != nil {
			fd = int(f.fdSelect[glyph])
		}

		if fd >= len(f.localSubrs) {
			return nil, errCFF
		}

		handler.path = ps.CharstringReader{}

		if err := machine.Run(f.charStrings[glyph], f.localSubrs[fd], f.globalSubrs, handler); err != nil {
			return nil, fmt.Errorf("fonts: CFF glyph %d: %w", glyph, err)
		}

		contours := quadraticContours(handler.path.Segments, tolerance)
		points := 0

		for _, contour := range contours {
			points += len(contour)
		}

		if points > cffMaxPoints || len(contours) > cffMaxContours {
			return nil, errCFF
		}

		encoded := encodeSimpleGlyf(contours)
		if len(encoded) > 0 {
			out.xMins[glyph] = int16(binary.BigEndian.Uint16(encoded[2:4])) //nolint:gosec // int16 bit pattern
		}

		out.size += paddedLen(len(encoded))
		if out.size > maxTableLen {
			return nil, errWOFF2SFNTTooLarge
		}

		out.outlines[glyph] = encoded
		out.maxPoints = max(out.maxPoints, points)
		out.maxContour = max(out.maxContour, len(contours))
	}

	return out, nil
}

// quadraticContours turns a CFF path (lines and cubics) into glyf contours.
func quadraticContours(segments []ot.Segment, tolerance float64) [][]glyfPt {
	var (
		contours [][]glyfPt
		current  []glyfPt
		last     ot.SegmentPoint
	)

	flush := func() {
		if len(current) > 0 {
			contours = append(contours, current)
			current = nil
		}
	}

	for _, seg := range segments {
		switch seg.Op {
		case ot.SegmentOpMoveTo:
			flush()

			last = seg.Args[0]
			current = append(current, segmentPoint(last, true))
		case ot.SegmentOpLineTo:
			last = seg.Args[0]
			current = append(current, segmentPoint(last, true))
		case ot.SegmentOpQuadTo, ot.SegmentOpCubeTo:
			// Type 2 charstrings only produce cubics.
			current = appendCubic(current, last, seg.Args, tolerance)
			last = seg.Args[2]
		}
	}

	flush()

	return contours
}

// appendCubic approximates one cubic with as many quadratics as keep the
// error under tolerance font units.
func appendCubic(out []glyfPt, from ot.SegmentPoint, args [3]ot.SegmentPoint, tolerance float64) []glyfPt {
	x := [4]float64{float64(from.X), float64(args[0].X), float64(args[1].X), float64(args[2].X)}
	y := [4]float64{float64(from.Y), float64(args[0].Y), float64(args[1].Y), float64(args[2].Y)}
	// A single quadratic is off by at most sqrt(3)/36 of the third difference,
	// and the error falls with the cube of the piece count.
	deviation := math.Sqrt(3) / 36 * math.Hypot(x[3]-3*x[2]+3*x[1]-x[0], y[3]-3*y[2]+3*y[1]-y[0])

	pieces := 1
	if want := math.Ceil(math.Cbrt(deviation / tolerance)); want > 1 {
		pieces = int(math.Min(want, cffMaxPieces))
	}

	step := 1 / float64(pieces)

	for piece := range pieces {
		start, end := float64(piece)*step, float64(piece+1)*step
		x0, dx0 := cubicAt(x, start)
		x1, dx1 := cubicAt(x, end)
		y0, dy0 := cubicAt(y, start)
		y1, dy1 := cubicAt(y, end)
		// Quadratic control point matching both end tangents of this piece.
		ctrlX := (x0+x1)/2 + (dx0-dx1)*step/4
		ctrlY := (y0+y1)/2 + (dy0-dy1)*step/4

		out = append(out,
			segmentPoint(ot.SegmentPoint{X: float32(ctrlX), Y: float32(ctrlY)}, false),
			segmentPoint(ot.SegmentPoint{X: float32(x1), Y: float32(y1)}, true))
	}

	return out
}

// cubicAt returns the value and derivative of one Bezier axis at t.
func cubicAt(p [4]float64, t float64) (float64, float64) {
	u := 1 - t

	return u*u*u*p[0] + 3*u*u*t*p[1] + 3*u*t*t*p[2] + t*t*t*p[3],
		3*u*u*(p[1]-p[0]) + 6*u*t*(p[2]-p[1]) + 3*t*t*(p[3]-p[2])
}

// cffCharstring interprets Type 2 charstrings into path segments.
type cffCharstring struct {
	path   ps.CharstringReader
	budget int
}

// Context implements ps.OperatorHandler.
func (*cffCharstring) Context() ps.Context { return ps.Type2Charstring }

// Apply implements ps.OperatorHandler. Every operator, including subroutine
// calls, passes through here, so the budget bounds the whole expansion.
func (c *cffCharstring) Apply(state *ps.Machine, op ps.Operator) error {
	c.budget -= 1 + int(state.ArgStack.Top)
	if c.budget < 0 || len(c.path.Segments) > cffMaxSegments {
		return errCFFBudget
	}

	var err error

	if op.IsEscaped {
		switch op.Operator {
		case 34:
			err = c.path.Hflex(state)
		case 35:
			err = c.path.Flex(state)
		case 36:
			err = c.path.Hflex1(state)
		case 37:
			err = c.path.Flex1(state)
		default:
			err = errCFF
		}

		state.ArgStack.Clear()

		return err
	}

	switch op.Operator {
	case 10:
		return ps.LocalSubr(state) //nolint:wrapcheck // passed through to Run
	case 29:
		return ps.GlobalSubr(state) //nolint:wrapcheck // passed through to Run
	case 11:
		return state.Return() //nolint:wrapcheck // passed through to Run
	case 14:
		c.path.ClosePath()

		return ps.ErrInterrupt
	case 19, 20:
		c.path.Hintmask(state)

		return nil
	case 1, 18:
		c.path.Hstem(state)
	case 3, 23:
		c.path.Vstem(state)
	case 4:
		err = c.path.Vmoveto(state)
	case 21:
		err = c.path.Rmoveto(state)
	case 22:
		err = c.path.Hmoveto(state)
	case 5:
		c.path.Rlineto(state)
	case 6:
		c.path.Hlineto(state)
	case 7:
		c.path.Vlineto(state)
	case 8:
		c.path.Rrcurveto(state)
	case 24:
		err = c.path.Rcurveline(state)
	case 25:
		err = c.path.Rlinecurve(state)
	case 26:
		c.path.Vvcurveto(state)
	case 27:
		c.path.Hhcurveto(state)
	case 30:
		c.path.Vhcurveto(state)
	case 31:
		c.path.Hvcurveto(state)
	default:
		err = errCFF
	}

	state.ArgStack.Clear()

	return err //nolint:wrapcheck // passed through to Run
}
