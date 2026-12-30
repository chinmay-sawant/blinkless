package layout

import (
	"fmt"
	"math"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

const (
	boxShadowProp       = "box-shadow"
	insetKeyword        = "inset"
	boxShadowMaxTokens  = 6 // inset + x y blur spread + color
	boxShadowMaxLengths = 4 // x y blur spread
)

type parsedBoxShadow struct {
	x, y, blur, spread float64
	color              [3]float64
	alpha              float64
	inset              bool
}

// parseBoxShadowList parses all comma-separated box-shadow layers.
func parseBoxShadowList(value string, current [3]float64, fsize float64) []parsedBoxShadow {
	layers := splitCommaLayers(value)
	var list []parsedBoxShadow
	for _, layer := range layers {
		layer = strings.TrimSpace(layer)
		if layer == "" || strings.EqualFold(layer, cssDisplayNone) {
			continue
		}
		if s, ok := parseBoxShadowLayer(layer, current, fsize); ok {
			list = append(list, s)
		}
	}
	return list
}

// parseBoxShadowLayer reads [inset] offset-x offset-y [blur [spread]] [color].
func parseBoxShadowLayer(value string, current [3]float64, fsize float64) (parsedBoxShadow, bool) {
	var tokens [boxShadowMaxTokens]string

	tokenCount := splitSpaceTokens(value, tokens[:])
	if tokenCount < 2 || tokenCount > len(tokens) {
		return parsedBoxShadow{}, false
	}

	lengths, lengthCount, color, alpha, inset, ok := collectBoxShadowTokens(tokens[:tokenCount], current, fsize)
	if !ok {
		return parsedBoxShadow{}, false
	}

	return boxShadowFromLengths(lengths, lengthCount, color, alpha, inset)
}

func collectBoxShadowTokens(
	tokens []string, current [3]float64, fsize float64,
) ([boxShadowMaxLengths]float64, int, [3]float64, float64, bool, bool) {
	var (
		lengths     [boxShadowMaxLengths]float64
		lengthCount int
		color       = current
		alpha       = 1.0
		inset       = false
	)

	for _, tok := range tokens {
		if strings.EqualFold(tok, insetKeyword) {
			inset = true

			continue
		}

		if strings.EqualFold(tok, "currentcolor") {
			color = current
			alpha = 1.0

			continue
		}

		if r, g, b, a, parsedOK := css.ParseColor(tok); parsedOK {
			color = [3]float64{float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0}
			alpha = a

			continue
		}

		length, lengthOK := plainLength(tok, fsize, 0)
		if !lengthOK || lengthCount >= len(lengths) {
			return lengths, 0, color, alpha, false, false
		}

		lengths[lengthCount] = length
		lengthCount++
	}

	return lengths, lengthCount, color, alpha, inset, true
}

func boxShadowFromLengths(
	lengths [boxShadowMaxLengths]float64, lengthCount int, color [3]float64, alpha float64, inset bool,
) (parsedBoxShadow, bool) {
	if lengthCount < 2 {
		return parsedBoxShadow{}, false
	}

	blur := 0.0
	spread := 0.0

	if lengthCount >= 3 {
		if lengths[2] < 0 {
			return parsedBoxShadow{}, false
		}

		blur = lengths[2]
	}

	if lengthCount >= boxShadowMaxLengths {
		spread = lengths[3]
	}

	return parsedBoxShadow{
		x:      lengths[0],
		y:      lengths[1],
		blur:   blur,
		spread: spread,
		color:  color,
		alpha:  alpha,
		inset:  inset,
	}, true
}

// ParseBoxShadowBlur parses a CSS blur radius (third length) for box-shadow-blur.
// It returns the length in points and ok==true when the value is a valid
// non-negative length (em/rem/px/pt etc resolved against fsize). A missing or
// invalid value returns ok==false so the caller keeps the prior style.
func ParseBoxShadowBlur(value string, fsize float64) (float64, bool) {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, cssDisplayNone) || strings.EqualFold(value, cssKeywordInitial) {
		return 0, false
	}
	v, ok := plainLength(value, fsize, 0)
	if !ok || v < 0 {
		return 0, false
	}
	return v, true
}

