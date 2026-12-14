package svg

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/tdewolff/canvas"
)

// The CSS Fill and Stroke 3 stroke longhands the pinned canvas parser reads
// nothing for: stroke alignment and the dash fitting family. The layout
// engine bakes them onto the shape tag as attributes (or they arrive in a
// style attribute of a standalone SVG), and this file rewrites the shape
// into plain geometry the canvas can paint, the same way clip-path and
// paint-order are emulated.
//
//	stroke-alignment   center | inner | outer (stroke-align: inset | outset)
//	stroke-dash-justify / stroke-dashadjust
//	                   stretch | compress, with dashes | gaps
//	stroke-dash-corner / stroke-dashcorner
//	                   a length: a dash of that length is painted at every
//	                   vertex, centered on it (the two ends of an open path
//	                   start and end with one); the ordinary dashes fill the
//	                   sides between them
//
// An inner or outer stroke is the stroke outline at double width, cut to the
// inside or the outside of the shape with a boolean path operation. A dash
// that must be fitted or moved is cut out of the path as real geometry, so
// the canvas strokes finished pieces and no dash array is involved.
//
// Limits, each leaving the shape untouched: the shape must be a rect,
// circle, ellipse, line, polyline, polygon or path with plain numbers for
// geometry; inner and outer need every subpath closed and, when the stroke is
// dashed, a butt line cap; a clip-path or a paint-order on the tag keeps the
// original tag; properties set on a parent group are not read.

const (
	paintExtInner = "inner"
	paintExtOuter = "outer"
	// paintExtCornerAngle is the turn, in radians, from which two joined
	// segments count as a corner (about 10 degrees).
	paintExtCornerAngle = 0.17
	// paintExtMaxDashes bounds the dash intervals one subpath may produce.
	paintExtMaxDashes = 20000
	paintExtEpsilon   = 1e-6
	paintExtNone      = "none"
	paintExtStroke    = "stroke"
	paintExtFill      = "fill"
)

// paintExtNeedles are the names whose presence in a document makes the
// emulation worth a scan.
func paintExtNeedles() []string {
	return []string{
		"stroke-align", "stroke-dash-justify", "stroke-dash-corner", "stroke-dashadjust", "stroke-dashcorner",
		"fill-repeat", "fill-size", "fill-position", "fill-origin",
		"stroke-repeat", "stroke-size", "stroke-position", "stroke-origin",
	}
}

// paintExtMayRewrite reports whether data names a property this file reads.
func paintExtMayRewrite(data []byte) bool {
	for _, needle := range paintExtNeedles() {
		if bytesContainsFold(data, []byte(needle)) {
			return true
		}
	}

	return false
}

// paintExtReader reads a property from the style attribute first, then from
// the attribute of the same name.
type paintExtReader struct {
	index map[string]string
	style map[string]string
}

func newPaintExtReader(index map[string]string) paintExtReader {
	return paintExtReader{index: index, style: styleDeclarations(index["style"])}
}

// get returns the first non-empty value among names.
func (r paintExtReader) get(names ...string) string {
	for _, name := range names {
		if v := strings.TrimSpace(r.style[name]); v != "" {
			return v
		}

		if v := strings.TrimSpace(r.index[name]); v != "" {
			return v
		}
	}

	return ""
}

// paintExtSpec is what one shape asks for.
type paintExtSpec struct {
	align     string // "", inner or outer
	justify   string // "", stretch or compress
	justifyOn string // "", dashes or gaps ("" fits dashes and gaps together)
	corner    float64
	fill      paintExtTile
	stroke    paintExtTile
}

// any reports whether the spec asks for anything.
func (s paintExtSpec) any() bool {
	return s.align != "" || s.justify != "" || s.corner > 0 || s.fill.active() || s.stroke.active()
}

