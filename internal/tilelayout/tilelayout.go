// Package tilelayout lays out the tiles of a repeated paint image: the
// <bg-size>, <repeat-style> and <bg-position> math that fill-size,
// fill-repeat and fill-position (and their stroke twins) share between an SVG
// shape and a run of HTML text. It works on plain float rectangles and parses
// the three values itself; only the length unit is the caller's, because user
// units in SVG and points in layout differ.
package tilelayout

import (
	"math"
	"strconv"
	"strings"
)

// MaxTiles is the tile bound of a caller that cuts a shape into one piece per
// tile.
const MaxTiles = 400

// Epsilon is the smallest box or tile edge that counts as non-empty.
const Epsilon = 1e-6

// Rect is an axis-aligned rectangle.
type Rect struct{ X0, Y0, X1, Y1 float64 }

// W is the width of r.
func (r Rect) W() float64 { return r.X1 - r.X0 }

// H is the height of r.
func (r Rect) H() float64 { return r.Y1 - r.Y0 }

// Spec is the first layer of a paint's tiling properties, lower-cased. An empty
// field is the initial value.
type Spec struct {
	Repeat, Size, Position string
}

// Length converts a CSS length token (no percentage) to the caller's unit.
type Length func(token string) (float64, bool)

// Natural is the intrinsic size of the image being tiled. A zero or negative
// edge means the image has none, as for a gradient: auto, cover and contain
// then give the positioning box.
type Natural struct{ W, H float64 }

// Rects lays the tiles out. box is the positioning area and cover the area the
// paint has to reach. ok is false for a value it cannot honor or for a layout
// of more than maxTiles tiles.
func Rects(spec Spec, box, cover Rect, nat Natural, length Length, maxTiles int) ([]Rect, bool) {
	boxW, boxH := box.W(), box.H()
	if boxW <= Epsilon || boxH <= Epsilon {
		return nil, false
	}

	tileW, tileH, ok := TileSize(spec.Size, boxW, boxH, nat, length)
	if !ok {
		return nil, false
	}

	modeX, modeY, ok := RepeatModes(spec.Repeat)
	if !ok {
		return nil, false
	}

	if modeX == "round" {
		tileW = boxW / math.Max(1, math.Round(boxW/tileW))
	}

	if modeY == "round" {
		tileH = boxH / math.Max(1, math.Round(boxH/tileH))
	}

	posX, posY, ok := Position(spec.Position, boxW-tileW, boxH-tileH, length)
	if !ok {
		return nil, false
	}

	xs := AxisStarts(modeX, box.X0, boxW, tileW, box.X0+posX, cover.X0, cover.X1, maxTiles)
	ys := AxisStarts(modeY, box.Y0, boxH, tileH, box.Y0+posY, cover.Y0, cover.Y1, maxTiles)

	if len(xs)*len(ys) == 0 || len(xs)*len(ys) > maxTiles {
		return nil, false
	}

	rects := make([]Rect, 0, len(xs)*len(ys))

	for _, y := range ys {
		for _, x := range xs {
			rects = append(rects, Rect{X0: x, Y0: y, X1: x + tileW, Y1: y + tileH})
		}
	}

	return rects, true
}

// TileSize reads a <bg-size>. Without an intrinsic size auto is the box, and
// so are cover and contain. With one, auto keeps the intrinsic size (or its
// ratio when the other edge is given), cover scales it to fill the box and
// contain to fit inside it.
func TileSize(raw string, boxW, boxH float64, nat Natural, length Length) (float64, float64, bool) {
	fields := strings.Fields(raw)
	hasNat := nat.W > Epsilon && nat.H > Epsilon

	if len(fields) == 0 {
		return autoTileSize(boxW, boxH, nat, hasNat)
	}

	if fields[0] == "cover" || fields[0] == "contain" {
		if len(fields) != 1 {
			return 0, 0, false
		}

		if !hasNat {
			return boxW, boxH, true
		}

		scale := math.Min(boxW/nat.W, boxH/nat.H)
		if fields[0] == "cover" {
			scale = math.Max(boxW/nat.W, boxH/nat.H)
		}

		return nat.W * scale, nat.H * scale, true
	}

	if len(fields) > 2 {
		return 0, 0, false
	}

	dim := func(token string, full float64) (float64, bool, bool) { // value, auto, ok
		if token == "auto" {
			return 0, true, true
		}

		if strings.HasSuffix(token, "%") {
			pct, err := strconv.ParseFloat(strings.TrimSuffix(token, "%"), 64)

			return full * pct / 100, false, err == nil && isFinite(pct) && pct >= 0
		}

		size, ok := length(token)

		return size, false, ok && isFinite(size) && size >= 0
	}

	width, autoW, okW := dim(fields[0], boxW)
	height, autoH, okH := autoDim(fields, boxH, dim)

	if !okW || !okH {
		return 0, 0, false
	}

	width, height = fillAutoSides(width, height, autoW, autoH, boxW, boxH, nat, hasNat)

	return width, height, isFinite(width) && isFinite(height) && width > Epsilon && height > Epsilon
}

