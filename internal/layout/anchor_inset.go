package layout

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// The CSS anchor() and anchor-size() functions in inset and size properties
// (css-anchor-position-1, sections 3.1 and 4), including calc() expressions
// wrapping them and position-try-fallbacks flip tactics on anchor insets.

// isAnchorFunc reports whether value is an anchor(), anchor-size(), or calc()
// expression referencing anchor() or anchor-size().
func isAnchorFunc(value string) bool {
	low := strings.ToLower(strings.TrimSpace(value))
	if strings.HasPrefix(low, "anchor(") && strings.HasSuffix(low, ")") {
		return true
	}

	if strings.HasPrefix(low, "anchor-size(") && strings.HasSuffix(low, ")") {
		return true
	}

	if strings.HasPrefix(low, "calc(") && strings.HasSuffix(low, ")") {
		return strings.Contains(low, "anchor(") || strings.Contains(low, "anchor-size(")
	}

	return false
}

// isAnchorSizeExpr reports whether value is an anchor-size() call or a calc()
// expression referencing anchor-size().
func isAnchorSizeExpr(value string) bool {
	low := strings.ToLower(strings.TrimSpace(value))
	if strings.HasPrefix(low, "anchor-size(") && strings.HasSuffix(low, ")") {
		return true
	}

	if strings.HasPrefix(low, "calc(") && strings.HasSuffix(low, ")") {
		return strings.Contains(low, "anchor-size(")
	}

	return false
}

// applyAnchorInset stores an anchor()/anchor-size()/calc() inset on style.
// It returns false for any other value or property so the plain length path runs.
func applyAnchorInset(style *ResolvedStyle, prop, value string) bool {
	if !isAnchorFunc(value) {
		return false
	}

	positioning := style.editPositioning()
	raw := strings.TrimSpace(value)

	switch prop {
	case cssVerticalAlignTop:
		positioning.AnchorTop, positioning.Top, positioning.TopAuto, positioning.TopIsPct = raw, 0, true, false
	case floatRight:
		positioning.AnchorRight, positioning.Right, positioning.RightAuto, positioning.RightIsPct = raw, 0, true, false
	case cssVerticalAlignBottom:
		positioning.AnchorBottom, positioning.Bottom, positioning.BottomAuto, positioning.BottomIsPct = raw, 0, true, false
	case floatLeft:
		positioning.AnchorLeft, positioning.Left, positioning.LeftAuto, positioning.LeftIsPct = raw, 0, true, false
	default:
		return false
	}

	return true
}

// applyAnchorSize stores an anchor-size() or calc(...anchor-size()...) width/height
// on style, leaving the static length unset until the anchor pass resolves it.
func applyAnchorSize(style *ResolvedStyle, prop, value string) bool {
	if !isAnchorSizeExpr(value) {
		return false
	}

	raw := strings.TrimSpace(value)
	switch prop {
	case "width":
		style.editPositioning().AnchorWidth = raw
		style.Width = -1
		style.WidthPercent = -1
	case "height":
		style.editPositioning().AnchorHeight = raw
		style.Height = -1
		style.HeightPercent = -1
	default:
		return false
	}

	return true
}

// anchorInsets is the four raw inset values in top, right, bottom, left order.
type anchorInsets [4]string

func (in anchorInsets) any() bool {
	for _, v := range in {
		if v != "" {
			return true
		}
	}

	return false
}

func styleAnchorInsets(sty *ResolvedStyle) anchorInsets {
	pos := sty.positioning()

	return anchorInsets{pos.AnchorTop, pos.AnchorRight, pos.AnchorBottom, pos.AnchorLeft}
}

func ruleAnchorInsets(rule *css.PositionTryRule) anchorInsets {
	var out anchorInsets

	for idx, raw := range []string{rule.Top, rule.Right, rule.Bottom, rule.Left} {
		if isAnchorFunc(raw) {
			out[idx] = strings.TrimSpace(raw)
		}
	}

	return out
}

