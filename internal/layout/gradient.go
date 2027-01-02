//nolint:gocritic // grad
package layout

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

type gradientStop struct {
	r, g, b float64
	a       float64
	pos     float64 // 0..1, or the raw length in points while isLen is set
	hasPos  bool
	// isLen marks a stop positioned by a length. The gradient line is not
	// known at parse time, so finalizeGradientStops turns pos into a fraction.
	isLen bool
}

type linearGradientSpec struct {
	angleDeg  float64
	stops     []gradientStop
	repeating bool
}

type radialGradientSpec struct {
	cx, cy float64
	// circle is the circle shape (an ellipse otherwise). radiusLen is an
	// explicit circle radius in points, 0 when absent. extent is the size
	// keyword; empty means farthest-corner.
	circle    bool
	radiusLen float64
	extent    string
	stops     []gradientStop
	repeating bool
}

type conicGradientSpec struct {
	fromDeg   float64 // 0 = pointing up; clockwise
	cx, cy    float64
	stops     []gradientStop
	repeating bool
}

func isGradientFunc(val string) bool {
	low := strings.ToLower(strings.TrimSpace(val))
	return strings.HasPrefix(low, "linear-gradient(") ||
		strings.HasPrefix(low, "repeating-linear-gradient(") ||
		strings.HasPrefix(low, "radial-gradient(") ||
		strings.HasPrefix(low, "repeating-radial-gradient(") ||
		strings.HasPrefix(low, "conic-gradient(") ||
		strings.HasPrefix(low, "repeating-conic-gradient(")
}

// gradientParses reports whether raw is one gradient function the engine can
// rasterize.
func gradientParses(raw string) bool {
	// The parsers slice off the closing parenthesis without checking it.
	if !strings.HasSuffix(strings.TrimSpace(raw), ")") {
		return false
	}

	if _, ok := parseLinearGradient(raw, [3]float64{}); ok {
		return true
	}

	if _, ok := parseRadialGradient(raw, [3]float64{}); ok {
		return true
	}

	_, ok := parseConicGradient(raw, [3]float64{})

	return ok
}

func isPureLinear1D(val string) (is1D bool, isVert bool) {
	if !strings.Contains(val, "to bottom") && !strings.Contains(val, "to top") &&
		!strings.Contains(val, "to right") && !strings.Contains(val, "to left") &&
		!strings.Contains(val, "0deg") && !strings.Contains(val, "180deg") &&
		!strings.Contains(val, "90deg") && !strings.Contains(val, "270deg") {
		return false, false
	}
	if lin, ok := parseLinearGradient(val, [3]float64{}); ok && !lin.repeating {
		if lin.angleDeg == 0 || lin.angleDeg == 180 {
			return true, true
		}
		if lin.angleDeg == 90 || lin.angleDeg == 270 {
			return true, false
		}
	}
	return false, false
}

func parseGradientStops(parts []string, current [3]float64) []gradientStop {
	var rawStops []gradientStop
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		// Keep "rgba(1, 2, 3, 0.5)" as one token.
		tokens := splitTopLevelFields(part)
		if len(tokens) == 0 {
			continue
		}

		// Look for color in tokens. A color may carry two positions
		// ("#fff 0 14px"), which makes two stops of the same color.
		var (
			colR, colG, colB = current[0], current[1], current[2]
			colA             = 1.0
			colorFound       = false
			positions        []gradientStop
		)

		for i := 0; i < len(tokens); i++ {
			tok := tokens[i]
			// Try color
			if r, g, b, a, ok := css.ParseColor(tok); ok {
				colR = float64(r) / 255.0
				colG = float64(g) / 255.0
				colB = float64(b) / 255.0
				colA = a
				colorFound = true
				continue
			}
			if isCurrentColor(tok) {
				colR, colG, colB = current[0], current[1], current[2]
				colA = 1.0
				colorFound = true
				continue
			}

			// Try percentage or length
			if strings.HasSuffix(tok, "%") {
				if v, err := strconv.ParseFloat(strings.TrimSuffix(tok, "%"), 64); err == nil {
					positions = append(positions, gradientStop{pos: v / 100.0, hasPos: true})
				}
				continue
			}
			if v, ok := plainLength(tok, 12, 0); ok {
				positions = append(positions, gradientStop{pos: v, hasPos: true, isLen: true}) // points
				continue
			}
		}

		if len(positions) > 2 {
			positions = positions[:2]
		}

		if len(positions) == 0 {
			if colorFound {
				rawStops = append(rawStops, gradientStop{r: colR, g: colG, b: colB, a: colA})
			}

			continue
		}

		for _, at := range positions {
			at.r, at.g, at.b, at.a = colR, colG, colB, colA
			rawStops = append(rawStops, at)
		}
	}

	if len(rawStops) == 0 {
		return nil
	}
	if len(rawStops) == 1 {
		rawStops = append(rawStops, rawStops[0])
		rawStops[0].pos = 0
		rawStops[0].hasPos = true
		rawStops[1].pos = 1
		rawStops[1].hasPos = true
		return rawStops
	}

	return rawStops
}

