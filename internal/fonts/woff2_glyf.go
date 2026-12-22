package fonts

import "encoding/binary"

// This file reverses the two WOFF2 table transforms (W3C WOFF2 sections 5.1,
// 5.3 and 5.4). Every read goes through woff2Stream, which turns an
// out-of-range read into a sticky failure instead of a panic.

const (
	woff2GlyfHeaderSize = 36
	woff2OverlapFlag    = 1 // optionFlags bit: overlapSimpleBitmap present

	woff2CompositeArgsAreWords = 0x0001
	woff2CompositeHasScale     = 0x0008
	woff2CompositeMore         = 0x0020
	woff2CompositeHasXYScale   = 0x0040
	woff2CompositeHas2x2       = 0x0080
	woff2CompositeHasInstr     = 0x0100

	woff2FlagOnCurve = 0x01
	woff2FlagXShort  = 0x02
	woff2FlagYShort  = 0x04
	woff2FlagXSame   = 0x10
	woff2FlagYSame   = 0x20
	woff2FlagOverlap = 0x40
	woff2MaxPoints   = 0xFFFF

	locaShortMax   = 2 * 0xFFFF
	headMinLen     = 54
	headLocaFormat = 50
)

// woff2Stream is a bounds-checked big-endian cursor.
type woff2Stream struct {
	data []byte
	bad  bool
}

// take returns the next n bytes, or nil after marking the stream bad.
func (s *woff2Stream) take(n int) []byte {
	if s.bad || n < 0 || n > len(s.data) {
		s.bad = true

		return nil
	}

	out := s.data[:n]
	s.data = s.data[n:]

	return out
}

func (s *woff2Stream) u8() int {
	b := s.take(1)
	if b == nil {
		return 0
	}

	return int(b[0])
}

func (s *woff2Stream) u16() int {
	b := s.take(2)
	if b == nil {
		return 0
	}

	return int(binary.BigEndian.Uint16(b))
}

func (s *woff2Stream) i16() int {
	return int(int16(uint16(s.u16()))) //nolint:gosec // reinterpreting the stored bits
}

// u255 reads the WOFF2 255UInt16 encoding.
func (s *woff2Stream) u255() int {
	const (
		wordCode      = 253
		oneMoreTwice  = 254
		oneMoreSingle = 255
		lowest        = 253
	)

	switch code := s.u8(); code {
	case wordCode:
		return s.u16()
	case oneMoreSingle:
		return s.u8() + lowest
	case oneMoreTwice:
		return s.u8() + lowest*2
	default:
		return code
	}
}

// reverseWOFF2Transforms rewrites transformed glyf, loca and hmtx parts in
// place with their ordinary SFNT form.
func reverseWOFF2Transforms(tables []woff2Table, parts [][]byte) error {
	index := make(map[string]int, len(tables))
	for i, table := range tables {
		index[table.tag] = i
	}

	glyfAt, hasGlyf := index["glyf"]
	locaAt, hasLoca := index["loca"]
	glyfTransformed := hasGlyf && tables[glyfAt].transformed

	if glyfTransformed != (hasLoca && tables[locaAt].transformed) {
		return errWOFF2Glyf
	}

	var xMins []int16

	if glyfTransformed {
		glyf, err := reverseWOFF2Glyf(parts[glyfAt])
		if err != nil {
			return err
		}

		headAt, ok := index["head"]
		if !ok || len(parts[headAt]) < headMinLen {
			return errWOFF2Glyf
		}

		loca, format := buildLoca(glyf.offsets, glyf.indexFormat)
		if uint32(len(glyf.offsets))*(2<<glyf.indexFormat) != tables[locaAt].origLength { //nolint:gosec // bounded
			return errWOFF2Glyf
		}

		binary.BigEndian.PutUint16(parts[headAt][headLocaFormat:], format)
		parts[glyfAt], parts[locaAt], xMins = glyf.table, loca, glyf.xMins
	}

	hmtxAt, ok := index["hmtx"]
	if !ok || !tables[hmtxAt].transformed {
		return nil
	}

	// Omitted side bearings are the glyph xMin values, which only the glyf
	// transform hands us.
	if !glyfTransformed {
		return errWOFF2Transform
	}

	hheaAt, hasHhea := index["hhea"]
	if !hasHhea || len(parts[hheaAt]) < 36 {
		return errWOFF2Hmtx
	}

	hmtx, err := reverseWOFF2Hmtx(parts[hmtxAt], int(binary.BigEndian.Uint16(parts[hheaAt][34:36])), xMins)
	if err != nil {
		return err
	}

	parts[hmtxAt] = hmtx

	return nil
}