// paintExtRead reads the spec of one shape.
func paintExtRead(reader paintExtReader) paintExtSpec {
	spec := paintExtSpec{}

	switch strings.ToLower(reader.get("stroke-align")) {
	case "inset":
		spec.align = paintExtInner
	case "outset":
		spec.align = paintExtOuter
	case "center":
		spec.align = ""
	default:
		switch strings.ToLower(reader.get("stroke-alignment")) {
		case paintExtInner:
			spec.align = paintExtInner
		case paintExtOuter:
			spec.align = paintExtOuter
		}
	}

	for _, token := range strings.Fields(strings.ToLower(reader.get("stroke-dash-justify", "stroke-dashadjust"))) {
		switch token {
		case "stretch", "compress":
			spec.justify = token
		case "dashes", "gaps":
			spec.justifyOn = token
		}
	}

	if spec.justify == "" {
		spec.justifyOn = ""
	}

	if raw := reader.get("stroke-dash-corner", "stroke-dashcorner"); raw != "" && !strings.EqualFold(raw, paintExtNone) {
		if length, ok := paintExtLength(raw); ok && length > 0 {
			spec.corner = length
		}
	}

	spec.fill = paintExtReadTile(reader, paintExtFill)
	spec.stroke = paintExtReadTile(reader, paintExtStroke)

	return spec
}

// paintExtLength parses a CSS length in user units. Unitless numbers and px
// are the same here.
func paintExtLength(raw string) (float64, bool) {
	text := strings.ToLower(strings.TrimSpace(raw))
	factor := 1.0

	for _, unit := range []struct {
		suffix string
		factor float64
	}{
		{"px", 1}, {"pt", 96.0 / 72.0}, {"pc", 16}, {"mm", 96.0 / 25.4},
		{"cm", 96.0 / 2.54}, {"in", 96}, {"q", 96.0 / 101.6},
	} {
		if strings.HasSuffix(text, unit.suffix) {
			text = strings.TrimSuffix(text, unit.suffix)
			factor = unit.factor

			break
		}
	}

	num, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(num) || math.IsInf(num, 0) {
		return 0, false
	}

	return num * factor, true
}

// paintExtPropNames are the properties this file consumed.
func paintExtPropNames() []string {
	return []string{
		"stroke-align", "stroke-alignment", "stroke-dash-justify", "stroke-dash-corner",
		"stroke-dashadjust", "stroke-dashcorner",
		"fill-origin", "fill-position", "fill-repeat", "fill-size",
		"stroke-origin", "stroke-position", "stroke-repeat", "stroke-size",
	}
}

// paintExtDropNames are the attributes a rewritten copy no longer carries:
// the geometry, the parts the copies set themselves, and the properties this
// file consumed.
func paintExtDropNames() []string {
	names := []string{
		"id", "pathlength", "vector-effect", "paint-order", "fill-rule",
		"marker-start", "marker-mid", "marker-end",
	}

	return append(append(names, paintExtGeometryNames()...), paintExtPropNames()...)
}

// paintExtStrokeNames are the stroke attributes a fill-only copy drops.
func paintExtStrokeNames() []string {
	return []string{
		"stroke", "stroke-width", "stroke-opacity", "stroke-dasharray", "stroke-dashoffset",
		"stroke-linecap", "stroke-linejoin", "stroke-miterlimit",
	}
}

// paintExtCleanAttrs returns attrs without the named attributes, and without
// the same names inside a style attribute.
func paintExtCleanAttrs(attrs []emulateAttr, drop []string) []emulateAttr {
	out := make([]emulateAttr, 0, len(attrs))

	for _, attr := range attrs {
		low := strings.ToLower(attr.name)
		if emulateContains(drop, low) {
			continue
		}

		if low == "style" {
			for _, name := range drop {
				attr.value = emulateStripStyleProp(attr.value, name)
			}

			if attr.value == "" {
				continue
			}
		}

		out = append(out, attr)
	}

	return out
}