// anchorSideCoord resolves the side argument of anchor() to a canvas coordinate
// on one axis. insetIdx is 0=top, 1=right, 2=bottom, 3=left.
func anchorSideCoord(side string, insetIdx int, vertical bool, anchor *box) (float64, bool) {
	start, size := anchor.x, anchor.w
	if vertical {
		start, size = anchor.y, anchor.height
	}

	switch side {
	case "center":
		return start + size/2, true
	case "start", "self-start":
		return start, true
	case "end", "self-end":
		return start + size, true
	case "inside":
		if insetIdx == 0 || insetIdx == 3 {
			return start, true
		}

		return start + size, true
	case "outside":
		if insetIdx == 0 || insetIdx == 3 {
			return start + size, true
		}

		return start, true
	case "top", "bottom":
		if !vertical {
			return 0, false
		}

		if side == "top" {
			return start, true
		}

		return start + size, true
	case "left", "right":
		if vertical {
			return 0, false
		}

		if side == "left" {
			return start, true
		}

		return start + size, true
	}

	if pct, ok := strings.CutSuffix(side, "%"); ok {
		if val, err := strconv.ParseFloat(strings.TrimSpace(pct), 64); err == nil {
			return start + size*val/100, true
		}
	}

	return 0, false
}

// anchorInsetCoord resolves one anchor(<side>) call to a canvas coordinate.
func anchorInsetCoord(raw string, vertical bool, anchor *box) (float64, bool) {
	return evalAnchorCall(raw, -1, vertical, anchor, 0, 0)
}

// evalAnchorCall resolves one anchor(...) call. When insetIdx is 0..3 it
// returns the inset distance from the matching containing-block edge; when
// insetIdx < 0 it returns the raw canvas coordinate.
func evalAnchorCall(
	raw string, insetIdx int, vertical bool, anchor *box, cbStart, cbSize float64,
) (float64, bool) {
	low := strings.TrimSpace(raw)
	if len(low) < len("anchor()") || !strings.EqualFold(low[:7], "anchor(") || low[len(low)-1] != ')' {
		return 0, false
	}

	inner := strings.TrimSpace(low[7 : len(low)-1])
	if cut := strings.Index(inner, ","); cut >= 0 {
		inner = inner[:cut]
	}

	side := ""
	for _, tok := range strings.Fields(strings.ToLower(inner)) {
		if !strings.HasPrefix(tok, "--") {
			side = tok
		}
	}

	coord, ok := anchorSideCoord(side, insetIdx, vertical, anchor)
	if !ok {
		return 0, false
	}

	switch insetIdx {
	case 0, 3: // top, left: distance from CB start edge
		return coord - cbStart, true
	case 1, 2: // right, bottom: distance from CB end edge
		return (cbStart + cbSize) - coord, true
	default:
		return coord, true
	}
}

// evalAnchorSizeCall resolves one anchor-size(...) call to a canvas dimension.
func evalAnchorSizeCall(raw string, vertical bool, anchor *box) (float64, bool) {
	low := strings.TrimSpace(raw)
	if len(low) < len("anchor-size()") || !strings.EqualFold(low[:12], "anchor-size(") || low[len(low)-1] != ')' {
		return 0, false
	}

	inner := strings.TrimSpace(low[12 : len(low)-1])
	if cut := strings.Index(inner, ","); cut >= 0 {
		inner = inner[:cut]
	}

	dim := ""
	for _, tok := range strings.Fields(strings.ToLower(inner)) {
		if !strings.HasPrefix(tok, "--") {
			dim = tok
		}
	}

	switch dim {
	case "":
		if vertical {
			return anchor.height, true
		}

		return anchor.w, true
	case "width", "inline", "self-inline":
		return anchor.w, true
	case "height", "block", "self-block":
		return anchor.height, true
	default:
		return 0, false
	}
}