// woff2Glyf is a rebuilt glyf table with the data loca and hmtx need.
type woff2Glyf struct {
	table       []byte
	offsets     []uint32 // numGlyphs+1 glyf offsets
	xMins       []int16
	indexFormat uint16
}

// woff2GlyfStreams are the substreams of one transformed glyf table.
type woff2GlyfStreams struct {
	contours, points, flags, glyphs, composites, bboxes, instructions woff2Stream

	bboxBitmap, overlapBitmap []byte
}

func reverseWOFF2Glyf(data []byte) (woff2Glyf, error) {
	header := woff2Stream{data: data}
	header.u16() // reserved
	options := header.u16()
	numGlyphs := header.u16()
	indexFormat := header.u16()

	var streams woff2GlyfStreams

	targets := []*woff2Stream{
		&streams.contours, &streams.points, &streams.flags, &streams.glyphs,
		&streams.composites, &streams.bboxes, &streams.instructions,
	}
	sizes := make([]int, len(targets))

	for i := range sizes {
		size := header.take(4)
		if size == nil || binary.BigEndian.Uint32(size) > maxTableLen {
			return woff2Glyf{}, errWOFF2Glyf
		}

		sizes[i] = int(binary.BigEndian.Uint32(size))
	}

	for i, target := range targets {
		target.data = header.take(sizes[i])
	}

	if options&woff2OverlapFlag != 0 {
		streams.overlapBitmap = header.take((numGlyphs + 7) / 8)
	}

	streams.bboxBitmap = streams.bboxes.take(4 * ((numGlyphs + 31) / 32))

	if header.bad || streams.bboxes.bad || len(header.data) != 0 || indexFormat > 1 ||
		len(streams.contours.data) != 2*numGlyphs {
		return woff2Glyf{}, errWOFF2Glyf
	}

	out := woff2Glyf{
		offsets:     make([]uint32, 1, numGlyphs+1),
		xMins:       make([]int16, numGlyphs),
		indexFormat: uint16(indexFormat), //nolint:gosec // 0 or 1
	}

	for glyph := range numGlyphs {
		start := len(out.table)

		xMin, err := streams.appendGlyph(&out.table, glyph)
		if err != nil {
			return woff2Glyf{}, err
		}

		out.xMins[glyph] = xMin

		if (len(out.table)-start)%2 != 0 {
			out.table = append(out.table, 0)
		}

		if len(out.table) > maxTableLen {
			return woff2Glyf{}, errWOFF2SFNTTooLarge
		}

		out.offsets = append(out.offsets, uint32(len(out.table))) //nolint:gosec // capped above
	}

	return out, nil
}

func bitmapBit(bitmap []byte, n int) bool {
	return n/8 < len(bitmap) && bitmap[n/8]&(0x80>>(n%8)) != 0
}

// appendGlyph appends one glyf record and returns its xMin.
func (s *woff2GlyfStreams) appendGlyph(out *[]byte, glyph int) (int16, error) {
	contours := s.contours.i16()
	explicit := bitmapBit(s.bboxBitmap, glyph)

	var bbox []byte
	if explicit {
		bbox = s.bboxes.take(8)
		if bbox == nil {
			return 0, errWOFF2Glyf
		}
	}

	switch {
	case contours == 0:
		if explicit {
			return 0, errWOFF2Glyf
		}

		return 0, nil
	case contours > 0:
		return s.appendSimple(out, glyph, contours, bbox)
	case contours == -1 && explicit:
		return s.appendComposite(out, bbox)
	default:
		return 0, errWOFF2Glyf
	}
}