// paintExtShape builds the shape as a canvas path in user units, or nil.
func paintExtShape(name string, index map[string]string) *canvas.Path {
	switch name {
	case emulateLineTag:
		path := &canvas.Path{}
		path.MoveTo(emulateNum(index, "x1"), emulateNum(index, "y1"))
		path.LineTo(emulateNum(index, "x2"), emulateNum(index, "y2"))

		return path
	case "polyline":
		return paintExtPoints(index["points"], false)
	case "polygon":
		return paintExtPoints(index["points"], true)
	case emulatePathTag:
		path, err := canvas.ParseSVGPath(index["d"])
		if err != nil || path.Empty() {
			return nil
		}

		return path
	}

	return emulateShapeToPath(name, index)
}

// paintExtPoints reads a points list, strictly: a bad number gives nil.
func paintExtPoints(points string, closed bool) *canvas.Path {
	fields := strings.FieldsFunc(points, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t' || r == '\n' || r == '\r'
	})
	if len(fields) < 4 || len(fields)%2 != 0 {
		return nil
	}

	path := &canvas.Path{}

	for idx := 0; idx < len(fields); idx += 2 {
		x, errX := strconv.ParseFloat(fields[idx], 64)
		y, errY := strconv.ParseFloat(fields[idx+1], 64)

		if errX != nil || errY != nil {
			return nil
		}

		if idx == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}

	if closed {
		path.Close()
	}

	return path
}

// paintExtAllClosed reports whether every subpath of path is closed.
func paintExtAllClosed(path *canvas.Path) bool {
	for _, sub := range path.Split() {
		if !sub.Closed() {
			return false
		}
	}

	return true
}

// paintExtStrokeSpec is the stroke of one shape.
type paintExtStrokeSpec struct {
	paint  string
	width  float64
	opaque string // stroke-opacity as written, or ""
	capper canvas.Capper
	joiner canvas.Joiner
	butt   bool
	dashes []float64
	offset float64
}

// visible reports whether the stroke paints at all.
func (s paintExtStrokeSpec) visible() bool {
	return s.paint != "" && !strings.EqualFold(s.paint, paintExtNone) && s.width > 0
}

// paintExtReadStroke reads the stroke attributes of a tag.
func paintExtReadStroke(reader paintExtReader) paintExtStrokeSpec {
	spec := paintExtStrokeSpec{width: 1, capper: canvas.ButtCap, butt: true}

	if fields := strings.Fields(reader.get(paintExtStroke)); len(fields) > 0 {
		spec.paint = fields[0]
	}

	if raw := reader.get("stroke-width"); raw != "" {
		if width, ok := paintExtLength(raw); ok {
			spec.width = width
		}
	}

	spec.opaque = reader.get("stroke-opacity")

	switch strings.ToLower(reader.get("stroke-linecap")) {
	case "round":
		spec.capper, spec.butt = canvas.RoundCap, false
	case "square":
		spec.capper, spec.butt = canvas.SquareCap, false
	}

	limit := 4.0

	if raw := reader.get("stroke-miterlimit"); raw != "" {
		if num, err := strconv.ParseFloat(raw, 64); err == nil && num >= 1 {
			limit = num
		}
	}

	switch strings.ToLower(reader.get("stroke-linejoin")) {
	case "round":
		spec.joiner = canvas.RoundJoin
	case "bevel":
		spec.joiner = canvas.BevelJoin
	case "arcs":
		spec.joiner = canvas.ArcsJoin
	case "miter-clip":
		spec.joiner = canvas.MiterJoiner{GapJoiner: nil, Limit: limit}
	default:
		spec.joiner = canvas.MiterJoiner{GapJoiner: canvas.BevelJoin, Limit: limit}
	}

	spec.dashes = paintExtDashArray(reader.get("stroke-dasharray"))

	if raw := reader.get("stroke-dashoffset"); raw != "" {
		spec.offset, _ = paintExtLength(raw)
	}

	return spec
}