// finalizeGradientStops resolves stop positions once the gradient line (or
// radius) length in points is known: length stops become fractions, the first
// and last stop default to 0 and 1, a stop that sits before an earlier one is
// raised to it (a hard edge), and unpositioned stops are spread evenly. The
// input is not changed.
func finalizeGradientStops(raw []gradientStop, lineLen float64) []gradientStop {
	stops := make([]gradientStop, len(raw))
	copy(stops, raw)

	for i := range stops {
		if stops[i].isLen {
			if lineLen > 0 {
				stops[i].pos /= lineLen
			}

			stops[i].isLen = false
		}
	}

	n := len(stops)
	if n == 0 {
		return stops
	}

	if !stops[0].hasPos {
		stops[0].pos, stops[0].hasPos = 0, true
	}

	if !stops[n-1].hasPos {
		stops[n-1].pos, stops[n-1].hasPos = 1, true
	}

	// Positions never decrease along the line.
	highest := stops[0].pos
	for i := 1; i < n; i++ {
		if !stops[i].hasPos {
			continue
		}

		if stops[i].pos < highest {
			stops[i].pos = highest
		}

		highest = stops[i].pos
	}

	lastPosIdx := 0
	for i := 1; i < n; i++ {
		if !stops[i].hasPos {
			continue
		}

		if i > lastPosIdx+1 {
			startPos := stops[lastPosIdx].pos
			endPos := stops[i].pos
			count := float64(i - lastPosIdx)

			for j := lastPosIdx + 1; j < i; j++ {
				stops[j].pos = startPos + float64(j-lastPosIdx)/count*(endPos-startPos)
				stops[j].hasPos = true
			}
		}

		lastPosIdx = i
	}

	return stops
}

func parseLinearGradient(raw string, current [3]float64) (*linearGradientSpec, bool) {
	raw = strings.TrimSpace(raw)
	low := strings.ToLower(raw)
	repeating := false
	var args string
	if strings.HasPrefix(low, "repeating-linear-gradient(") {
		repeating = true
		args = raw[len("repeating-linear-gradient(") : len(raw)-1]
	} else if strings.HasPrefix(low, "linear-gradient(") {
		args = raw[len("linear-gradient(") : len(raw)-1]
	} else {
		return nil, false
	}

	parts := splitFunctionArgs(args)
	if len(parts) == 0 {
		return nil, false
	}

	angle := 180.0 // default to bottom
	firstPart := strings.TrimSpace(parts[0])
	firstLow := strings.ToLower(firstPart)
	isDirection := false

	if strings.HasPrefix(firstLow, "to ") {
		isDirection = true
		dir := strings.TrimSpace(firstLow[3:])
		switch dir {
		case "top":
			angle = 0
		case "right":
			angle = 90
		case "bottom":
			angle = 180
		case "left":
			angle = 270
		case "top right", "right top":
			angle = 45
		case "bottom right", "right bottom":
			angle = 135
		case "bottom left", "left bottom":
			angle = 225
		case "top left", "left top":
			angle = 315
		}
	} else if deg, ok := parseAngleDeg(firstPart); ok {
		angle = deg
		isDirection = true
	}

	stopParts := parts
	if isDirection {
		stopParts = parts[1:]
	}

	stops := parseGradientStops(stopParts, current)
	if len(stops) < 2 {
		return nil, false
	}

	return &linearGradientSpec{
		angleDeg:  angle,
		stops:     stops,
		repeating: repeating,
	}, true
}