// autoDim reads the second size token; a missing one is auto.
func autoDim(
	fields []string, boxH float64, dim func(string, float64) (float64, bool, bool),
) (float64, bool, bool) {
	if len(fields) == 2 {
		return dim(fields[1], boxH)
	}

	return 0, true, true
}

// autoTileSize is size:auto.
func autoTileSize(boxW, boxH float64, nat Natural, hasNat bool) (float64, float64, bool) {
	if hasNat {
		return nat.W, nat.H, true
	}

	return boxW, boxH, true
}

// fillAutoSides replaces an auto edge: from the image ratio when the other
// edge is set, else from the intrinsic edge, else from the box.
func fillAutoSides(
	width, height float64, autoW, autoH bool, boxW, boxH float64, nat Natural, hasNat bool,
) (float64, float64) {
	switch {
	case autoW && autoH:
		if hasNat {
			return nat.W, nat.H
		}

		return boxW, boxH
	case autoW:
		if hasNat {
			return height * nat.W / nat.H, height
		}

		return boxW, height
	case autoH:
		if hasNat {
			return width, width * nat.H / nat.W
		}

		return width, boxH
	}

	return width, height
}

// RepeatModes reads a repeat style into one mode per axis: repeat, space,
// round or no-repeat.
func RepeatModes(raw string) (string, string, bool) {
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

// AxisStarts lists where the tiles start along one axis. start is where the
// positioned tile begins, boxLo and boxLen the positioning area, coverLo and
// coverHi the span the paint has to reach. It returns nil for more than
// maxTiles tiles on the axis.
func AxisStarts(mode string, boxLo, boxLen, tile, start, coverLo, coverHi float64, maxTiles int) []float64 {
	switch mode {
	case "no-repeat":
		return []float64{start}
	case "space":
		count := math.Floor(boxLen/tile + Epsilon)
		if count < 2 {
			return []float64{start}
		}

		if count > float64(maxTiles) {
			return nil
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

	if !isFinite(first) || !isFinite(last) || last-first > float64(maxTiles) {
		return nil
	}

	var out []float64

	for idx := first; idx < last; idx++ {
		out = append(out, start+idx*tile)
	}

	return out
}

// posItem is one position component: an optional edge keyword and an optional
// offset.
type posItem struct {
	keyword, offset string
}

// Position resolves a <bg-position> against the free space of each axis (box
// minus tile). It reads one to four tokens, edge offsets included.
func Position(raw string, freeX, freeY float64, length Length) (float64, float64, bool) {
	tokens := strings.Fields(raw)
	if len(tokens) == 0 {
		return 0, 0, true
	}

	var items []posItem

	for idx := 0; idx < len(tokens); idx++ {
		item := posItem{}

		if posKeyword(tokens[idx]) {
			item.keyword = tokens[idx]

			if idx+1 < len(tokens) && !posKeyword(tokens[idx+1]) {
				item.offset = tokens[idx+1]
				idx++
			}
		} else {
			item.offset = tokens[idx]
		}

		items = append(items, item)
	}

	xItem, yItem := posAxes(items)
	if xItem == nil || yItem == nil {
		return 0, 0, false
	}

	posX, okX := posResolve(*xItem, freeX, "left", "right", length)
	posY, okY := posResolve(*yItem, freeY, "top", "bottom", length)

	return posX, posY, okX && okY
}

func posKeyword(token string) bool {
	switch token {
	case "left", "right", "top", "bottom", "center":
		return true
	}

	return false
}

// posAxes assigns the items to the horizontal and vertical axis.
func posAxes(items []posItem) (*posItem, *posItem) {
	centered := &posItem{keyword: "center"}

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

// posResolve turns one axis item into an offset from the origin edge.
func posResolve(item posItem, free float64, near, far string, length Length) (float64, bool) {
	amount := func() (float64, bool, bool) { // value, is percent, ok
		if item.offset == "" {
			return 0, false, true
		}

		if strings.HasSuffix(item.offset, "%") {
			pct, err := strconv.ParseFloat(strings.TrimSuffix(item.offset, "%"), 64)

			return pct / 100, true, err == nil && isFinite(pct)
		}

		value, ok := length(item.offset)

		return value, false, ok && isFinite(value)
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

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