// evalAnchorExpr evaluates an anchor(), anchor-size(), or calc() expression
// into canvas points. insetIdx is 0=top, 1=right, 2=bottom, 3=left, -1=size.
func evalAnchorExpr(
	raw string, insetIdx int, vertical bool, anchor *box,
	cbStart, cbSize, fontSize, scale float64,
) (float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || anchor == nil {
		return 0, false
	}

	low := strings.ToLower(s)
	if strings.HasPrefix(low, "anchor(") && matchingParen(s, 6) == len(s)-1 {
		return evalAnchorCall(s, insetIdx, vertical, anchor, cbStart, cbSize)
	}

	if strings.HasPrefix(low, "anchor-size(") && matchingParen(s, 11) == len(s)-1 {
		return evalAnchorSizeCall(s, vertical, anchor)
	}

	if strings.HasPrefix(low, "calc(") && matchingParen(s, 4) == len(s)-1 {
		inner := s[5 : len(s)-1]
		substituted, ok := substituteAnchorCalls(inner, insetIdx, vertical, anchor, cbStart, cbSize)
		if !ok {
			return 0, false
		}

		return evalAnchorCalc(substituted, cbSize, fontSize, scale)
	}

	return 0, false
}

// matchingParen returns the index of the ')' matching the '(' at openIdx, or -1.
func matchingParen(s string, openIdx int) int {
	if openIdx < 0 || openIdx >= len(s) || s[openIdx] != '(' {
		return -1
	}

	depth := 0
	for i := openIdx; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}

	return -1
}

// substituteAnchorCalls replaces every anchor(...) and anchor-size(...) call
// inside a calc() body with its resolved canvas-point number (tagged "rawpt").
func substituteAnchorCalls(
	expr string, insetIdx int, vertical bool, anchor *box, cbStart, cbSize float64,
) (string, bool) {
	var out strings.Builder

	low := strings.ToLower(expr)
	for i := 0; i < len(expr); {
		if strings.HasPrefix(low[i:], "anchor-size(") && (i == 0 || !isIdentByte(low[i-1])) {
			end := matchingParen(expr, i+11)
			if end < 0 {
				return "", false
			}

			val, ok := evalAnchorSizeCall(expr[i:end+1], vertical, anchor)
			if !ok {
				return "", false
			}

			fmt.Fprintf(&out, "%.6grawpt", val)
			i = end + 1

			continue
		}

		if strings.HasPrefix(low[i:], "anchor(") && (i == 0 || !isIdentByte(low[i-1])) {
			end := matchingParen(expr, i+6)
			if end < 0 {
				return "", false
			}

			val, ok := evalAnchorCall(expr[i:end+1], insetIdx, vertical, anchor, cbStart, cbSize)
			if !ok {
				return "", false
			}

			fmt.Fprintf(&out, "%.6grawpt", val)
			i = end + 1

			continue
		}

		out.WriteByte(expr[i])
		i++
	}

	return out.String(), true
}

func isIdentByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '-' || b == '_'
}

// anchorCalcParser is a small recursive-descent evaluator for CSS calc() bodies
// after anchor()/anchor-size() substitution.
type anchorCalcParser struct {
	s        string
	pos      int
	cbSize   float64
	fontSize float64
	scale    float64
}

func evalAnchorCalc(expr string, cbSize, fontSize, scale float64) (float64, bool) {
	if scale <= 0 {
		scale = 1
	}

	if fontSize <= 0 {
		fontSize = 12
	}

	p := &anchorCalcParser{s: expr, cbSize: cbSize, fontSize: fontSize, scale: scale}
	val, ok := p.parseAddSub()
	p.skipSpace()
	if !ok || p.pos != len(p.s) || math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, false
	}

	return val, true
}

func (p *anchorCalcParser) skipSpace() {
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\t' || p.s[p.pos] == '\n' || p.s[p.pos] == '\r') {
		p.pos++
	}
}

func (p *anchorCalcParser) parseAddSub() (float64, bool) {
	left, ok := p.parseMulDiv()
	if !ok {
		return 0, false
	}

	for {
		p.skipSpace()
		if p.pos >= len(p.s) {
			return left, true
		}

		op := p.s[p.pos]
		if op != '+' && op != '-' {
			return left, true
		}

		p.pos++
		right, ok := p.parseMulDiv()
		if !ok {
			return 0, false
		}

		if op == '+' {
			left += right
		} else {
			left -= right
		}
	}
}