// paintExtDashArray parses stroke-dasharray into an even-length list, or nil
// for none, a bad value, a negative entry or a zero total.
func paintExtDashArray(raw string) []float64 {
	if raw == "" || strings.EqualFold(raw, paintExtNone) {
		return nil
	}

	fields := strings.FieldsFunc(raw, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' })
	if len(fields) == 0 {
		return nil
	}

	list := make([]float64, 0, len(fields)*2)
	total := 0.0

	for _, field := range fields {
		num, ok := paintExtLength(field)
		if !ok || num < 0 {
			return nil
		}

		list = append(list, num)
		total += num
	}

	if total <= 0 {
		return nil
	}

	if len(list)%2 == 1 {
		list = append(list, list...)
	}

	return list
}

// paintExtFitDashes stretches or compresses the dash list so a whole number of
// periods fits the subpath. A closed subpath fits n periods exactly. An open
// one fits n periods and a final dash, so it starts and ends on a dash. The
// list stays as it was when the fit is not possible.
func paintExtFitDashes(dashes []float64, length float64, closed bool, mode, target string) []float64 {
	if mode == "" || length <= 0 {
		return dashes
	}

	var dashSum, gapSum float64

	for idx, v := range dashes {
		if idx%2 == 0 {
			dashSum += v
		} else {
			gapSum += v
		}
	}

	period := dashSum + gapSum
	scaled, other := period, 0.0 // sum of what scales, sum of what stays
	dashScales := true

	switch target {
	case "dashes":
		scaled, other = dashSum, gapSum
	case "gaps":
		scaled, other, dashScales = gapSum, dashSum, false
	}

	if scaled <= 0 || period <= 0 {
		return dashes
	}

	span, tail := length, 0.0

	if !closed {
		span, tail = length-dashes[0], dashes[0]
	}

	if span <= 0 {
		return dashes
	}

	count := math.Floor(span / period)
	if mode == "compress" {
		count = math.Ceil(span / period)
	}

	if count < 1 {
		return dashes
	}

	// count * (other + s*scaled) + tail', with tail' = tail * s when the first
	// dash scales and tail otherwise, equals length.
	num := length - count*other
	den := count * scaled

	if tail > 0 {
		if dashScales {
			den += tail
		} else {
			num -= tail
		}
	}

	if den <= 0 || num <= 0 {
		return dashes
	}

	factor := num / den
	out := make([]float64, len(dashes))

	for idx, v := range dashes {
		isDash := idx%2 == 0
		if target == "" || (target == "dashes" && isDash) || (target == "gaps" && !isDash) {
			v *= factor
		}

		out[idx] = v
	}

	return out
}

// paintExtIntervals lists the dash spans along a subpath of the given length.
func paintExtIntervals(length float64, dashes []float64, offset float64) [][2]float64 {
	period := 0.0
	for _, v := range dashes {
		period += v
	}

	if period <= 0 || length <= 0 {
		return nil
	}

	off := math.Mod(offset, period)
	if off < 0 {
		off += period
	}

	idx := 0

	for off >= dashes[idx] && off > 0 {
		off -= dashes[idx]
		idx = (idx + 1) % len(dashes)
	}

	pos := -off

	var spans [][2]float64

	for steps := 0; pos < length; steps++ {
		if steps > paintExtMaxDashes {
			return nil
		}

		end := pos + dashes[idx]

		if idx%2 == 0 {
			lo, hi := math.Max(pos, 0), math.Min(end, length)
			if hi-lo > paintExtEpsilon {
				spans = append(spans, [2]float64{lo, hi})
			}
		}

		pos = end
		idx = (idx + 1) % len(dashes)
	}

	return spans
}

// paintExtCorners returns the arc length of every corner of one subpath, the
// subpath length, and whether the wrap-around of a closed subpath is a corner.
func paintExtCorners(sub *canvas.Path) ([]float64, float64, bool) {
	var (
		corners         []float64
		total           float64
		prevDir, first  canvas.Point
		havePrev, wrapC bool
	)

	scan := sub.Scanner()

	for scan.Scan() {
		seg := paintExtSegment(scan)
		if seg == nil {
			continue
		}

		length := seg.Length()
		if length < paintExtEpsilon {
			continue
		}

		start, end := paintExtSegmentDirs(seg)

		if havePrev {
			if paintExtTurn(prevDir, start) > paintExtCornerAngle {
				corners = append(corners, total)
			}
		} else {
			first = start
		}

		prevDir, havePrev = end, true
		total += length
	}

	if sub.Closed() && havePrev {
		wrapC = paintExtTurn(prevDir, first) > paintExtCornerAngle
	}

	return corners, total, wrapC
}

// paintExtSegment returns the current scanner segment as a path, or nil for a
// move. A close is its straight line back to the start.
func paintExtSegment(scan *canvas.PathScanner) *canvas.Path {
	switch scan.Cmd() {
	case canvas.MoveToCmd:
		return nil
	case canvas.CloseCmd:
		seg := &canvas.Path{}
		seg.MoveTo(scan.Start().X, scan.Start().Y)
		seg.LineTo(scan.End().X, scan.End().Y)

		return seg
	}

	return scan.Path()
}

// paintExtSegmentDirs returns the unit directions at the start and end of one
// segment, read from its flattened polyline.
func paintExtSegmentDirs(seg *canvas.Path) (canvas.Point, canvas.Point) {
	pts := seg.Flatten(canvas.Tolerance).Coords()
	if len(pts) < 2 {
		return canvas.Point{}, canvas.Point{}
	}

	var start, end canvas.Point

	for idx := 1; idx < len(pts); idx++ {
		if dir := pts[idx].Sub(pts[idx-1]); dir.Length() > paintExtEpsilon {
			start = dir.Norm(1)

			break
		}
	}

	for idx := len(pts) - 1; idx >= 1; idx-- {
		if dir := pts[idx].Sub(pts[idx-1]); dir.Length() > paintExtEpsilon {
			end = dir.Norm(1)

			break
		}
	}

	return start, end
}

// paintExtTurn is the angle between two unit directions.
func paintExtTurn(a, b canvas.Point) float64 {
	dot := a.X*b.X + a.Y*b.Y
	if dot > 1 {
		dot = 1
	} else if dot < -1 {
		dot = -1
	}

	return math.Acos(dot)
}

// paintExtCornerSpans lays the dashes out around the vertices the way
// stroke-dash-corner asks: a dash of the given length is painted at every
// vertex. A closed shape centers each corner dash on its vertex; an open one
// starts its first corner dash at the start of the path and ends its last at
// the end. The ordinary dash pattern then fills each side between two corner
// dashes, its dash and gap lengths scaled evenly so a whole number of dashes
// fits with a gap at both ends. ok is false when the subpath has no vertex to
// place a dash on (a circle), so the caller keeps its normal dashes.
func paintExtCornerSpans(
	corners []float64, length float64, closed, wrap bool, size float64, dashes []float64,
) ([][2]float64, bool) {
	if len(dashes) < 2 || size <= 0 || length <= paintExtEpsilon {
		return nil, false
	}

	half := size / 2

	var stops []float64 // vertex positions in order

	if closed {
		if wrap {
			stops = append(stops, 0)
		}

		stops = append(stops, corners...)
		if wrap {
			stops = append(stops, length)
		}
	} else {
		stops = append(append([]float64{0}, corners...), length)
	}

	if len(stops) < 2 {
		return nil, false
	}

	// cover[i] is the corner dash at stops[i]: centered on it, except the two
	// ends of an open path.
	cover := make([][2]float64, len(stops))

	for idx, pos := range stops {
		lo, hi := pos-half, pos+half

		switch {
		case !closed && idx == 0:
			lo, hi = 0, size
		case !closed && idx == len(stops)-1:
			lo, hi = length-size, length
		}

		cover[idx] = [2]float64{math.Max(lo, 0), math.Min(hi, length)}
	}

	var spans [][2]float64

	for _, span := range cover {
		if span[1]-span[0] > paintExtEpsilon {
			spans = append(spans, span)
		}
	}

	dash, gap := dashes[0], dashes[1]
	period := dash + gap

	for idx := 0; idx+1 < len(stops); idx++ {
		start, end := cover[idx][1], cover[idx+1][0]

		room := end - start
		if room <= paintExtEpsilon || period <= 0 {
			continue
		}

		count := math.Floor((room-gap)/period + 0.5)
		if count < 1 {
			continue
		}

		scale := room / (count*dash + (count+1)*gap)
		for k := 0.0; k < count; k++ {
			lo := start + scale*(gap+k*period)
			spans = append(spans, [2]float64{lo, lo + scale*dash})
		}
	}

	return paintExtMergeSpans(spans), true
}

// paintExtMergeSpans sorts spans and joins the ones that touch or overlap.
func paintExtMergeSpans(spans [][2]float64) [][2]float64 {
	sort.Slice(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })

	out := spans[:0:0]

	for _, span := range spans {
		if n := len(out); n > 0 && span[0] <= out[n-1][1]+paintExtEpsilon {
			out[n-1][1] = math.Max(out[n-1][1], span[1])

			continue
		}

		out = append(out, span)
	}

	return out
}