func (s *woff2GlyfStreams) appendComposite(out *[]byte, bbox []byte) (int16, error) {
	start := s.composites.data
	instructed := false

	for {
		flags := s.composites.u16()
		s.composites.u16() // glyph index

		args := 2
		if flags&woff2CompositeArgsAreWords != 0 {
			args = 4
		}

		switch {
		case flags&woff2CompositeHasScale != 0:
			args += 2
		case flags&woff2CompositeHasXYScale != 0:
			args += 4
		case flags&woff2CompositeHas2x2 != 0:
			args += 8
		}

		s.composites.take(args)

		instructed = instructed || flags&woff2CompositeHasInstr != 0

		if s.composites.bad {
			return 0, errWOFF2Glyf
		}

		if flags&woff2CompositeMore == 0 {
			break
		}
	}

	components := start[:len(start)-len(s.composites.data)]

	*out = append(*out, 0xFF, 0xFF)
	*out = append(*out, bbox...)
	*out = append(*out, components...)

	if instructed {
		length := s.glyphs.u255()
		code := s.instructions.take(length)

		if s.glyphs.bad || s.instructions.bad {
			return 0, errWOFF2Glyf
		}

		*out = binary.BigEndian.AppendUint16(*out, uint16(length)) //nolint:gosec // 255UInt16 is at most 0xFFFF
		*out = append(*out, code...)
	}

	return int16(binary.BigEndian.Uint16(bbox)), nil //nolint:gosec // stored int16 bits
}

// glyfPoint is one decoded outline point as a delta from the previous one.
type glyfPoint struct {
	dx, dy  int
	onCurve bool
}

// triplet decodes one point of the WOFF2 triplet encoding.
func (s *woff2GlyfStreams) triplet(flag int) glyfPoint {
	onCurve := flag&0x80 == 0
	flag &= 0x7f

	sign := func(bit, value int) int {
		if bit&1 != 0 {
			return value
		}

		return -value
	}

	var dx, dy int

	switch {
	case flag < 10:
		dy = sign(flag, ((flag&14)<<7)+s.glyphs.u8())
	case flag < 20:
		dx = sign(flag, (((flag-10)&14)<<7)+s.glyphs.u8())
	case flag < 84:
		b0, b1 := flag-20, s.glyphs.u8()
		dx = sign(flag, 1+(b0&0x30)+(b1>>4))
		dy = sign(flag>>1, 1+((b0&0x0c)<<2)+(b1&0x0f))
	case flag < 120:
		b0, b1, b2 := flag-84, s.glyphs.u8(), s.glyphs.u8()
		dx = sign(flag, 1+((b0/12)<<8)+b1)
		dy = sign(flag>>1, 1+(((b0%12)>>2)<<8)+b2)
	case flag < 124:
		b0, b1, b2 := s.glyphs.u8(), s.glyphs.u8(), s.glyphs.u8()
		dx = sign(flag, (b0<<4)+(b1>>4))
		dy = sign(flag>>1, ((b1&0x0f)<<8)+b2)
	default:
		x, y := s.glyphs.u16(), s.glyphs.u16()
		dx = sign(flag, x)
		dy = sign(flag>>1, y)
	}

	return glyfPoint{dx: dx, dy: dy, onCurve: onCurve}
}