func (p *anchorCalcParser) parseMulDiv() (float64, bool) {
	left, ok := p.parseUnary()
	if !ok {
		return 0, false
	}

	for {
		p.skipSpace()
		if p.pos >= len(p.s) {
			return left, true
		}

		op := p.s[p.pos]
		if op != '*' && op != '/' {
			return left, true
		}

		p.pos++
		right, ok := p.parseUnary()
		if !ok {
			return 0, false
		}

		if op == '*' {
			left *= right
		} else {
			if right == 0 {
				return 0, false
			}

			left /= right
		}
	}
}

func (p *anchorCalcParser) parseUnary() (float64, bool) {
	p.skipSpace()
	if p.pos < len(p.s) && (p.s[p.pos] == '+' || p.s[p.pos] == '-') {
		sign := 1.0
		if p.s[p.pos] == '-' {
			sign = -1.0
		}

		p.pos++
		val, ok := p.parseUnary()

		return sign * val, ok
	}

	return p.parsePrimary()
}

func (p *anchorCalcParser) parsePrimary() (float64, bool) {
	p.skipSpace()
	if p.pos >= len(p.s) {
		return 0, false
	}

	if p.s[p.pos] == '(' {
		p.pos++
		val, ok := p.parseAddSub()
		p.skipSpace()
		if !ok || p.pos >= len(p.s) || p.s[p.pos] != ')' {
			return 0, false
		}

		p.pos++

		return val, true
	}

	start := p.pos
	for p.pos < len(p.s) && ((p.s[p.pos] >= '0' && p.s[p.pos] <= '9') || p.s[p.pos] == '.') {
		p.pos++
	}

	if p.pos == start {
		return 0, false
	}

	num, err := strconv.ParseFloat(p.s[start:p.pos], 64)
	if err != nil {
		return 0, false
	}

	unitStart := p.pos
	for p.pos < len(p.s) && ((p.s[p.pos] >= 'a' && p.s[p.pos] <= 'z') || (p.s[p.pos] >= 'A' && p.s[p.pos] <= 'Z') || p.s[p.pos] == '%') {
		p.pos++
	}

	unit := strings.ToLower(p.s[unitStart:p.pos])

	return p.convertUnit(num, unit)
}

func (p *anchorCalcParser) convertUnit(num float64, unit string) (float64, bool) {
	switch unit {
	case "", "rawpt":
		return num, true
	case "px":
		return pxToPt(num) * p.scale, true
	case "pt":
		return num * p.scale, true
	case "em", "rem":
		return num * p.fontSize * p.scale, true
	case "%":
		return p.cbSize * num / 100, true
	default:
		return 0, false
	}
}

// anchorInsetGeometry returns the target top-left for anchor() insets. The
// axis with no anchor() inset keeps fallbackX / fallbackY.
func anchorInsetGeometry(
	in anchorInsets, anchor, target *box, fallbackX, fallbackY float64,
) (float64, float64, bool) {
	x, y, _, _, _, _, ok := anchorInsetGeometryWithCB(
		in, anchor, target, 0, 0, 1e6, 1e6, fallbackX, fallbackY, 12, 1,
	)

	return x, y, ok
}

// anchorInsetGeometryWithCB resolves anchor()/anchor-size()/calc() insets
// against the anchor and containing block, returning the target top-left and
// the inset-modified containing block (rx0, ry0, rx1, ry1) for overflow checks
// and position-try-order sizing.
func anchorInsetGeometryWithCB(
	in anchorInsets, anchor, target *box,
	cbX, cbY, cbW, cbH, fallbackX, fallbackY, fontSize, scale float64,
) (float64, float64, float64, float64, float64, float64, bool) {
	x, y := fallbackX, fallbackY
	rx0, ry0, rx1, ry1 := cbX, cbY, cbX+cbW, cbY+cbH
	placed := false

	if in[3] != "" {
		if dist, ok := evalAnchorExpr(in[3], 3, false, anchor, cbX, cbW, fontSize, scale); ok {
			placed = true
			x = cbX + dist
			if x > rx0 {
				rx0 = x
			}
		}
	} else if in[1] != "" {
		if dist, ok := evalAnchorExpr(in[1], 1, false, anchor, cbX, cbW, fontSize, scale); ok {
			placed = true
			rightEdge := cbX + cbW - dist
			x = rightEdge - target.w
			if rightEdge < rx1 {
				rx1 = rightEdge
			}
		}
	}

	if in[0] != "" {
		if dist, ok := evalAnchorExpr(in[0], 0, true, anchor, cbY, cbH, fontSize, scale); ok {
			placed = true
			y = cbY + dist
			if y > ry0 {
				ry0 = y
			}
		}
	} else if in[2] != "" {
		if dist, ok := evalAnchorExpr(in[2], 2, true, anchor, cbY, cbH, fontSize, scale); ok {
			placed = true
			bottomEdge := cbY + cbH - dist
			y = bottomEdge - target.height
			if bottomEdge < ry1 {
				ry1 = bottomEdge
			}
		}
	}

	return x, y, rx0, ry0, rx1, ry1, placed
}

