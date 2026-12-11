package layout

// maxLatin1Rune gates fake-bold synthesis to Latin text. Stroking CJK outlines
// leaves horizontal streaks, so those runs stay unstroked.
const maxLatin1Rune = 0xFF

// PaintStyle is the resolved per-op appearance for display-list consumers:
// raw RGB, source alpha, stroke min-width, and the Latin-only fake-bold gate.
type PaintStyle struct {
	FillR, FillG, FillB float64
	FillAlpha           float64
	StrokeWidth         float64
	FakeBold            bool
}

// FakeBoldFor reports whether CSS bold should be synthesized for op.
// Latin only. CJK stroking produces streak artifacts.
func FakeBoldFor(paintOp *Op) bool {
	noFakeBold := paintOp != nil && paintOp.opExtra != nil && paintOp.opExtra.NoFakeBold
	if paintOp == nil || noFakeBold || !paintOp.Bold ||
		(paintOp.Font != nil && paintOp.Font.Bold()) {
		return false
	}

	for _, r := range paintOp.Text {
		if r > maxLatin1Rune {
			return false
		}
	}

	return true
}

// pdfPaintOpacity folds element opacity with the op alpha. Zero means no
// override. Only values strictly between 0 and 1 change the result.
func pdfPaintOpacity(paintOp *Op, includeAlpha bool) float64 {
	opacity := 1.0
	if paintOp == nil {
		return opacity
	}

	paintOp.bindEmptyExtra()

	if paintOp.PaintOpacity > 0 && paintOp.PaintOpacity < 1 {
		opacity = paintOp.PaintOpacity
	}

	if includeAlpha && paintOp.Alpha > 0 && paintOp.Alpha < 1 {
		opacity *= paintOp.Alpha
	}

	return opacity
}