func parseRadialGradient(raw string, current [3]float64) (*radialGradientSpec, bool) {
	raw = strings.TrimSpace(raw)
	low := strings.ToLower(raw)
	repeating := false
	var args string
	if strings.HasPrefix(low, "repeating-radial-gradient(") {
		repeating = true
		args = raw[len("repeating-radial-gradient(") : len(raw)-1]
	} else if strings.HasPrefix(low, "radial-gradient(") {
		args = raw[len("radial-gradient(") : len(raw)-1]
	} else {
		return nil, false
	}

	parts := splitFunctionArgs(args)
	if len(parts) == 0 {
		return nil, false
	}

	cx, cy := 0.5, 0.5
	stopParts := parts

	var (
		circle    bool
		radiusLen float64
		extent    string
	)

	firstPart := strings.TrimSpace(parts[0])
	firstLow := strings.ToLower(firstPart)
	if radialPreludeShape(firstLow) {
		stopParts = parts[1:]
		circle, radiusLen, extent = parseRadialShape(firstLow)
		if atIdx := strings.Index(firstLow, "at "); atIdx >= 0 {
			posStr := strings.TrimSpace(firstLow[atIdx+3:])
			posParts := strings.Fields(posStr)
			if len(posParts) >= 1 {
				cx = parseGradientPosComponent(posParts[0])
			}
			if len(posParts) >= 2 {
				cy = parseGradientPosComponent(posParts[1])
			}
		}
	}

	stops := parseGradientStops(stopParts, current)
	if len(stops) < 2 {
		return nil, false
	}

	return &radialGradientSpec{
		cx: cx, cy: cy, circle: circle, radiusLen: radiusLen, extent: extent,
		stops: stops, repeating: repeating,
	}, true
}

var radialExtentKeywords = []string{"closest-side", "farthest-side", "closest-corner", "farthest-corner"}

// radialPreludeShape reports whether the first radial-gradient argument is the
// shape/size/position prelude rather than a color stop.
func radialPreludeShape(low string) bool {
	if strings.Contains(low, "circle") || strings.Contains(low, "ellipse") || strings.Contains(low, "at ") {
		return true
	}

	for _, keyword := range radialExtentKeywords {
		if strings.Contains(low, keyword) {
			return true
		}
	}

	return false
}

// parseRadialShape reads the shape, size keyword and circle radius of a
// radial-gradient prelude (the text before any "at <position>").
func parseRadialShape(low string) (bool, float64, string) {
	if idx := strings.Index(low, "at "); idx >= 0 {
		low = low[:idx]
	}

	var (
		circle    bool
		radiusLen float64
		extent    string
	)

	for _, tok := range strings.Fields(low) {
		switch tok {
		case "circle":
			circle = true
		case "ellipse":
			circle = false
		default:
			for _, keyword := range radialExtentKeywords {
				if tok == keyword {
					extent = keyword
				}
			}

			if v, ok := plainLength(tok, 12, 0); ok && v > 0 {
				radiusLen = v
				circle = true
			}
		}
	}

	return circle, radiusLen, extent
}