// flipAnchorInsets applies a CSS position-try flip tactic (flip-block,
// flip-inline, flip-start) to a set of anchor insets.
func flipAnchorInsets(in anchorInsets, tactic string) anchorInsets {
	switch strings.ToLower(strings.TrimSpace(tactic)) {
	case "flip-block":
		return anchorInsets{
			rewriteAnchorFuncSides(in[2], flipBlockSide),
			in[1],
			rewriteAnchorFuncSides(in[0], flipBlockSide),
			in[3],
		}
	case "flip-inline":
		return anchorInsets{
			in[0],
			rewriteAnchorFuncSides(in[3], flipInlineSide),
			in[2],
			rewriteAnchorFuncSides(in[1], flipInlineSide),
		}
	case "flip-start":
		return anchorInsets{
			rewriteAnchorFuncSides(in[3], flipStartSide),
			rewriteAnchorFuncSides(in[2], flipStartSide),
			rewriteAnchorFuncSides(in[1], flipStartSide),
			rewriteAnchorFuncSides(in[0], flipStartSide),
		}
	default:
		return in
	}
}

func flipBlockSide(tok string) string {
	switch tok {
	case "top":
		return "bottom"
	case "bottom":
		return "top"
	case "start":
		return "end"
	case "end":
		return "start"
	case "self-start":
		return "self-end"
	case "self-end":
		return "self-start"
	}

	return flipPercentToken(tok)
}

func flipInlineSide(tok string) string {
	switch tok {
	case "left":
		return "right"
	case "right":
		return "left"
	case "start":
		return "end"
	case "end":
		return "start"
	case "self-start":
		return "self-end"
	case "self-end":
		return "self-start"
	}

	return flipPercentToken(tok)
}

func flipStartSide(tok string) string {
	switch tok {
	case "top":
		return "left"
	case "left":
		return "top"
	case "bottom":
		return "right"
	case "right":
		return "bottom"
	case "width":
		return "height"
	case "height":
		return "width"
	case "inline":
		return "block"
	case "block":
		return "inline"
	case "self-inline":
		return "self-block"
	case "self-block":
		return "self-inline"
	}

	return tok
}

func flipPercentToken(tok string) string {
	if pct, ok := strings.CutSuffix(tok, "%"); ok {
		if val, err := strconv.ParseFloat(strings.TrimSpace(pct), 64); err == nil {
			return fmt.Sprintf("%g%%", 100-val)
		}
	}

	return tok
}

// rewriteAnchorFuncSides rewrites side/dimension tokens inside anchor(...) and
// anchor-size(...) calls within expr.
func rewriteAnchorFuncSides(expr string, fn func(string) string) string {
	if expr == "" {
		return ""
	}

	var out strings.Builder

	low := strings.ToLower(expr)
	for i := 0; i < len(expr); {
		prefixLen := 0
		if strings.HasPrefix(low[i:], "anchor-size(") && (i == 0 || !isIdentByte(low[i-1])) {
			prefixLen = 12
		} else if strings.HasPrefix(low[i:], "anchor(") && (i == 0 || !isIdentByte(low[i-1])) {
			prefixLen = 7
		}

		if prefixLen > 0 {
			end := matchingParen(expr, i+prefixLen-1)
			if end > 0 {
				out.WriteString(expr[i : i+prefixLen])
				inner := expr[i+prefixLen : end]
				head, tail, hasComma := strings.Cut(inner, ",")
				fields := strings.Fields(head)
				for idx, tok := range fields {
					if !strings.HasPrefix(tok, "--") {
						fields[idx] = fn(strings.ToLower(tok))
					}
				}
				out.WriteString(strings.Join(fields, " "))
				if hasComma {
					out.WriteByte(',')
					out.WriteString(tail)
				}
				out.WriteByte(')')
				i = end + 1

				continue
			}
		}

		out.WriteByte(expr[i])
		i++
	}

	return out.String()
}

