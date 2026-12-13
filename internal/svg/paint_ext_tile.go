package svg

import (
	"bytes"
	"math"
	"strconv"
	"strings"

	"github.com/tdewolff/canvas"

	"github.com/chinmay-sawant/blinkless/internal/tilelayout"
)

// Tiling of a gradient paint: fill-repeat, fill-size, fill-position and
// fill-origin, and the stroke- twins. The canvas paints one gradient across
// the bounding box of whatever it fills. To repeat the gradient the shape (or
// its stroke outline) is cut into one piece per tile, and each piece gets a
// copy of the gradient mapped onto its own tile. Only a url(#id) paint that
// names a plain linearGradient or radialGradient in objectBoundingBox units
// can tile: a color has nothing to repeat, and a pattern or a gradient in
// userSpaceOnUse units is left alone.

// paintExtMaxTiles bounds the tiles one paint may need.
const paintExtMaxTiles = tilelayout.MaxTiles

// paintExtTile is one paint's tiling properties, first layer only.
type paintExtTile struct {
	origin, repeat, size, position string
}

// active reports whether any tiling property is set.
func (t paintExtTile) active() bool {
	return t.origin != "" || t.repeat != "" || t.size != "" || t.position != ""
}

func paintExtReadTile(reader paintExtReader, prefix string) paintExtTile {
	first := func(name string) string {
		value, _, _ := strings.Cut(reader.get(prefix+"-"+name), ",")

		return strings.ToLower(strings.TrimSpace(value))
	}

	return paintExtTile{
		origin: first("origin"), repeat: first("repeat"), size: first("size"), position: first("position"),
	}
}

// paintExtOriginBox is the box the tiles are placed in. A stroke-box adds half
// the stroke width on every side. The CSS boxes a bare SVG shape does not have
// map as the masking spec says: content-box and padding-box to the fill box,
// border-box to the stroke box.
func paintExtOriginBox(origin string, fillBox canvas.Rect, strokeWidth float64) canvas.Rect {
	if origin != "stroke-box" && origin != "border-box" {
		return fillBox
	}

	half := strokeWidth / 2

	return canvas.Rect{X0: fillBox.X0 - half, Y0: fillBox.Y0 - half, X1: fillBox.X1 + half, Y1: fillBox.Y1 + half}
}

// paintExtTileRects lays the tiles out. box is the origin box and cover the
// area the paint has to reach. ok is false for a value it cannot honor or for
// a layout of more than paintExtMaxTiles tiles. A gradient has no intrinsic
// size, so auto, cover and contain are the origin box. The math is shared with
// HTML text (internal/tilelayout).
func paintExtTileRects(tile paintExtTile, box, cover canvas.Rect) ([]canvas.Rect, bool) {
	rects, ok := tilelayout.Rects(
		tilelayout.Spec{Repeat: tile.repeat, Size: tile.size, Position: tile.position},
		tilelayout.Rect{X0: box.X0, Y0: box.Y0, X1: box.X1, Y1: box.Y1},
		tilelayout.Rect{X0: cover.X0, Y0: cover.Y0, X1: cover.X1, Y1: cover.Y1},
		tilelayout.Natural{}, paintExtLength, paintExtMaxTiles,
	)
	if !ok {
		return nil, false
	}

	out := make([]canvas.Rect, len(rects))
	for idx, rect := range rects {
		out[idx] = canvas.Rect{X0: rect.X0, Y0: rect.Y0, X1: rect.X1, Y1: rect.Y1}
	}

	return out, true
}

// paintExtGradient is one gradient the document defines.
type paintExtGradient struct {
	radial bool
	attrs  map[string]string
	stops  []string
}

// paintExtCtx is what one emulation pass shares between shapes: the gradients
// of the document and a counter for the ids of the copies it writes.
type paintExtCtx struct {
	grads map[string]*paintExtGradient
	next  int
	// idPrefix starts the ids of the gradient copies; "" means the tile prefix.
	idPrefix string
	// pats are the simple <pattern> tiles of the document, by id.
	pats map[string]*svgPattern
}

// paintExtCollectGradients indexes the plain gradients of data by id. A
// gradient that inherits through href is skipped: the canvas cannot read it
// either.
func paintExtCollectGradients(data []byte) map[string]*paintExtGradient {
	grads := map[string]*paintExtGradient{}

	var open *paintExtGradient

	openName := ""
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

		// Resume after this tag. Restarting at start+1 rescans the same span
		// from every '<' inside it, which is quadratic on '<<<<...>' input. A '<'
		// inside a tag span before its '>' is not a real tag start.
		pos = end + 1

		if bytes.HasPrefix(data[start:], []byte("</")) {
			if open != nil && strings.EqualFold(strings.TrimSpace(string(data[start+2:end])), openName) {
				open = nil
			}

			continue
		}

		name, attrs, selfClose := emulateParseTag(data, start, end)

		switch {
		case (name == "lineargradient" || name == "radialgradient") && !selfClose:
			index := emulateAttrMap(attrs)
			open, openName = nil, ""

			if id := index["id"]; id != "" && index["href"] == "" && index["xlink:href"] == "" {
				open = &paintExtGradient{radial: name == "radialgradient", attrs: index}
				openName = name
				grads[id] = open
			}
		case open != nil && name == "stop":
			open.stops = append(open.stops, emulateTagText("stop", attrs, nil))
		}
	}

	return grads
}