func parseConicGradient(raw string, current [3]float64) (*conicGradientSpec, bool) {
	raw = strings.TrimSpace(raw)
	low := strings.ToLower(raw)
	repeating := false
	var args string

	if strings.HasPrefix(low, "repeating-conic-gradient(") {
		repeating = true
		args = raw[len("repeating-conic-gradient(") : len(raw)-1]
	} else if strings.HasPrefix(low, "conic-gradient(") {
		args = raw[len("conic-gradient(") : len(raw)-1]
	} else {
		return nil, false
	}

	parts := splitFunctionArgs(args)
	if len(parts) == 0 {
		return nil, false
	}

	fromDeg := 0.0
	cx, cy := 0.5, 0.5
	stopParts := parts

	firstPart := strings.TrimSpace(parts[0])
	firstLow := strings.ToLower(firstPart)

	if strings.HasPrefix(firstLow, "from ") || strings.HasPrefix(firstLow, "at ") {
		stopParts = parts[1:]
		prelude := firstLow

		if strings.HasPrefix(prelude, "from ") {
			anglePart := strings.TrimSpace(prelude[len("from "):])
			if atIdx := strings.Index(anglePart, " at "); atIdx >= 0 {
				if deg, ok := parseAngleDeg(strings.TrimSpace(anglePart[:atIdx])); ok {
					fromDeg = deg
				}
				prelude = "at " + strings.TrimSpace(anglePart[atIdx+4:])
			} else {
				if deg, ok := parseAngleDeg(anglePart); ok {
					fromDeg = deg
				}
				prelude = ""
			}
		}

		if strings.HasPrefix(prelude, "at ") {
			posParts := strings.Fields(strings.TrimSpace(prelude[len("at "):]))
			if len(posParts) >= 1 {
				cx = parseGradientPosComponent(posParts[0])
			}
			if len(posParts) >= 2 {
				cy = parseGradientPosComponent(posParts[1])
			}
		}
	}

	stops := parseGradientStops(stopParts, current)
	if len(stops) < 2 {
		return nil, false
	}

	return &conicGradientSpec{
		fromDeg: fromDeg, cx: cx, cy: cy,
		stops: stops, repeating: repeating,
	}, true
}

func parseGradientPosComponent(tok string) float64 {
	switch tok {
	case "left", "top":
		return 0
	case "center":
		return 0.5
	case "right", "bottom":
		return 1.0
	}

	if strings.HasSuffix(tok, "%") {
		if v, err := strconv.ParseFloat(strings.TrimSuffix(tok, "%"), 64); err == nil {
			return v / 100.0
		}
	}
	return 0.5
}

func splitFunctionArgs(args string) []string {
	return splitParenArgs(args)
}

// lerpStopPremultiplied blends two stops with premultiplied alpha, as CSS
// requires, so a fade to transparent keeps the color of the opaque stop.
func lerpStopPremultiplied(from, to gradientStop, f float64) (r, g, b, a float64) {
	a = from.a + f*(to.a-from.a)
	if a <= 0 {
		return from.r + f*(to.r-from.r), from.g + f*(to.g-from.g), from.b + f*(to.b-from.b), 0
	}

	pre := func(c0, c1 float64) float64 {
		return (c0*from.a + f*(c1*to.a-c0*from.a)) / a
	}

	return pre(from.r, to.r), pre(from.g, to.g), pre(from.b, to.b), a
}

func sampleStops(stops []gradientStop, t float64) (r, g, b, a float64) {
	if len(stops) == 0 {
		return 0, 0, 0, 0
	}
	if t <= stops[0].pos {
		return stops[0].r, stops[0].g, stops[0].b, stops[0].a
	}
	n := len(stops)
	if t >= stops[n-1].pos {
		return stops[n-1].r, stops[n-1].g, stops[n-1].b, stops[n-1].a
	}

	for i := 0; i < n-1; i++ {
		if t >= stops[i].pos && t <= stops[i+1].pos {
			span := stops[i+1].pos - stops[i].pos
			if span <= 0 {
				return stops[i+1].r, stops[i+1].g, stops[i+1].b, stops[i+1].a
			}
			f := (t - stops[i].pos) / span

			return lerpStopPremultiplied(stops[i], stops[i+1], f)
		}
	}

	return stops[n-1].r, stops[n-1].g, stops[n-1].b, stops[n-1].a
}

