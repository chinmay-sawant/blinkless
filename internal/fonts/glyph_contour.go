package fonts

import (
	gtfont "github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
)

type contourEdge struct {
	x0, y0, x1, y1 float64
}

const contourCurveSteps = 8

// GlyphRightProfile samples the rightmost ink x-coordinate (in points from the
// glyph origin) of rune r at sizePt across numRows evenly spaced horizontal
// scanlines covering canvas-Y offsets [0, totalHeightPt), where the glyph's
// baseline sits at baselineOffsetPt below y=0.
//
// Each entry right[i] is valid when hit[i] is true (the glyph outline crosses
// scanline i). Returns nil, nil when the face has no vector outline for r.
func (f *Font) GlyphRightProfile(
	r rune, sizePt float64, numRows int, baselineOffsetPt, totalHeightPt float64,
) ([]float64, []bool) {
	if f == nil || sizePt <= 0 || numRows <= 0 || totalHeightPt <= 0 {
		return nil, nil
	}

	upem := f.UnitsPerEm()
	if upem <= 0 {
		return nil, nil
	}

	face, ok := f.gotextFace()
	if !ok {
		return nil, nil
	}

	gid := f.GlyphID(r)
	if gid == 0 {
		return nil, nil
	}

	outline, ok := face.GlyphData(gtfont.GID(gid)).(gtfont.GlyphOutline)
	if !ok || len(outline.Segments) == 0 {
		return nil, nil
	}

	scale := sizePt / float64(upem)
	edges := flattenOutlineEdges(outline.Segments, scale, baselineOffsetPt)
	if len(edges) == 0 {
		return nil, nil
	}

	right := make([]float64, numRows)
	hit := make([]bool, numRows)

	for i := range numRows {
		y := (float64(i) + 0.5) / float64(numRows) * totalHeightPt

		for _, ed := range edges {
			if !((ed.y0 <= y && y < ed.y1) || (ed.y1 <= y && y < ed.y0)) {
				continue
			}

			t := (y - ed.y0) / (ed.y1 - ed.y0)
			ix := ed.x0 + t*(ed.x1-ed.x0)

			if !hit[i] || ix > right[i] {
				right[i] = ix
				hit[i] = true
			}
		}
	}

	return right, hit
}

func flattenOutlineEdges(segs []ot.Segment, scale, baselineOffsetPt float64) []contourEdge {
	toCanvas := func(p ot.SegmentPoint) (float64, float64) {
		return float64(p.X) * scale, baselineOffsetPt - float64(p.Y)*scale
	}

	edges := make([]contourEdge, 0, len(segs)*2)

	var startX, startY, curX, curY float64
	var hasStart bool

	closeContour := func() {
		if hasStart && (curX != startX || curY != startY) {
			edges = append(edges, contourEdge{x0: curX, y0: curY, x1: startX, y1: startY})
		}
	}

	for _, seg := range segs {
		switch seg.Op {
		case ot.SegmentOpMoveTo:
			closeContour()

			startX, startY = toCanvas(seg.Args[0])
			curX, curY = startX, startY
			hasStart = true
		case ot.SegmentOpLineTo:
			nx, ny := toCanvas(seg.Args[0])
			edges = append(edges, contourEdge{x0: curX, y0: curY, x1: nx, y1: ny})
			curX, curY = nx, ny
		case ot.SegmentOpQuadTo:
			c1x, c1y := toCanvas(seg.Args[0])
			p2x, p2y := toCanvas(seg.Args[1])
			px, py := curX, curY

			for step := 1; step <= contourCurveSteps; step++ {
				t := float64(step) / float64(contourCurveSteps)
				u := 1 - t
				nx := u*u*curX + 2*u*t*c1x + t*t*p2x
				ny := u*u*curY + 2*u*t*c1y + t*t*p2y
				edges = append(edges, contourEdge{x0: px, y0: py, x1: nx, y1: ny})
				px, py = nx, ny
			}

			curX, curY = p2x, p2y
		case ot.SegmentOpCubeTo:
			c1x, c1y := toCanvas(seg.Args[0])
			c2x, c2y := toCanvas(seg.Args[1])
			p3x, p3y := toCanvas(seg.Args[2])
			px, py := curX, curY

			for step := 1; step <= contourCurveSteps; step++ {
				t := float64(step) / float64(contourCurveSteps)
				u := 1 - t
				nx := u*u*u*curX + 3*u*u*t*c1x + 3*u*t*t*c2x + t*t*t*p3x
				ny := u*u*u*curY + 3*u*u*t*c1y + 3*u*t*t*c2y + t*t*t*p3y
				edges = append(edges, contourEdge{x0: px, y0: py, x1: nx, y1: ny})
				px, py = nx, ny
			}

			curX, curY = p3x, p3y
		}
	}

	closeContour()

	return edges
}
