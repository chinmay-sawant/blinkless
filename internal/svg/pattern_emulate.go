package svg

import (
	"bytes"
	"math"
	"strings"

	"github.com/tdewolff/canvas"

	"github.com/chinmay-sawant/blinkless/internal/tilelayout"
)

// SVG <pattern> paint. The pinned canvas parser reads fill="url(#pattern)" as
// no paint and fills black, so a shape painted by a simple pattern is rebuilt
// here: the pattern's shapes are repeated across the shape's bounds, each copy
// intersected with the shape, and written as plain filled paths. Covered: a
// pattern in userSpaceOnUse units (the default is objectBoundingBox, which is
// left alone) with x, y, width and height, and children that are rect, circle,
// ellipse, path, polygon, polyline or line shapes. A fill-size on the painted
// shape rescales the tile. patternTransform, nested patterns and patterns that
// reference another pattern stay unpainted as before.

// svgPatternKid is one shape inside a <pattern>.
type svgPatternKid struct {
	name  string
	attrs []emulateAttr
}

// svgPattern is one userSpaceOnUse pattern tile.
type svgPattern struct {
	x, y, w, h float64
	kids       []svgPatternKid
}

func patternMayExist(data []byte) bool {
	return bytesContainsFold(data, []byte("<pattern"))
}

// patternCollect indexes the simple patterns of data by id.
func patternCollect(data []byte) map[string]*svgPattern {
	pats := map[string]*svgPattern{}

	var open *svgPattern

	pos, tags := 0, 0

	for pos < len(data) && tags < maxEmulateTags {
		tags++

		rel := bytes.IndexByte(data[pos:], '<')
		if rel < 0 {
			break
		}

		start := pos + rel

		end, ok := emulateTagEnd(data, start)
		if !ok {
			break
		}

		pos = end + 1

		if bytes.HasPrefix(data[start:], []byte("</")) {
			if strings.EqualFold(strings.TrimSpace(string(data[start+2:end])), "pattern") {
				open = nil
			}

			continue
		}

		name, attrs, selfClose := emulateParseTag(data, start, end)
		if name == "pattern" {
			open = nil
			if selfClose {
				continue
			}

			open = patternFromAttrs(emulateAttrMap(attrs))
			if open != nil {
				pats[emulateAttrMap(attrs)["id"]] = open
			}

			continue
		}

		if open != nil && emulateIsShape(name) {
			open.kids = append(open.kids, svgPatternKid{name: name, attrs: attrs})
		}
	}

	return pats
}

func patternFromAttrs(index map[string]string) *svgPattern {
	if index["id"] == "" || index["patterntransform"] != "" || index["href"] != "" || index["xlink:href"] != "" {
		return nil
	}

	if units := strings.ToLower(strings.TrimSpace(index["patternunits"])); units != "userspaceonuse" {
		return nil
	}

	pat := &svgPattern{}

	var ok1, ok2 bool

	pat.w, ok1 = patternLength(index["width"])
	pat.h, ok2 = patternLength(index["height"])

	if !ok1 || !ok2 || pat.w <= tilelayout.Epsilon || pat.h <= tilelayout.Epsilon {
		return nil
	}

	pat.x, _ = patternLength(index["x"])
	pat.y, _ = patternLength(index["y"])

	return pat
}

// patternLength reads a plain number or px length.
func patternLength(raw string) (float64, bool) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return 0, false
	}

	number, unit := splitNumberUnit(raw)
	if math.IsNaN(number) || (unit != "" && unit != "px") {
		return 0, false
	}

	return number, true
}