// srgbChannelToLinear converts one gamma-encoded sRGB channel (0..1) to
// linear light with the IEC 61966-2-1 transfer function.
func srgbChannelToLinear(c float64) float64 {
	c = clamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}

	return math.Pow((c+0.055)/1.055, 2.4)
}

// linearChannelToSRGB converts one linear-light channel (0..1) back to
// gamma-encoded sRGB.
func linearChannelToSRGB(c float64) float64 {
	c = clamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}

	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

// gradientUsesLinearLight reports whether an interpolation selector means the
// linear-light working space. Only the linearRGB spellings qualify; srgb,
// auto, empty, and anything unrecognized stay in gamma space so historic
// output is unchanged. Reference: Chrome 143.0.7499.40.
func gradientUsesLinearLight(interp string) bool {
	normalized := strings.ToLower(strings.TrimSpace(interp))
	normalized = strings.ReplaceAll(normalized, "-", "")
	normalized = strings.ReplaceAll(normalized, " ", "")

	return normalized == "linearrgb"
}

// sampleStopsWithInterp samples gradient stops at t. When linear is false the
// stops interpolate in sRGB gamma directly (the historic path). When true the
// stop colors convert to linear light, interpolate there, and encode back to
// sRGB; alpha interpolates directly in both spaces.
func sampleStopsWithInterp(stops []gradientStop, t float64, linear bool) (r, g, b, a float64) {
	if !linear {
		return sampleStops(stops, t)
	}
	if len(stops) == 0 {
		return 0, 0, 0, 0
	}
	if t <= stops[0].pos {
		return stops[0].r, stops[0].g, stops[0].b, stops[0].a
	}
	n := len(stops)
	if t >= stops[n-1].pos {
		return stops[n-1].r, stops[n-1].g, stops[n-1].b, stops[n-1].a
	}

	for i := 0; i < n-1; i++ {
		if t >= stops[i].pos && t <= stops[i+1].pos {
			span := stops[i+1].pos - stops[i].pos
			if span <= 0 {
				return stops[i+1].r, stops[i+1].g, stops[i+1].b, stops[i+1].a
			}
			f := (t - stops[i].pos) / span
			lr0 := srgbChannelToLinear(stops[i].r)
			lg0 := srgbChannelToLinear(stops[i].g)
			lb0 := srgbChannelToLinear(stops[i].b)
			lr1 := srgbChannelToLinear(stops[i+1].r)
			lg1 := srgbChannelToLinear(stops[i+1].g)
			lb1 := srgbChannelToLinear(stops[i+1].b)
			return linearChannelToSRGB(lr0 + f*(lr1-lr0)),
				linearChannelToSRGB(lg0 + f*(lg1-lg0)),
				linearChannelToSRGB(lb0 + f*(lb1-lb0)),
				stops[i].a + f*(stops[i+1].a-stops[i].a)
		}
	}

	return stops[n-1].r, stops[n-1].g, stops[n-1].b, stops[n-1].a
}

type gradPNGPool struct {
	p sync.Pool
}

func (pool *gradPNGPool) Get() *png.EncoderBuffer {
	if v := pool.p.Get(); v != nil {
		if buf, ok := v.(*png.EncoderBuffer); ok {
			return buf
		}
	}

	return nil
}

func (pool *gradPNGPool) Put(b *png.EncoderBuffer) {
	pool.p.Put(b)
}

var (
	fastPNGEncoder = png.Encoder{
		CompressionLevel: png.BestSpeed,
		BufferPool:       &gradPNGPool{p: sync.Pool{New: nil}},
	}
	pooledPNGEncoder = png.Encoder{
		CompressionLevel: png.DefaultCompression,
		BufferPool:       &gradPNGPool{p: sync.Pool{New: nil}},
	}
)

type gradCacheKey struct {
	raw     string
	w, h    int
	r, g, b float64
	interp  string
}

type gradCacheVal struct {
	data []byte
	w, h int
	ok   bool
}

var (
	gradCacheMu    sync.RWMutex
	gradCache      = make(map[gradCacheKey]gradCacheVal, 256)
	gradCacheBytes int
)

