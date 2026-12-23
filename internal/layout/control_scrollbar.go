package layout

// The classic scrollbar Chrome draws on a list box, in CSS px.
const (
	scrollButtonPx    = 18 // arrow button at each end
	scrollThumbPx     = 9  // thumb and arrow width
	scrollMinThumbPx  = 17
	scrollArrowPx     = 4.5 // arrow height
	scrollArrowInset  = 6   // arrow edge to the track end
	scrollArrowSlices = 6   // the arrow is a stack of thin bars
)

const (
	scrollTrackGray = 252.0 / 255
	scrollPartGray  = 139.0 / 255
)

// paintListBoxScrollbar paints the track and both arrows in the list box's
// right gutter, and the thumb when the options overflow the visible rows. first
// is the option scrolled to the top.
func (e *engine) paintListBoxScrollbar(right, top, height float64, visible, first, total int) {
	unit := e.scalePt(pxToPt(1))
	width := unit * listBoxScrollbarPx

	if unit <= 0 || height < unit*two*scrollButtonPx {
		return
	}

	left := right - width
	partW := unit * scrollThumbPx
	partX := left + (width-partW)/two

	fill := func(x, y, w, h, gray, radius float64) {
		e.add(Op{Kind: OpFillRect, X: x, Y: y, W: w, H: h, R: gray, G: gray, B: gray, Alpha: 1, Radius: radius})
	}

	fill(left, top, width, height, scrollTrackGray, 0)

	slice := unit * scrollArrowPx / scrollArrowSlices
	up := top + unit*scrollArrowInset
	down := top + height - unit*scrollArrowInset - slice

	for i := range scrollArrowSlices {
		w := partW * (float64(i) + 1/two) / scrollArrowSlices
		x := partX + (partW-w)/two
		offset := float64(i) * slice
		fill(x, up+offset, w, slice, scrollPartGray, 0)
		fill(x, down-offset, w, slice, scrollPartGray, 0)
	}

	if total <= visible {
		return
	}

	room := height - unit*two*scrollButtonPx
	thumb := min(room, max(unit*scrollMinThumbPx, room*float64(visible)/float64(total)))

	offset := min(room-thumb, room*float64(first)/float64(total))

	fill(partX, top+unit*scrollButtonPx+offset, partW, thumb, scrollPartGray, partW/two)
}