// paintExtDashPath cuts the dash spans out of one subpath. A closed subpath
// whose last and first spans touch the seam gets them joined, like the canvas
// dasher does.
func paintExtDashPath(sub *canvas.Path, spans [][2]float64, length float64) *canvas.Path {
	if len(spans) == 0 {
		return &canvas.Path{}
	}

	if len(spans) == 1 && spans[0][0] <= paintExtEpsilon && spans[0][1] >= length-paintExtEpsilon {
		return sub
	}

	var cuts []float64

	for _, span := range spans {
		if span[0] > paintExtEpsilon {
			cuts = append(cuts, span[0])
		}

		if span[1] < length-paintExtEpsilon {
			cuts = append(cuts, span[1])
		}
	}

	edges := append(append([]float64{0}, cuts...), length)
	pieces := sub.SplitAt(cuts...)
	isDash := make([]bool, len(pieces))

	for idx := range pieces {
		if idx+1 >= len(edges) {
			break
		}

		mid := (edges[idx] + edges[idx+1]) / 2
		for _, span := range spans {
			if span[0] <= mid && mid <= span[1] {
				isDash[idx] = true

				break
			}
		}
	}

	out := &canvas.Path{}
	last := len(pieces) - 1
	join := sub.Closed() && last > 0 && isDash[0] && isDash[last]

	for idx, piece := range pieces {
		if !isDash[idx] || (join && (idx == 0 || idx == last)) {
			continue
		}

		out = out.Append(piece)
	}

	if join {
		out = out.Append(pieces[last].Join(pieces[0]))
	}

	return out
}