const (
	// maxGradCacheEntries and maxGradCacheBytes bound the rasterized gradient
	// cache: 1024 entries of up to 512x512 PNGs would otherwise retain far
	// more memory than the entry count suggests.
	maxGradCacheEntries = 1024
	// maxGradPooledBuf is the largest encode buffer returned to gradBufPool.
	maxGradPooledBuf = 1 << 20
)

// gradCacheByteCap is the byte budget for retained gradient PNGs. It is a
// variable only so tests can lower it.
var gradCacheByteCap = 32 << 20

// finiteFloats reports that every value is neither NaN nor infinite. NaN
// compares false against everything, so it slips through range checks and
// poisons map keys (NaN != NaN inserts an unreachable duplicate each call).
func finiteFloats(values ...float64) bool {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}

	return true
}

func renderGradientPNG(raw string, width, height float64, current [3]float64) ([]byte, int, int, bool) {
	return renderGradientPNGWithInterp(raw, width, height, current, "srgb")
}

// renderGradientPNGWithInterp renders one CSS gradient to PNG bytes in the
// selected space: "linearrgb" samples stops in linear light with an sRGB
// round-trip, every other value samples in sRGB gamma. Reference: Chrome
// 143.0.7499.40.
func renderGradientPNGWithInterp(
	raw string, width, height float64, current [3]float64, interp string,
) ([]byte, int, int, bool) {
	if !finiteFloats(width, height, current[0], current[1], current[2]) || width <= 0 || height <= 0 {
		return nil, 0, 0, false
	}

	// The slack keeps the rounding of a sum from adding a row of pixels.
	const maxGradDim, slack = 512, 1e-6

	imgW := int(math.Ceil(width - slack))
	imgH := int(math.Ceil(height - slack))

	if imgW < 1 {
		imgW = 1
	}

	if imgH < 1 {
		imgH = 1
	}

	if imgW > maxGradDim {
		imgW = maxGradDim
	}

	if imgH > maxGradDim {
		imgH = maxGradDim
	}

	key := gradCacheKey{
		raw:    raw,
		w:      imgW,
		h:      imgH,
		r:      current[0],
		g:      current[1],
		b:      current[2],
		interp: interp,
	}

	gradCacheMu.RLock()
	cached, found := gradCache[key]
	gradCacheMu.RUnlock()
	if found {
		return cached.data, cached.w, cached.h, cached.ok
	}

	var data []byte
	var ok bool
	if lin, parsed := parseLinearGradient(raw, current); parsed {
		data, imgW, imgH, ok = rasterizeLinearGradient(lin, imgW, imgH, gradientUsesLinearLight(interp))
	} else if rad, parsed := parseRadialGradient(raw, current); parsed {
		data, imgW, imgH, ok = rasterizeRadialGradient(rad, imgW, imgH, gradientUsesLinearLight(interp))
	} else if con, parsed := parseConicGradient(raw, current); parsed {
		data, imgW, imgH, ok = rasterizeConicGradient(con, imgW, imgH, gradientUsesLinearLight(interp))
	}

	if ok && data != nil {
		gradCacheMu.Lock()
		if len(data) <= gradCacheByteCap/4 {
			if _, dup := gradCache[key]; !dup {
				if len(gradCache) >= maxGradCacheEntries || gradCacheBytes+len(data) > gradCacheByteCap {
					clear(gradCache)

					gradCacheBytes = 0
				}

				gradCache[key] = gradCacheVal{data: data, w: imgW, h: imgH, ok: ok}
				gradCacheBytes += len(data)
			}
		}
		gradCacheMu.Unlock()
	}

	return data, imgW, imgH, ok
}

const (
	halfPixel      = 0.5
	degToRadFactor = 180.0
	maxRGBFloat    = 255.0

	gradientSubSamples = 4
)

var gradBufPool = sync.Pool{
	New: func() any {
		return new(bytes.Buffer)
	},
}