func (s *woff2GlyfStreams) appendSimple(out *[]byte, glyph, contours int, bbox []byte) (int16, error) {
	// Each contour takes at least one byte of the nPoints stream.
	if contours > len(s.points.data) {
		return 0, errWOFF2Glyf
	}

	ends := make([]byte, 0, 2*contours)
	total := 0

	for range contours {
		count := s.points.u255()
		total += count

		if s.points.bad || count == 0 || total > woff2MaxPoints {
			return 0, errWOFF2Glyf
		}

		ends = binary.BigEndian.AppendUint16(ends, uint16(total-1)) //nolint:gosec // total <= 0xFFFF
	}

	flags := s.flags.take(total)
	if flags == nil {
		return 0, errWOFF2Glyf
	}

	var (
		outFlags   = make([]byte, total)
		xs, ys     []byte
		x, y       int
		xMin, yMin = 32767, 32767
		xMax, yMax = -32768, -32768
	)

	for i, raw := range flags {
		point := s.triplet(int(raw))
		x, y = x+point.dx, y+point.dy

		if s.glyphs.bad || !fitsInt16(point.dx) || !fitsInt16(point.dy) || !fitsInt16(x) || !fitsInt16(y) {
			return 0, errWOFF2Glyf
		}

		xMin, yMin = min(xMin, x), min(yMin, y)
		xMax, yMax = max(xMax, x), max(yMax, y)

		if point.onCurve {
			outFlags[i] = woff2FlagOnCurve
		}

		var xFlag, yFlag byte

		xs, xFlag = appendCoord(xs, point.dx, woff2FlagXShort, woff2FlagXSame)
		ys, yFlag = appendCoord(ys, point.dy, woff2FlagYShort, woff2FlagYSame)
		outFlags[i] |= xFlag | yFlag
	}

	if bitmapBit(s.overlapBitmap, glyph) {
		outFlags[0] |= woff2FlagOverlap
	}

	length := s.glyphs.u255()
	code := s.instructions.take(length)

	if s.glyphs.bad || s.instructions.bad {
		return 0, errWOFF2Glyf
	}

	if bbox == nil {
		for _, v := range [...]int{xMin, yMin, xMax, yMax} {
			bbox = binary.BigEndian.AppendUint16(bbox, uint16(v)) //nolint:gosec // checked by fitsInt16
		}
	}

	*out = binary.BigEndian.AppendUint16(*out, uint16(contours)) //nolint:gosec // contours <= 32767
	*out = append(*out, bbox...)
	*out = append(*out, ends...)
	*out = binary.BigEndian.AppendUint16(*out, uint16(length)) //nolint:gosec // 255UInt16 is at most 0xFFFF
	*out = append(*out, code...)
	*out = append(*out, outFlags...)
	*out = append(*out, xs...)
	*out = append(*out, ys...)

	return int16(binary.BigEndian.Uint16(bbox)), nil //nolint:gosec // stored int16 bits
}

func fitsInt16(v int) bool { return v >= -32768 && v <= 32767 }

// appendCoord writes one coordinate delta and returns its glyf flag bits.
func appendCoord(out []byte, delta int, short, same byte) ([]byte, byte) {
	switch {
	case delta == 0:
		return out, same
	case delta > 0 && delta <= 0xff:
		return append(out, byte(delta)), short | same
	case delta < 0 && delta >= -0xff:
		return append(out, byte(-delta)), short
	default:
		return binary.BigEndian.AppendUint16(out, uint16(delta)), 0 //nolint:gosec // checked by fitsInt16
	}
}

// buildLoca encodes glyph offsets. A short table that our glyph encoding
// outgrew is upgraded to the long format.
func buildLoca(offsets []uint32, format uint16) ([]byte, uint16) {
	if offsets[len(offsets)-1] > locaShortMax {
		format = 1
	}

	out := make([]byte, 0, 4*len(offsets))

	for _, off := range offsets {
		if format == 0 {
			out = binary.BigEndian.AppendUint16(out, uint16(off/2)) //nolint:gosec // off <= locaShortMax
		} else {
			out = binary.BigEndian.AppendUint32(out, off)
		}
	}

	return out, format
}

func reverseWOFF2Hmtx(data []byte, numHMetrics int, xMins []int16) ([]byte, error) {
	stream := woff2Stream{data: data}
	flags := stream.u8()

	// Bits 0 and 1 mark an omitted array; the rest are reserved.
	if flags == 0 || flags > 3 || numHMetrics < 1 || numHMetrics > len(xMins) {
		return nil, errWOFF2Hmtx
	}

	advances := stream.take(2 * numHMetrics)

	var proportional, monospaced []byte
	if flags&1 == 0 {
		proportional = stream.take(2 * numHMetrics)
	}

	if flags&2 == 0 {
		monospaced = stream.take(2 * (len(xMins) - numHMetrics))
	}

	if stream.bad || len(stream.data) != 0 {
		return nil, errWOFF2Hmtx
	}

	out := make([]byte, 0, 2*numHMetrics+2*len(xMins))

	for i, xMin := range xMins {
		stored, first := proportional, 0

		if i < numHMetrics {
			out = append(out, advances[2*i:2*i+2]...)
		} else {
			stored, first = monospaced, numHMetrics
		}

		if stored == nil {
			out = binary.BigEndian.AppendUint16(out, uint16(xMin)) //nolint:gosec // int16 bits
		} else {
			out = append(out, stored[2*(i-first):2*(i-first)+2]...)
		}
	}

	return out, nil
}
