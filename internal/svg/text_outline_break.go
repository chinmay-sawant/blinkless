package svg

import (
	"math"
	"strings"

	"github.com/tdewolff/canvas"
)

// fill-break and stroke-break for SVG text. The CSS Fill and Stroke 3 draft
// says how a gradient paint is placed across the fragments of one broken
// element. A shape is one fragment, so the only SVG element with something to
// break is a <text> with several text chunks (the lines of a paragraph, each
// started by a tspan with its own x or y).
//
//	bounding-box  one gradient over the union box of every fragment
//	slice         the fragments laid end to end in one strip, so each line
//	              paints the next slice of the gradient
//	clone         every fragment gets its own whole gradient
//
// The canvas applies a url(#id) paint written on a group to nothing (the
// children come out black), and it sizes a gradient by the bounds of the one
// path it paints. outlineSVGText already writes one path per run, so a run
// that paints a plain gradient gets the paint written on its own path with a
// copy of the gradient mapped onto the box the break asks for (mapGradient,
// the same machinery the tiled paints use).
//
// A fragment box is the ink bounds of the glyph outlines of that fragment, as
// the canvas sees them, not the advance box of the line. A tspan is read for
// its own fill only; break values are read from the <text> element.
//
// Limits, each leaving the paint as it was: a gradient that inherits through
// href or uses userSpaceOnUse is written on the path unchanged, and a break
// value on a tspan or on an ancestor group is not read.

const (
	textBreakBox   = "bounding-box"
	textBreakSlice = "slice"
	textBreakClone = "clone"
	// textBreakEpsilon is the baseline distance, in user units, from which two
	// absolute y values start different fragments.
	textBreakEpsilon = 0.01
)

// textPaint is what one <text> element paints with and how it breaks.
type textPaint struct {
	ctx         *paintExtCtx
	fill        string
	stroke      string
	fillBreak   string
	strokeBreak string
}

// readTextPaint reads the paints and the two breaks of a <text> element, the
// style attribute first and then the attribute of the same name. It returns nil
// when the document has no gradient to map.
func readTextPaint(attrs map[string]string, ctx *paintExtCtx) *textPaint {
	if ctx == nil || len(ctx.grads) == 0 {
		return nil
	}

	reader := newPaintExtReader(attrs)
	paint := &textPaint{ctx: ctx, fillBreak: textBreakValue(reader.get("fill-break")),
		strokeBreak: textBreakValue(reader.get("stroke-break"))}

	if fields := strings.Fields(reader.get(paintExtFill)); len(fields) > 0 {
		paint.fill = fields[0]
	}

	if stroke := paintExtReadStroke(reader); stroke.visible() {
		paint.stroke = stroke.paint
	}

	return paint
}

// textBreakValue maps a break value to one of the three, bounding-box for
// anything else.
func textBreakValue(raw string) string {
	switch value := strings.ToLower(strings.TrimSpace(raw)); value {
	case textBreakSlice, textBreakClone:
		return value
	}

	return textBreakBox
}

// textBreakPaint is the paint written on one run path: the defs to put before
// it and the fill and stroke attribute values, each "" to leave alone.
type textBreakPaint struct {
	defs, fill, stroke string
}

// textRunBounds returns the bounds of one run path the way the canvas reads
// them, or false for an empty or unreadable path.
func textRunBounds(d string) (rect canvas.Rect, ok bool) {
	defer func() {
		if recover() != nil {
			rect, ok = canvas.Rect{}, false
		}
	}()

	path, err := canvas.ParseSVGPath(d)
	if err != nil || path.Empty() {
		return canvas.Rect{}, false
	}

	return path.FastBounds(), true
}

// textFragments groups the run bounds by fragment and returns, for each
// fragment, the union of its runs. Fragments with no ink are dropped from the
// order list.
func textFragments(bounds []canvas.Rect, have []bool, frag []int) (map[int]canvas.Rect, []int) {
	union := map[int]canvas.Rect{}

	var order []int

	for idx, rect := range bounds {
		if !have[idx] {
			continue
		}

		cur, seen := union[frag[idx]]
		if !seen {
			order = append(order, frag[idx])
			union[frag[idx]] = rect

			continue
		}

		union[frag[idx]] = cur.Add(rect)
	}

	return union, order
}