func encodeGradPNG(img image.Image) []byte {
	buf, ok := gradBufPool.Get().(*bytes.Buffer)
	if !ok {
		buf = new(bytes.Buffer)
	}

	buf.Reset()

	defer func() {
		// An outsized buffer would pin its capacity in the pool forever.
		if buf.Cap() <= maxGradPooledBuf {
			gradBufPool.Put(buf)
		}
	}()

	if err := fastPNGEncoder.Encode(buf, img); err != nil {
		return nil
	}

	return append([]byte(nil), buf.Bytes()...)
}

func rasterizeLinearGradient(lin *linearGradientSpec, imgW, imgH int, linear bool) ([]byte, int, int, bool) {
	img := image.NewNRGBA(image.Rect(0, 0, imgW, imgH))
	rad := lin.angleDeg * math.Pi / degToRadFactor
	sinA := math.Sin(rad)
	cosA := math.Cos(rad)

	wF := float64(imgW)
	hF := float64(imgH)
	centerX := wF / 2.0
	centerY := hF / 2.0
	length := math.Abs(wF*sinA) + math.Abs(hF*cosA)

	if length <= 0 {
		length = 1
	}

	stops := finalizeGradientStops(lin.stops, length)
	firstPos := stops[0].pos
	lastPos := stops[len(stops)-1].pos
	period := lastPos - firstPos

	if period <= 0 {
		period = 1
	}

	// Each pixel averages gradientSubSamples samples across its footprint
	// along the gradient line, so a band thinner than one pixel (a 1px
	// hard-stop guide drawn at a fractional scale) still tints its row
	// instead of falling between sample points.
	footprint := (math.Abs(sinA) + math.Abs(cosA)) / length

	for y := range imgH {
		dy := (float64(y) + halfPixel) - centerY

		for x := range imgW {
			dx := (float64(x) + halfPixel) - centerX
			proj := dx*sinA - dy*cosA
			base := halfPixel + proj/length

			var sumR, sumG, sumB, sumA float64

			for k := range gradientSubSamples {
				t := base + ((float64(k)+halfPixel)/gradientSubSamples-halfPixel)*footprint

				if lin.repeating {
					t = math.Mod(t-firstPos, period)
					if t < 0 {
						t += period
					}

					t += firstPos
				}

				cr, cg, cb, ca := sampleStopsWithInterp(stops, t, linear)
				ca = clamp01(ca)
				sumR += clamp01(cr) * ca
				sumG += clamp01(cg) * ca
				sumB += clamp01(cb) * ca
				sumA += ca
			}

			var outR, outG, outB float64
			if sumA > 0 {
				outR, outG, outB = sumR/sumA, sumG/sumA, sumB/sumA
			}

			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(outR * maxRGBFloat)),
				G: uint8(math.Round(outG * maxRGBFloat)),
				B: uint8(math.Round(outB * maxRGBFloat)),
				A: uint8(math.Round(sumA / gradientSubSamples * maxRGBFloat)),
			})
		}
	}

	data := encodeGradPNG(img)
	if data == nil {
		return nil, 0, 0, false
	}

	return data, imgW, imgH, true
}

func rasterizeRadialGradient(rad *radialGradientSpec, imgW, imgH int, linear bool) ([]byte, int, int, bool) {
	img := image.NewNRGBA(image.Rect(0, 0, imgW, imgH))
	wF := float64(imgW)
	hF := float64(imgH)
	centerX := wF * rad.cx
	centerY := hF * rad.cy
	radiusX, radiusY := radialGradientRadii(rad, centerX, centerY, wF, hF)

	stops := finalizeGradientStops(rad.stops, radiusX)
	firstPos := stops[0].pos
	lastPos := stops[len(stops)-1].pos
	period := lastPos - firstPos

	if period <= 0 {
		period = 1
	}

	for y := range imgH {
		dy := ((float64(y) + halfPixel) - centerY) / radiusY

		for x := range imgW {
			dx := ((float64(x) + halfPixel) - centerX) / radiusX
			dist := math.Sqrt(dx*dx + dy*dy)
			t := dist

			if rad.repeating {
				t = math.Mod(t-firstPos, period)
				if t < 0 {
					t += period
				}

				t += firstPos
			}

			cr, cg, cb, ca := sampleStopsWithInterp(stops, t, linear)
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(clamp01(cr) * maxRGBFloat)),
				G: uint8(math.Round(clamp01(cg) * maxRGBFloat)),
				B: uint8(math.Round(clamp01(cb) * maxRGBFloat)),
				A: uint8(math.Round(clamp01(ca) * maxRGBFloat)),
			})
		}
	}

	data := encodeGradPNG(img)
	if data == nil {
		return nil, 0, 0, false
	}

	return data, imgW, imgH, true
}