// ApplyBoxShadowBlur parses value and, when valid, writes it to style.
// It sets BoxShadowSet so the shadow layer is painted even when the shorthand
// raw is empty (longhand-only authoring). Returns true when handled.
func ApplyBoxShadowBlur(style *ResolvedStyle, value string, fsize float64) bool {
	if style == nil {
		return false
	}
	v, ok := ParseBoxShadowBlur(value, fsize)
	if !ok {
		if strings.EqualFold(strings.TrimSpace(value), cssDisplayNone) {
			clearBoxShadow(style)
			return true
		}
		return false
	}
	style.editEffects().BoxShadowBlur = v
	style.editEffects().BoxShadowSet = true
	syncBoxShadowRaw(style, nil)
	return true
}

// ParseBoxShadowSpread parses a CSS spread radius (fourth length) for
// box-shadow-spread. Negative values are allowed per CSS; they shrink the
// shadow. Returns ok==false for missing/invalid.
func ParseBoxShadowSpread(value string, fsize float64) (float64, bool) {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, cssDisplayNone) || strings.EqualFold(value, cssKeywordInitial) {
		return 0, false
	}
	v, ok := plainLength(value, fsize, 0)
	if !ok {
		return 0, false
	}
	return v, true
}

// ApplyBoxShadowSpread parses value and writes style.BoxShadowSpread.
func ApplyBoxShadowSpread(style *ResolvedStyle, value string, fsize float64) bool {
	if style == nil {
		return false
	}
	v, ok := ParseBoxShadowSpread(value, fsize)
	if !ok {
		if strings.EqualFold(strings.TrimSpace(value), cssDisplayNone) {
			clearBoxShadow(style)
			return true
		}
		return false
	}
	style.editEffects().BoxShadowSpread = v
	style.editEffects().BoxShadowSet = true
	syncBoxShadowRaw(style, nil)
	return true
}

// ParseBoxShadowColor parses a CSS color for box-shadow-color against the
// element's current color. It returns the 0..1 RGB triple, alpha, and ok.
func ParseBoxShadowColor(value string, current [3]float64) ([3]float64, float64, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return [3]float64{}, 0, false
	}
	if strings.EqualFold(value, "currentcolor") {
		return current, 1.0, true
	}
	if strings.EqualFold(value, cssKeywordInitial) || strings.EqualFold(value, cssDisplayNone) {
		return [3]float64{}, 0, false
	}
	r, g, b, a, ok := css.ParseColor(value)
	if !ok {
		return [3]float64{}, 0, false
	}
	return [3]float64{float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0}, a, true
}

// ApplyBoxShadowColor parses value and writes style.BoxShadowColor.
func ApplyBoxShadowColor(style *ResolvedStyle, value string) bool {
	if style == nil {
		return false
	}
	c, alpha, ok := ParseBoxShadowColor(value, style.Color)
	if !ok {
		return false
	}
	style.editEffects().BoxShadowColor = c
	style.editEffects().BoxShadowSet = true
	syncBoxShadowRaw(style, &alpha)
	return true
}

// ParseBoxShadowOffset parses box-shadow-offset which may be one or two
// lengths (x y). A single length sets both axes (common authoring shorthand
// for symmetric offset). Returns x, y in points.
func ParseBoxShadowOffset(value string, fsize float64) (float64, float64, bool) {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, cssDisplayNone) || strings.EqualFold(value, cssKeywordInitial) {
		return 0, 0, false
	}
	var toks [2]string
	n := splitSpaceTokens(value, toks[:])
	if n == 0 || n > 2 {
		return 0, 0, false
	}
	x, ok := plainLength(toks[0], fsize, 0)
	if !ok {
		return 0, 0, false
	}
	if n == 1 {
		// Single token: treat as uniform offset for both axes so that
		// "box-shadow-offset: 2pt" matches shorthand 2px 2px expectation.
		return x, x, true
	}
	y, ok := plainLength(toks[1], fsize, 0)
	if !ok {
		return 0, 0, false
	}
	return x, y, true
}

// ApplyBoxShadowOffset parses value and writes style.BoxShadowX/Y.
func ApplyBoxShadowOffset(style *ResolvedStyle, value string, fsize float64) bool {
	if style == nil {
		return false
	}
	x, y, ok := ParseBoxShadowOffset(value, fsize)
	if !ok {
		return false
	}
	style.editEffects().BoxShadowX = x
	style.editEffects().BoxShadowY = y
	style.editEffects().BoxShadowSet = true
	syncBoxShadowRaw(style, nil)
	return true
}