// resolveAnchorInsetFallback resolves a position-try-fallbacks entry into
// anchor insets when the entry names a @position-try rule with insets or
// applies flip tactics (flip-block, flip-inline, flip-start) to base insets.
func resolveAnchorInsetFallback(
	entry string, base anchorInsets, sheets []*css.Stylesheet,
) (anchorInsets, bool) {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(entry)))
	if len(fields) == 0 {
		return anchorInsets{}, false
	}

	var cur anchorInsets

	tacticStart := 0
	if isAnchorDashedIdent(fields[0]) {
		rule := lookupPositionTry(sheets, fields[0])
		if rule == nil || rule.Area != "" {
			return anchorInsets{}, false
		}

		cur = ruleAnchorInsets(rule)
		if !cur.any() {
			return anchorInsets{}, false
		}

		tacticStart = 1
	} else {
		if !base.any() {
			return anchorInsets{}, false
		}

		cur = base
	}

	for _, tok := range fields[tacticStart:] {
		if !isAnchorTryTactic(tok) {
			return anchorInsets{}, false
		}

		cur = flipAnchorInsets(cur, tok)
	}

	return cur, cur.any()
}

// applyAnchorSizes resolves width/height using anchor-size() or calc() around
// anchor-size() and updates target's geometry and box chrome ops before
// candidate placement runs.
func (e *engine) applyAnchorSizes(target, anchor *box, cbW, cbH float64) {
	if e == nil || target == nil || target.style == nil || anchor == nil {
		return
	}

	pos := target.style.positioning()
	if pos.AnchorWidth == "" && pos.AnchorHeight == "" {
		return
	}

	oldW, oldH := target.w, target.height
	newW, newH := oldW, oldH

	if pos.AnchorWidth != "" {
		if w, ok := evalAnchorExpr(pos.AnchorWidth, -1, false, anchor, 0, cbW, target.style.FontSize, e.scale); ok && w >= 0 {
			if target.style.geometry().BoxSizing != borderBox {
				w += target.style.horizontalChrome(e)
			}

			newW = w
		}
	}

	if pos.AnchorHeight != "" {
		if h, ok := evalAnchorExpr(pos.AnchorHeight, -1, true, anchor, 0, cbH, target.style.FontSize, e.scale); ok && h >= 0 {
			if target.style.geometry().BoxSizing != borderBox {
				h += e.scalePt(target.style.PaddingTop) + e.scalePt(target.style.PaddingBottom) +
					e.scalePt(target.style.borders().BorderTop.Width) + e.scalePt(target.style.borders().BorderBottom.Width)
			}

			newH = h
		}
	}

	if newW == oldW && newH == oldH {
		return
	}

	target.w = newW
	target.height = newH
	e.resizeBoxChromeOps(target, oldW, oldH, newW, newH)
}

// resizeBoxChromeOps updates background/border rect ops on target whose size
// matched oldW x oldH to the new anchor-sized dimensions.
func (e *engine) resizeBoxChromeOps(target *box, oldW, oldH, newW, newH float64) {
	const eps = 0.5
	resizeOp := func(op *Op) {
		if op.Kind != OpFillRect && op.Kind != OpStrokeRect {
			return
		}

		if math.Abs(op.X-target.x) <= eps && math.Abs(op.Y-target.y) <= eps &&
			math.Abs(op.W-oldW) <= eps && math.Abs(op.H-oldH) <= eps {
			op.W = newW
			op.H = newH
		}
	}

	if target.opEnd >= target.opStart {
		for k := target.opStart; k <= target.opEnd && k < len(e.ops); k++ {
			resizeOp(&e.ops[k])
		}
	}

	for k := range target.deferredChrome {
		resizeOp(&target.deferredChrome[k])
	}
}