// paintExtCenterline returns the stroke centerline: the shape itself, or its
// dashes after fitting and corner covering. ok is false when nothing changed
// is needed or the dashes cannot be cut.
func paintExtCenterline(shape *canvas.Path, stroke paintExtStrokeSpec, spec paintExtSpec) (*canvas.Path, bool) {
	if len(stroke.dashes) == 0 {
		return shape, true
	}

	out := &canvas.Path{}

	for _, sub := range shape.Split() {
		corners, length, wrap := paintExtCorners(sub)
		if length <= paintExtEpsilon {
			continue
		}

		dashes, offset := stroke.dashes, stroke.offset

		if spec.justify != "" {
			dashes = paintExtFitDashes(dashes, length, sub.Closed(), spec.justify, spec.justifyOn)
			offset = 0
		}

		var spans [][2]float64

		if spec.corner > 0 {
			spans, _ = paintExtCornerSpans(corners, length, sub.Closed(), wrap && sub.Closed(), spec.corner, stroke.dashes)
		}

		if spans == nil {
			spans = paintExtIntervals(length, dashes, offset)
			if spans == nil {
				return nil, false
			}
		}

		out = out.Append(paintExtDashPath(sub, spans, length))
	}

	return out, true
}

// paintExtSafe runs fn and turns a canvas panic into a failed call.
func paintExtSafe(fn func() *canvas.Path) (out *canvas.Path) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()

	return fn()
}