// paintExtPaintID returns the id of a url(#id) paint, or "".
func paintExtPaintID(paint string) string {
	if !strings.HasPrefix(paint, "url(#") || !strings.HasSuffix(paint, ")") {
		return ""
	}

	return strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(paint, "url(#"), ")"))
}

// gradientFor returns the tileable gradient a paint names, or nil.
func (c *paintExtCtx) gradientFor(paint string) *paintExtGradient {
	grad := c.grads[paintExtPaintID(paint)]
	if grad == nil || len(grad.stops) == 0 {
		return nil
	}

	if strings.EqualFold(strings.TrimSpace(grad.attrs["gradientunits"]), "userspaceonuse") {
		return nil
	}

	return grad
}

// paintExtFrac reads an objectBoundingBox coordinate written as a percentage.
func paintExtFrac(raw string, def float64) (float64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def, true
	}

	if !strings.HasSuffix(raw, "%") {
		return 0, false
	}

	pct, err := strconv.ParseFloat(strings.TrimSuffix(raw, "%"), 64)

	return pct / 100, err == nil
}

// mapGradient writes a copy of grad whose coordinates place the gradient on
// box while the shape it paints has the bounds piece. The canvas reads a
// percentage as a fraction of the bounds of the path being filled, so each
// coordinate is converted from box fractions to piece fractions. defs is the
// element to put before the shape, and ref the paint value that names it.
func (c *paintExtCtx) mapGradient(grad *paintExtGradient, box, piece canvas.Rect) (string, string, bool) {
	if piece.W() <= paintExtEpsilon || piece.H() <= paintExtEpsilon {
		return "", "", false
	}

	pctX := func(f float64) string {
		return strconv.FormatFloat((box.X0+f*box.W()-piece.X0)/piece.W()*100, 'g', 8, 64) + "%"
	}
	pctY := func(f float64) string {
		return strconv.FormatFloat((box.Y0+f*box.H()-piece.Y0)/piece.H()*100, 'g', 8, 64) + "%"
	}
	pctR := func(f float64) string {
		return strconv.FormatFloat(f*math.Max(box.W(), box.H())/math.Max(piece.W(), piece.H())*100, 'g', 8, 64) + "%"
	}

	c.next++
	prefix := c.idPrefix
	if prefix == "" {
		prefix = "blinkless-tile-"
	}

	id := prefix + strconv.Itoa(c.next)

	var head string

	if grad.radial {
		cx, okCx := paintExtFrac(grad.attrs["cx"], 0.5)
		cy, okCy := paintExtFrac(grad.attrs["cy"], 0.5)
		rad, okR := paintExtFrac(grad.attrs["r"], 0.5)
		fx, okFx := paintExtFrac(grad.attrs["fx"], cx)
		fy, okFy := paintExtFrac(grad.attrs["fy"], cy)
		fr, okFr := paintExtFrac(grad.attrs["fr"], 0)

		if !(okCx && okCy && okR && okFx && okFy && okFr) {
			return "", "", false
		}

		head = `<radialGradient id="` + id + `" cx="` + pctX(cx) + `" cy="` + pctY(cy) + `" r="` + pctR(rad) +
			`" fx="` + pctX(fx) + `" fy="` + pctY(fy) + `" fr="` + pctR(fr) + `">`
	} else {
		x1, ok1 := paintExtFrac(grad.attrs["x1"], 0)
		y1, ok2 := paintExtFrac(grad.attrs["y1"], 0)
		x2, ok3 := paintExtFrac(grad.attrs["x2"], 1)
		y2, ok4 := paintExtFrac(grad.attrs["y2"], 0)

		if !(ok1 && ok2 && ok3 && ok4) {
			return "", "", false
		}

		head = `<linearGradient id="` + id + `" x1="` + pctX(x1) + `" y1="` + pctY(y1) +
			`" x2="` + pctX(x2) + `" y2="` + pctY(y2) + `">`
	}

	tail := "</linearGradient>"
	if grad.radial {
		tail = "</radialGradient>"
	}

	return "<defs>" + head + strings.Join(grad.stops, "") + tail + "</defs>", "url(#" + id + ")", true
}