// emulatePatternFill paints a leaf shape whose fill is a simple pattern. It
// reports false when the fill is not such a pattern or the tiles would be too
// many, leaving the shape to the normal path.
func emulatePatternFill(
	name string, attrs []emulateAttr, index map[string]string, ctx *paintExtCtx,
) (out string, handled bool) {
	if ctx == nil || len(ctx.pats) == 0 {
		return "", false
	}

	defer func() {
		if recover() != nil {
			out, handled = "", false
		}
	}()

	reader := newPaintExtReader(index)

	fields := strings.Fields(reader.get(paintExtFill))
	if len(fields) == 0 {
		return "", false
	}

	pat := ctx.pats[paintExtPaintID(fields[0])]
	if pat == nil || len(pat.kids) == 0 {
		return "", false
	}

	shape := paintExtShape(name, index)
	if shape == nil || shape.Empty() {
		return "", false
	}

	rule := canvas.NonZero
	if emulateEvenOddRequested(index) {
		rule = canvas.EvenOdd
	}

	area := emulateSafeSettle(shape, rule)
	if area == nil || area.Empty() {
		return "", false
	}

	tileW, tileH := pat.w, pat.h
	if size := patternFillSize(reader.get("fill-size"), pat); size[0] > 0 {
		tileW, tileH = size[0], size[1]
	}

	bounds := area.FastBounds()
	scaleX, scaleY := tileW/pat.w, tileH/pat.h
	firstX := math.Floor((bounds.X0-pat.x)/tileW) * tileW
	firstY := math.Floor((bounds.Y0-pat.y)/tileH) * tileH
	cols := int(math.Ceil((bounds.X1-pat.x-firstX)/tileW)) + 0
	rows := int(math.Ceil((bounds.Y1-pat.y-firstY)/tileH)) + 0

	if cols < 1 || rows < 1 || cols*rows > tilelayout.MaxTiles {
		return "", false
	}

	var text strings.Builder

	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			originX := pat.x + firstX + float64(col)*tileW
			originY := pat.y + firstY + float64(row)*tileH

			for _, kid := range pat.kids {
				text.WriteString(patternKidPiece(kid, area, originX, originY, scaleX, scaleY))
			}
		}
	}

	if stroke := strings.TrimSpace(reader.get(paintExtStroke)); stroke != "" && !strings.EqualFold(stroke, paintExtNone) {
		text.WriteString(emulateTagText(name, attrs, map[string]string{"fill": paintExtNone}))
	}

	return text.String(), true
}

// patternFillSize reads fill-size as one or two lengths. Zero means none.
func patternFillSize(raw string, pat *svgPattern) [2]float64 {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(raw)))
	if len(fields) == 0 || len(fields) > 2 {
		return [2]float64{}
	}

	width, ok := patternLength(fields[0])
	if !ok || width <= tilelayout.Epsilon {
		return [2]float64{}
	}

	height := width * pat.h / pat.w
	if len(fields) == 2 {
		if height, ok = patternLength(fields[1]); !ok || height <= tilelayout.Epsilon {
			return [2]float64{}
		}
	}

	return [2]float64{width, height}
}

// patternKidPiece writes one pattern child placed in one tile, cut to area.
func patternKidPiece(kid svgPatternKid, area *canvas.Path, originX, originY, scaleX, scaleY float64) string {
	index := emulateAttrMap(kid.attrs)

	path := paintExtShape(kid.name, index)
	if path == nil || path.Empty() {
		return ""
	}

	placed := path.Copy().Scale(scaleX, scaleY).Translate(originX, originY)

	rule := canvas.NonZero
	if emulateEvenOddRequested(index) {
		rule = canvas.EvenOdd
	}

	settled := emulateSafeSettle(placed, rule)
	if settled == nil || settled.Empty() {
		return ""
	}

	piece := emulateSafeAnd(settled, area)
	if piece == nil || piece.Empty() {
		return ""
	}

	d := piece.ToSVG()
	if d == "" {
		return ""
	}

	set := map[string]string{"d": d}
	if _, has := index["fill"]; !has && styleDeclarations(index["style"])["fill"] == "" {
		set["fill"] = "black"
	}

	return emulateTagText(emulatePathTag, kid.attrs, set,
		"points", "x", "y", "width", "height", "rx", "ry", "cx", "cy", "r", "x1", "y1", "x2", "y2",
		"transform", "fill-rule", "clip-path")
}