// textBreakBoxes works out the gradient box of every fragment for one break.
func textBreakBoxes(mode string, union map[int]canvas.Rect, order []int) map[int]canvas.Rect {
	boxes := make(map[int]canvas.Rect, len(order))

	var whole canvas.Rect

	total, offset := 0.0, 0.0

	for pos, id := range order {
		if pos == 0 {
			whole = union[id]
		} else {
			whole = whole.Add(union[id])
		}

		total += union[id].W()
	}

	for _, id := range order {
		rect := union[id]

		switch mode {
		case textBreakClone:
			boxes[id] = rect
		case textBreakSlice:
			boxes[id] = canvas.Rect{X0: rect.X0 - offset, Y0: rect.Y0, X1: rect.X0 - offset + total, Y1: rect.Y1}
			offset += rect.W()
		default:
			boxes[id] = whole
		}
	}

	return boxes
}

// textBreakPaints returns the paint to write on every run path, or nil when
// no run paints a url(#id) paint. d holds the path data of each run, runs the
// runs and frag the fragment each run belongs to.
func (p *textPaint) textBreakPaints(runs []textRun, d []string, frag []int) []textBreakPaint {
	if p == nil {
		return nil
	}

	fills := make([]string, len(runs))
	wanted := false

	for idx, run := range runs {
		fills[idx] = run.fill
		if fills[idx] == "" {
			fills[idx] = p.fill
		}

		if paintExtPaintID(fills[idx]) != "" || paintExtPaintID(p.stroke) != "" {
			wanted = true
		}
	}

	if !wanted {
		return nil
	}

	bounds := make([]canvas.Rect, len(runs))
	have := make([]bool, len(runs))

	for idx := range runs {
		if d[idx] != "" {
			bounds[idx], have[idx] = textRunBounds(d[idx])
		}
	}

	union, order := textFragments(bounds, have, frag)
	if len(order) == 0 {
		return nil
	}

	fillBoxes := textBreakBoxes(p.fillBreak, union, order)
	strokeBoxes := textBreakBoxes(p.strokeBreak, union, order)
	out := make([]textBreakPaint, len(runs))

	for idx := range runs {
		if !have[idx] {
			continue
		}

		var defs [2]string

		out[idx].fill, defs[0] = p.mapPaint(fills[idx], fillBoxes[frag[idx]], bounds[idx])
		out[idx].stroke, defs[1] = p.mapPaint(p.stroke, strokeBoxes[frag[idx]], bounds[idx])
		out[idx].defs = defs[0] + defs[1]
	}

	return out
}

// mapPaint returns the paint attribute for a run path and the defs it needs.
// A paint that is not a url(#id) comes back empty, so the group's own paint
// stays in charge. A gradient that cannot be mapped is written as authored.
func (p *textPaint) mapPaint(paint string, box, piece canvas.Rect) (string, string) {
	if paintExtPaintID(paint) == "" {
		return "", ""
	}

	grad := p.ctx.gradientFor(paint)
	if grad == nil || math.IsNaN(box.W()) {
		return paint, ""
	}

	defs, ref, ok := p.ctx.mapGradient(grad, box, piece)
	if !ok {
		return paint, ""
	}

	return ref, defs
}

// textFragmentStart reports whether a run begins a new fragment: it starts a
// text chunk with an absolute x, or an absolute y that moves the baseline.
func textFragmentStart(run textRun, prevY float64) bool {
	return run.chunkHead || (run.hasY && math.Abs(run.y-prevY) > textBreakEpsilon)
}

// withoutURLPaint copies attrs without a fill or stroke that is a url(#id)
// paint, in the attribute and in the style attribute. The paint is written on
// each run path instead.
func withoutURLPaint(attrs map[string]string) map[string]string {
	out := make(map[string]string, len(attrs))

	for key, value := range attrs {
		low := strings.ToLower(key)

		if (low == paintExtFill || low == paintExtStroke) && paintExtPaintID(strings.TrimSpace(value)) != "" {
			continue
		}

		if low == "style" {
			value = textStyleWithoutURLPaint(value)
			if value == "" {
				continue
			}
		}

		out[key] = value
	}

	return out
}

// textStyleWithoutURLPaint drops fill and stroke declarations that name a
// url(#id) from an inline style.
func textStyleWithoutURLPaint(style string) string {
	var kept []string

	for _, part := range strings.Split(style, ";") {
		name, value, ok := strings.Cut(part, ":")
		if ok {
			low := strings.ToLower(strings.TrimSpace(name))
			if (low == paintExtFill || low == paintExtStroke) && paintExtPaintID(firstField(value)) != "" {
				continue
			}
		}

		if strings.TrimSpace(part) != "" {
			kept = append(kept, part)
		}
	}

	return strings.Join(kept, ";")
}

func firstField(value string) string {
	if fields := strings.Fields(value); len(fields) > 0 {
		return fields[0]
	}

	return ""
}