// ParseBoxShadowInset parses box-shadow-position / box-shadow-inset. The CSS
// value "inset" yields true; "outset", "initial", or empty yields false.
// "none" is handled by the caller as a full clear.
func ParseBoxShadowInset(value string) (bool, bool) {
	v := strings.ToLower(strings.TrimSpace(value))
	switch v {
	case insetKeyword:
		return true, true
	case "outset", cssKeywordInitial, "":
		return false, true
	case cssDisplayNone:
		return false, true
	default:
		return false, false
	}
}

// ApplyBoxShadowPosition parses box-shadow-position (inset/outset) and stores
// style.BoxShadowInset. A longhand that follows a box-shadow shorthand updates
// the first layer of that shorthand (CSS Borders 4: longhands set the
// matching component of the shadow list), see syncBoxShadowRaw.
func ApplyBoxShadowPosition(style *ResolvedStyle, value string) bool {
	if style == nil {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(value), cssDisplayNone) {
		clearBoxShadow(style)
		return true
	}
	inset, ok := ParseBoxShadowInset(value)
	if !ok {
		return false
	}
	style.editEffects().BoxShadowInset = inset
	style.editEffects().BoxShadowSet = true
	syncBoxShadowRaw(style, nil)
	return true
}

// appendBoxShadow paints box-shadow layers in reverse order so layer 0 is on
// top. insetOnly selects inset vs outset layers: callers paint outset behind
// the background and inset after it so the fill does not hide inner rims.
func (e *engine) appendBoxShadow(
	dst []Op, sty *ResolvedStyle, posX, posY, width, height float64,
	radiusX, radiusY [4]float64, insetOnly bool,
) []Op {
	if e == nil || sty == nil || !sty.effects().BoxShadowSet || width <= 0 || height <= 0 {
		return dst
	}

	shadows := parseBoxShadowList(sty.effects().BoxShadowRaw, sty.Color, sty.FontSize)
	if len(shadows) == 0 {
		shadows = []parsedBoxShadow{{
			x: sty.effects().BoxShadowX, y: sty.effects().BoxShadowY, blur: sty.effects().BoxShadowBlur,
			spread: sty.effects().BoxShadowSpread, color: sty.effects().BoxShadowColor, alpha: 1.0, inset: sty.effects().BoxShadowInset,
		}}
	}

	for i := len(shadows) - 1; i >= 0; i-- {
		shadow := shadows[i]
		// An op alpha of zero reads as "not set" and would paint solid, so a
		// fully transparent layer is dropped here.
		if shadow.inset != insetOnly || shadow.alpha <= 0 {
			continue
		}
		if shadow.inset {
			dst = e.appendInsetBoxShadow(dst, shadow, posX, posY, width, height, radiusX, radiusY)
		} else {
			dst = e.appendOuterBoxShadow(dst, shadow, posX, posY, width, height, radiusX, radiusY)
		}
	}

	return dst
}

func (e *engine) appendOuterBoxShadow(
	dst []Op, shadow parsedBoxShadow, posX, posY, width, height float64,
	radiusX, radiusY [4]float64,
) []Op {
	spread := e.scalePt(shadow.spread)
	blur := e.scalePt(shadow.blur)
	offX := e.scalePt(shadow.x)
	offY := e.scalePt(shadow.y)
	originX := posX + offX - spread
	originY := posY + offY - spread
	shadowW := width + spread*2
	shadowH := height + spread*2

	if shadowW <= 0 || shadowH <= 0 {
		return dst
	}

	if blur > 0 {
		return appendBlurredShadowLayers(dst, shadow, originX, originY, shadowW, shadowH, blur, shadow.alpha, radiusX, radiusY)
	}

	coreOp := shadowFillOp(originX, originY, shadowW, shadowH, shadow.color, radiusX, radiusY)
	coreOp.Alpha = shadow.alpha

	return append(dst, coreOp)
}

// boxShadowSmoothSteps is how many stacked fills trace one blurred edge.
const boxShadowSmoothSteps = 10