// radialGradientRadii returns the horizontal and vertical radius in points of
// the ending shape, following CSS Images 3: an explicit circle radius, else the
// size keyword (farthest-corner by default) measured from the center to the
// box sides or corners. An ellipse corner size keeps the aspect ratio of the
// matching side distances.
func radialGradientRadii(rad *radialGradientSpec, centerX, centerY, wF, hF float64) (float64, float64) {
	const minRadius = 1e-6

	if rad.circle && rad.radiusLen > 0 {
		return rad.radiusLen, rad.radiusLen
	}

	nearX, farX := math.Min(centerX, wF-centerX), math.Max(centerX, wF-centerX)
	nearY, farY := math.Min(centerY, hF-centerY), math.Max(centerY, hF-centerY)

	var radiusX, radiusY float64

	switch rad.extent {
	case "closest-side":
		radiusX, radiusY = nearX, nearY
		if rad.circle {
			radiusX = math.Min(nearX, nearY)
			radiusY = radiusX
		}
	case "farthest-side":
		radiusX, radiusY = farX, farY
		if rad.circle {
			radiusX = math.Max(farX, farY)
			radiusY = radiusX
		}
	case "closest-corner":
		radiusX, radiusY = nearX*math.Sqrt2, nearY*math.Sqrt2
		if rad.circle {
			radiusX = math.Hypot(nearX, nearY)
			radiusY = radiusX
		}
	default: // farthest-corner
		radiusX, radiusY = farX*math.Sqrt2, farY*math.Sqrt2
		if rad.circle {
			radiusX = math.Hypot(farX, farY)
			radiusY = radiusX
		}
	}

	return math.Max(radiusX, minRadius), math.Max(radiusY, minRadius)
}

func rasterizeConicGradient(con *conicGradientSpec, imgW, imgH int, linear bool) ([]byte, int, int, bool) {
	img := image.NewNRGBA(image.Rect(0, 0, imgW, imgH))
	wF := float64(imgW)
	hF := float64(imgH)
	centerX := wF * con.cx
	centerY := hF * con.cy

	stops := finalizeGradientStops(con.stops, 1)
	firstPos := stops[0].pos
	lastPos := stops[len(stops)-1].pos
	period := lastPos - firstPos

	if period <= 0 {
		period = 1
	}

	for y := range imgH {
		dy := (float64(y) + halfPixel) - centerY

		for x := range imgW {
			dx := (float64(x) + halfPixel) - centerX
			angleDeg := math.Atan2(dx, -dy) * degToRadFactor / math.Pi
			t := (angleDeg - con.fromDeg) / fullTurnDegrees
			t = math.Mod(t, 1)

			if t < 0 {
				t++
			}

			if con.repeating {
				t = math.Mod(t-firstPos, period)
				if t < 0 {
					t += period
				}

				t += firstPos
			}

			cr, cg, cb, ca := sampleStopsWithInterp(stops, t, linear)
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(clamp01(cr) * maxRGBFloat)),
				G: uint8(math.Round(clamp01(cg) * maxRGBFloat)),
				B: uint8(math.Round(clamp01(cb) * maxRGBFloat)),
				A: uint8(math.Round(clamp01(ca) * maxRGBFloat)),
			})
		}
	}

	data := encodeGradPNG(img)
	if data == nil {
		return nil, 0, 0, false
	}

	return data, imgW, imgH, true
}
