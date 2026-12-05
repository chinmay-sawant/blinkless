package svg

import (
	"bytes"
	"math"
	"strconv"
	"strings"

	"github.com/tdewolff/canvas"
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
const paintExtMaxTiles = 400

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
// a layout of more than paintExtMaxTiles tiles.
func paintExtTileRects(tile paintExtTile, box, cover canvas.Rect) ([]canvas.Rect, bool) {
	boxW, boxH := box.W(), box.H()
	if boxW <= paintExtEpsilon || boxH <= paintExtEpsilon {
		return nil, false
	}

	tileW, tileH, ok := paintExtTileSize(tile.size, boxW, boxH)
	if !ok {
		return nil, false
	}

	modeX, modeY, ok := paintExtRepeatModes(tile.repeat)
	if !ok {
		return nil, false
	}

	if modeX == "round" {
		tileW = boxW / math.Max(1, math.Round(boxW/tileW))
	}

	if modeY == "round" {
		tileH = boxH / math.Max(1, math.Round(boxH/tileH))
	}

	posX, posY, ok := paintExtPosition(tile.position, boxW-tileW, boxH-tileH)
	if !ok {
		return nil, false
	}

	xs := paintExtAxisStarts(modeX, box.X0, boxW, tileW, box.X0+posX, cover.X0, cover.X1)
	ys := paintExtAxisStarts(modeY, box.Y0, boxH, tileH, box.Y0+posY, cover.Y0, cover.Y1)

	if len(xs)*len(ys) == 0 || len(xs)*len(ys) > paintExtMaxTiles {
		return nil, false
	}

	rects := make([]canvas.Rect, 0, len(xs)*len(ys))

	for _, y := range ys {
		for _, x := range xs {
			rects = append(rects, canvas.Rect{X0: x, Y0: y, X1: x + tileW, Y1: y + tileH})
		}
	}

	return rects, true
}

// paintExtTileSize reads a size. A gradient has no intrinsic size, so auto,
// cover and contain are the origin box.
func paintExtTileSize(raw string, boxW, boxH float64) (float64, float64, bool) {
	fields := strings.Fields(raw)
	width, height := boxW, boxH

	if len(fields) == 0 || fields[0] == "cover" || fields[0] == "contain" {
		return width, height, true
	}

	if len(fields) > 2 {
		return 0, 0, false
	}

	dim := func(token string, full float64) (float64, bool) {
		if token == "auto" {
			return full, true
		}

		if strings.HasSuffix(token, "%") {
			pct, err := strconv.ParseFloat(strings.TrimSuffix(token, "%"), 64)

			return full * pct / 100, err == nil && pct >= 0
		}

		length, ok := paintExtLength(token)

		return length, ok && length >= 0
	}

	var okW, okH bool

	width, okW = dim(fields[0], boxW)
	okH = true

	if len(fields) == 2 {
		height, okH = dim(fields[1], boxH)
	}

	return width, height, okW && okH && width > paintExtEpsilon && height > paintExtEpsilon
}

// paintExtRepeatModes reads a repeat style into one mode per axis.
func paintExtRepeatModes(raw string) (string, string, bool) {
	fields := strings.Fields(raw)
	valid := func(mode string) bool {
		return mode == "repeat" || mode == "space" || mode == "round" || mode == "no-repeat"
	}

	switch len(fields) {
	case 0:
		return "repeat", "repeat", true
	case 1:
		switch fields[0] {
		case "repeat-x":
			return "repeat", "no-repeat", true
		case "repeat-y":
			return "no-repeat", "repeat", true
		}

		return fields[0], fields[0], valid(fields[0])
	case 2:
		return fields[0], fields[1], valid(fields[0]) && valid(fields[1])
	}

	return "", "", false
}

// paintExtAxisStarts lists where the tiles start along one axis.
func paintExtAxisStarts(mode string, boxLo, boxLen, tile, start, coverLo, coverHi float64) []float64 {
	switch mode {
	case "no-repeat":
		return []float64{start}
	case "space":
		count := math.Floor(boxLen/tile + paintExtEpsilon)
		if count < 2 {
			return []float64{start}
		}

		gap := (boxLen - count*tile) / (count - 1)
		out := make([]float64, 0, int(count))

		for idx := 0.0; idx < count; idx++ {
			out = append(out, boxLo+idx*(tile+gap))
		}

		return out
	}

	first := math.Floor((coverLo - start) / tile)
	last := math.Ceil((coverHi - start) / tile)

	if last-first > paintExtMaxTiles {
		return nil
	}

	var out []float64

	for idx := first; idx < last; idx++ {
		out = append(out, start+idx*tile)
	}

	return out
}

// paintExtPosItem is one position component: an optional edge keyword and an
// optional offset.
type paintExtPosItem struct {
	keyword, offset string
}

// paintExtPosition resolves a position against the free space of each axis
// (box minus tile). It reads one to four tokens, edge offsets included.
func paintExtPosition(raw string, freeX, freeY float64) (float64, float64, bool) {
	tokens := strings.Fields(raw)
	if len(tokens) == 0 {
		return 0, 0, true
	}

	var items []paintExtPosItem

	for idx := 0; idx < len(tokens); idx++ {
		item := paintExtPosItem{}

		if paintExtPosKeyword(tokens[idx]) {
			item.keyword = tokens[idx]

			if idx+1 < len(tokens) && !paintExtPosKeyword(tokens[idx+1]) {
				item.offset = tokens[idx+1]
				idx++
			}
		} else {
			item.offset = tokens[idx]
		}

		items = append(items, item)
	}

	xItem, yItem := paintExtPosAxes(items)
	if xItem == nil || yItem == nil {
		return 0, 0, false
	}

	posX, okX := paintExtPosResolve(*xItem, freeX, "left", "right")
	posY, okY := paintExtPosResolve(*yItem, freeY, "top", "bottom")

	return posX, posY, okX && okY
}

func paintExtPosKeyword(token string) bool {
	switch token {
	case "left", "right", "top", "bottom", "center":
		return true
	}

	return false
}

// paintExtPosAxes assigns the items to the horizontal and vertical axis.
func paintExtPosAxes(items []paintExtPosItem) (*paintExtPosItem, *paintExtPosItem) {
	centered := &paintExtPosItem{keyword: "center"}

	switch len(items) {
	case 1:
		item := &items[0]

		switch item.keyword {
		case "top", "bottom":
			return centered, item
		case "center":
			return centered, centered
		}

		return item, centered
	case 2:
		first, second := &items[0], &items[1]
		if first.keyword == "top" || first.keyword == "bottom" || second.keyword == "left" || second.keyword == "right" {
			first, second = second, first
		}

		return first, second
	}

	return nil, nil
}

// paintExtPosResolve turns one axis item into an offset from the origin edge.
func paintExtPosResolve(item paintExtPosItem, free float64, near, far string) (float64, bool) {
	amount := func() (float64, bool, bool) { // value, is percent, ok
		if item.offset == "" {
			return 0, false, true
		}

		if strings.HasSuffix(item.offset, "%") {
			pct, err := strconv.ParseFloat(strings.TrimSuffix(item.offset, "%"), 64)

			return pct / 100, true, err == nil
		}

		length, ok := paintExtLength(item.offset)

		return length, false, ok
	}

	value, percent, ok := amount()
	if !ok {
		return 0, false
	}

	switch item.keyword {
	case "center":
		return free / 2, true
	case far:
		switch {
		case item.offset == "":
			return free, true
		case percent:
			return (1 - value) * free, true
		}

		return free - value, true
	case near, "":
		if percent {
			return value * free, true
		}

		return value, true
	}

	return 0, false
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

		pos = start + 1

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
