package layout

import "math"

// paintMathMLRadicals walks the finished box tree and emits crisp vector
// radical signs (surd checkmark + overbar across the radicand) for <msqrt>
// and <mroot> boxes. Drawing the surd as strokes scales to any radicand
// height (such as nested <mfrac>) and connects cleanly to the overbar.
func (e *engine) paintMathMLRadicals(root *box) {
	if e == nil || root == nil {
		return
	}

	var walk func(b *box)
	walk = func(b *box) {
		if b == nil {
			return
		}

		if b.node != nil && (b.node.Name == "msqrt" || b.node.Name == "mroot") && b.style != nil {
			e.emitMathRadicalOps(b)
		}

		for _, child := range b.children {
			walk(child)
		}
	}

	walk(root)
}

func (e *engine) emitMathRadicalOps(b *box) {
	if b.w <= 0 || b.height <= 0 {
		return
	}

	sty := b.style
	em := e.scalePt(sty.FontSize)
	if em <= 0 {
		em = 12
	}

	padL := e.scalePt(sty.PaddingLeft)
	if padL <= 0 {
		padL = em * 0.72
	}

	strokeW := math.Max(0.65, em*0.065)
	barY := b.y + strokeW*0.75
	barStartX := b.x + padL - em*0.08
	barEndX := b.x + b.w
	valleyX := barStartX - em*0.26
	valleyY := b.y + b.height - em*0.06
	hookX := valleyX - em*0.22
	hookY := b.y + b.height*0.56
	tailX := hookX - em*0.14
	tailY := hookY + em*0.10

	addSeg := func(x1, y1, x2, y2, width float64) {
		e.add(Op{
			Kind:  OpLine,
			X:     x1,
			Y:     y1,
			W:     x2,
			H:     y2,
			Width: width,
			R:     sty.Color[0],
			G:     sty.Color[1],
			B:     sty.Color[2],
		})
	}

	addSeg(tailX, tailY, hookX, hookY, strokeW)
	addSeg(hookX, hookY, valleyX, valleyY, strokeW*1.35)
	addSeg(valleyX, valleyY, barStartX, barY, strokeW)
	addSeg(barStartX, barY, barEndX, barY, strokeW)
}