// appendBlurredShadowLayers approximates a Gaussian blurred shadow with stacked
// translucent fills. The edge fades from nothing at blur outside the shadow
// box to the full alpha at blur inside it, passing half alpha at the edge,
// following a smoothstep curve. Each fill's alpha is chosen so the alphas
// composite to that curve.
func appendBlurredShadowLayers(
	dst []Op, shadow parsedBoxShadow, originX, originY, shadowW, shadowH, blur, baseAlpha float64,
	radiusX, radiusY [4]float64,
) []Op {
	prev := 0.0

	for step := 1; step <= boxShadowSmoothSteps; step++ {
		unit := float64(step) / float64(boxShadowSmoothSteps)
		target := baseAlpha * unit * unit * (3 - 2*unit)

		if target >= 1 {
			target = 0.999
		}

		layerAlpha := 1 - (1-target)/(1-prev)
		prev = target

		// Outermost fill first: expand runs from +blur down to -blur.
		expand := blur * (1 - 2*(float64(step)-0.5)/float64(boxShadowSmoothSteps))
		width, height := shadowW+expand*2, shadowH+expand*2

		if width <= 0 || height <= 0 || layerAlpha <= 0 {
			continue
		}

		rx, ry := radiusX, radiusY
		for i := range rx {
			rx[i] = math.Max(rx[i]+expand, 0)
			ry[i] = math.Max(ry[i]+expand, 0)
		}

		// Snap to a 1/64 pt grid so a translated relayout and a fresh layout
		// agree to the last bit (the offsets here are not dyadic fractions).
		op := shadowFillOp(
			snapShadowCoord(originX-expand), snapShadowCoord(originY-expand),
			snapShadowCoord(width), snapShadowCoord(height), shadow.color, rx, ry,
		)
		op.Alpha = layerAlpha
		dst = append(dst, op)
	}

	return dst
}

func (e *engine) appendInsetBoxShadow(
	dst []Op, shadow parsedBoxShadow, posX, posY, width, height float64,
	radiusX, radiusY [4]float64,
) []Op {
	spread := e.scalePt(shadow.spread)
	blur := e.scalePt(shadow.blur)
	offX := e.scalePt(shadow.x)
	offY := e.scalePt(shadow.y)

	baseAlpha := shadow.alpha

	if blur <= 0 {
		rims := insetShadowRims{
			topH:   clampInsetDim(offY+spread, height),
			botH:   clampInsetDim(-offY+spread, height),
			leftW:  clampInsetDim(offX+spread, width),
			rightW: clampInsetDim(-offX+spread, width),
			alpha:  baseAlpha,
		}
		return appendInsetShadowRims(dst, shadow, posX, posY, width, height, radiusX, radiusY, rims)
	}

	prev := 0.0
	for step := 1; step <= boxShadowSmoothSteps; step++ {
		unit := float64(step) / float64(boxShadowSmoothSteps)
		target := baseAlpha * unit * unit * (3 - 2*unit)
		if target >= 1 {
			target = 0.999
		}

		layerAlpha := 1 - (1-target)/(1-prev)
		prev = target
		if layerAlpha <= 0 {
			continue
		}

		// Innermost faintest band first: frac runs from ~1 down to ~0,
		// mirroring appendBlurredShadowLayers inward from the box edge.
		frac := 1 - (float64(step)-0.5)/float64(boxShadowSmoothSteps)
		rims := insetShadowRims{
			topH:   clampInsetDim(offY+spread+blur*frac, height),
			botH:   clampInsetDim(-offY+spread+blur*frac, height),
			leftW:  clampInsetDim(offX+spread+blur*frac, width),
			rightW: clampInsetDim(-offX+spread+blur*frac, width),
			alpha:  layerAlpha,
		}
		dst = appendInsetShadowRims(dst, shadow, posX, posY, width, height, radiusX, radiusY, rims)
	}

	return dst
}

func clampInsetDim(v, limit float64) float64 {
	if v <= 0 {
		return 0
	}
	if v > limit {
		return limit
	}
	return v
}

// insetShadowRims is one band of the inset wash: rim thickness per side and alpha.
type insetShadowRims struct {
	topH, botH, leftW, rightW float64
	alpha                     float64
}

