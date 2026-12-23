package layout

// The color of a border side. A side with no color of its own is currentColor,
// which is settled after the cascade; Clear is 1 minus the color's alpha.

// setBorderColor applies one color token to a side.
func setBorderColor(side *border, value string, current [3]float64) bool {
	color, alpha, ok := parseUsedColorAlpha(value, current)
	if !ok {
		return false
	}

	side.Color = color
	side.Transparent = alpha <= 0
	side.Clear = 1 - min(max(alpha, 0), 1)
	side.Explicit = !isCurrentColor(value)

	return true
}

func (b *border) copyColor(src border) {
	b.Color, b.Transparent, b.Clear, b.Explicit = src.Color, src.Transparent, src.Clear, src.Explicit
}

// borderStylePaints reports whether a border-style keyword paints a line.
func borderStylePaints(style string) bool {
	switch style {
	case solidKeyword, borderStyleDashed, borderStyleDotted, borderStyleDouble, ruleStyleInset, ruleStyleOutset:
		return true
	}

	return false
}

// shadedBorderBase is the color Chrome shades for an inset or outset side that
// has no color of its own.
const shadedBorderBase = float64(0xee) / 0xff

// settleShadedBorders turns inset and outset sides into solid ones of the color
// Chrome paints: inset darkens top and left, outset bottom and right. It runs
// after currentColor has settled.
func settleShadedBorders(sty *ResolvedStyle) {
	shaded := func(side border) bool { return side.Style == ruleStyleInset || side.Style == ruleStyleOutset }

	read := sty.borders()
	if !shaded(read.BorderTop) && !shaded(read.BorderRight) && !shaded(read.BorderBottom) && !shaded(read.BorderLeft) {
		return
	}

	edit := sty.editBorders()
	for idx, side := range [4]*border{&edit.BorderTop, &edit.BorderRight, &edit.BorderBottom, &edit.BorderLeft} {
		if !shaded(*side) {
			continue
		}

		if !side.Explicit {
			side.Color = [3]float64{shadedBorderBase, shadedBorderBase, shadedBorderBase}
		}

		topOrLeft := idx == 0 || idx == 3
		if topOrLeft == (side.Style == ruleStyleInset) {
			side.Color = darkenBorderColor(side.Color)
		}

		side.Style, side.Explicit = solidKeyword, true
	}
}

// darkenBorderColor is Chrome's Color::Dark: the HSV value drops by 0.33.
func darkenBorderColor(color [3]float64) [3]float64 {
	value := max(color[0], color[1], color[2])
	if value <= 0 {
		return color
	}

	scale := max(0, value-0.33) / value

	return [3]float64{color[0] * scale, color[1] * scale, color[2] * scale}
}

// resolveBorderCurrentColor gives every painting side without a color the
// element's color and its alpha. It writes only on change, so elements keep
// the shared border group.
func resolveBorderCurrentColor(sty *ResolvedStyle) {
	want := border{
		Color: sty.Color, Clear: sty.inlineText().ColorClear,
		Transparent: sty.inlineText().ColorClear >= 1,
	}
	stale := func(side border) bool {
		return !side.Explicit && side.Width > 0 &&
			(side.Color != want.Color || side.Clear != want.Clear || side.Transparent != want.Transparent)
	}
	defer settleShadedBorders(sty)

	read := sty.borders()
	if !stale(read.BorderTop) && !stale(read.BorderRight) && !stale(read.BorderBottom) && !stale(read.BorderLeft) {
		return
	}

	edit := sty.editBorders()
	for _, side := range []*border{&edit.BorderTop, &edit.BorderRight, &edit.BorderBottom, &edit.BorderLeft} {
		if stale(*side) {
			side.copyColor(want)
		}
	}
}

// withBorderAlpha applies a side's color alpha to an op that paints it.
func (op Op) withBorderAlpha(side border) Op {
	return op.withTextAlpha(1 - side.Clear)
}

// fadeBorderOps applies a side's color alpha to the ops just appended for it.
func fadeBorderOps(ops []Op, side border) {
	if side.Clear <= 0 {
		return
	}

	for idx := range ops {
		ops[idx] = ops[idx].withBorderAlpha(side)
	}
}

// emitBorderSide emits one side as lines, carrying its color alpha.
func (e *engine) emitBorderSide(posX, posY, boxW, boxH, width float64, side border) {
	prev := e.lineClear
	e.lineClear = side.Clear
	e.emitBorderLine(posX, posY, boxW, boxH, width, side.Style, side.Color[0], side.Color[1], side.Color[2])
	e.lineClear = prev
}