func appendInsetShadowRims(
	dst []Op, shadow parsedBoxShadow, posX, posY, width, height float64,
	radiusX, radiusY [4]float64, rims insetShadowRims,
) []Op {
	topH := rims.topH
	botH := rims.botH
	if topH+botH > height {
		botH = math.Max(0, height-topH)
	}

	if topH > 0 {
		rx := [4]float64{radiusX[0], radiusX[1], 0, 0}
		ry := [4]float64{radiusY[0], radiusY[1], 0, 0}
		op := shadowFillOp(
			snapShadowCoord(posX), snapShadowCoord(posY),
			snapShadowCoord(width), snapShadowCoord(topH), shadow.color, rx, ry,
		)
		op.Alpha = rims.alpha
		dst = append(dst, op)
	}
	if botH > 0 {
		rx := [4]float64{0, 0, radiusX[2], radiusX[3]}
		ry := [4]float64{0, 0, radiusY[2], radiusY[3]}
		op := shadowFillOp(
			snapShadowCoord(posX), snapShadowCoord(posY+height-botH),
			snapShadowCoord(width), snapShadowCoord(botH), shadow.color, rx, ry,
		)
		op.Alpha = rims.alpha
		dst = append(dst, op)
	}

	midY := posY + topH
	midH := height - topH - botH
	if midH <= 0 {
		return dst
	}

	leftW := rims.leftW
	rightW := rims.rightW
	if leftW+rightW > width {
		rightW = math.Max(0, width-leftW)
	}

	if leftW > 0 {
		var rx, ry [4]float64
		if topH == 0 {
			rx[0], ry[0] = radiusX[0], radiusY[0]
		}
		if botH == 0 {
			rx[3], ry[3] = radiusX[3], radiusY[3]
		}
		op := shadowFillOp(
			snapShadowCoord(posX), snapShadowCoord(midY),
			snapShadowCoord(leftW), snapShadowCoord(midH), shadow.color, rx, ry,
		)
		op.Alpha = rims.alpha
		dst = append(dst, op)
	}
	if rightW > 0 {
		var rx, ry [4]float64
		if topH == 0 {
			rx[1], ry[1] = radiusX[1], radiusY[1]
		}
		if botH == 0 {
			rx[2], ry[2] = radiusX[2], radiusY[2]
		}
		op := shadowFillOp(
			snapShadowCoord(posX+width-rightW), snapShadowCoord(midY),
			snapShadowCoord(rightW), snapShadowCoord(midH), shadow.color, rx, ry,
		)
		op.Alpha = rims.alpha
		dst = append(dst, op)
	}

	return dst
}

func shadowFillOp(
	x, y, width, height float64, color [3]float64, radiusX, radiusY [4]float64,
) Op {
	return Op{
		Kind: OpFillRect, X: x, Y: y, W: width, H: height,
		R: color[0], G: color[1], B: color[2],
		Radius: uniformRadius(radiusX), RadiusY: uniformRadius(radiusY),
		RadiusTopLeft: radiusX[0], RadiusTopRight: radiusX[1],
		RadiusBottomRight: radiusX[2], RadiusBottomLeft: radiusX[3],
		RadiusTopLeftY: radiusY[0], RadiusTopRightY: radiusY[1],
		RadiusBottomRightY: radiusY[2], RadiusBottomLeftY: radiusY[3],
	}
}

// syncBoxShadowRaw writes the structured first-layer fields back into the
// shorthand layer list when one is set, so a box-shadow-* longhand declared
// after the shorthand changes the painted shadow. Later layers are kept. With
// no shorthand the structured fields paint on their own and nothing is done.
// A non-nil alpha replaces the first layer's alpha (box-shadow-color).
func syncBoxShadowRaw(style *ResolvedStyle, alpha *float64) {
	raw := style.effects().BoxShadowRaw
	if raw == "" {
		return
	}

	shadows := parseBoxShadowList(raw, style.Color, style.FontSize)
	if len(shadows) == 0 {
		return
	}

	first := &shadows[0]
	first.x, first.y = style.effects().BoxShadowX, style.effects().BoxShadowY
	first.blur, first.spread = style.effects().BoxShadowBlur, style.effects().BoxShadowSpread
	first.color, first.inset = style.effects().BoxShadowColor, style.effects().BoxShadowInset

	if alpha != nil {
		first.alpha = *alpha
	}

	layers := make([]string, 0, len(shadows))

	for _, shadow := range shadows {
		layer := fmt.Sprintf("%.4fpt %.4fpt %.4fpt %.4fpt rgba(%d, %d, %d, %.4f)",
			shadow.x, shadow.y, shadow.blur, shadow.spread,
			int(math.Round(shadow.color[0]*255)), int(math.Round(shadow.color[1]*255)),
			int(math.Round(shadow.color[2]*255)), shadow.alpha)
		if shadow.inset {
			layer = insetKeyword + " " + layer
		}

		layers = append(layers, layer)
	}

	style.editEffects().BoxShadowRaw = strings.Join(layers, ", ")
}

// snapShadowCoord rounds a shadow layer coordinate to 1/64 pt.
func snapShadowCoord(v float64) float64 {
	const grid = 64.0

	return math.Round(v*grid) / grid
}
