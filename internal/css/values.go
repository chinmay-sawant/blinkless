package css

import (
	"math"
	"strconv"
	"strings"
)

// ParseInline parses a style="" attribute value into declarations.
func ParseInline(style string) []Declaration {
	return parseDeclarations(stripComments(style))
}

// parseDeclarations splits a declaration block on top-level ';' and parses
// each "prop: value" pair. Garbage pairs are skipped.
func parseDeclarations(block string) []Declaration {
	decls, _ := parseDeclarationsCapped(block, 0)

	return decls
}

// parseDeclarationsCapped parses declarations with an optional item cap
// (limit > 0). Returns ok=false when the block exceeds limit items.
func parseDeclarationsCapped(block string, limit int) ([]Declaration, bool) {
	if strings.TrimSpace(block) == "" {
		return nil, true
	}

	var (
		parts []string
		ok    bool
	)

	if limit > 0 {
		parts, ok = splitTopLevelCapped(block, ';', limit)
		if !ok {
			return nil, false
		}
	} else {
		parts = splitTopLevel(block, ';')
	}

	decls := make([]Declaration, 0, len(parts))

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		colon := strings.IndexByte(part, ':')
		if colon < 0 {
			continue
		}

		prop := strings.TrimSpace(part[:colon])
		// Custom property names are case-sensitive (CSS Custom Properties
		// Level 1); every other property name is ASCII case-insensitive.
		if !strings.HasPrefix(prop, "--") {
			prop = strings.ToLower(prop)
		}

		value := strings.TrimSpace(part[colon+1:])

		if prop == "" || value == "" {
			continue
		}

		important := isImportant(value)
		if important {
			value = stripImportant(value)
		}

		if !validPropName(prop) {
			continue
		}

		value = plainURLs(value)

		decls = append(decls, Declaration{Prop: prop, Value: value, Important: important})
	}

	return decls, true
}

func validPropName(page string) bool {
	if page == "" {
		return false
	}

	custom := strings.HasPrefix(page, "--")

	for i := range len(page) {
		c := page[i]
		if !(c == '-' || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) &&
			!(custom && c >= 'A' && c <= 'Z') {
			return false
		}
	}

	return true
}

// isImportant reports whether a declaration value carries !important
// (whitespace between ! and important is allowed).
func isImportant(val string) bool {
	val = strings.TrimSpace(val)

	const word = "important"

	if len(val) < len(word)+1 {
		return false
	}

	if !strings.EqualFold(val[len(val)-len(word):], word) {
		return false
	}

	rest := strings.TrimRight(val[:len(val)-len(word)], " \t")

	return strings.HasSuffix(rest, "!")
}

// stripImportant removes a trailing !important (any case, optional space)
// from a declaration value.
func stripImportant(val string) string {
	if !isImportant(val) {
		return val
	}

	val = strings.TrimRight(val, " \t")
	val = val[:len(val)-len("important")]
	val = strings.TrimRight(val, " \t")
	val = strings.TrimSuffix(val, "!")

	return strings.TrimSpace(val)
}

// ParseLength parses a CSS length: number + unit, where bare numbers are
// pixels. Units: px, pt, pc, in, cm, mm, em, rem, ex, ch, %, vw, vh.
func ParseLength(val string) (float64, string, bool) {
	val = strings.TrimSpace(val)
	if val == "" {
		return 0, "", false
	}

	idx := scanLengthNumber(val)
	if idx == 0 {
		return 0, "", false
	}

	num, err := parseFiniteFloat(val[:idx])
	if err != nil {
		return 0, "", false
	}

	unit := strings.ToLower(strings.TrimSpace(val[idx:]))
	if unit == "" {
		unit = "px"
	}

	if !isLengthUnit(unit) {
		return 0, "", false
	}

	return num, unit, true
}

// scanLengthNumber returns the index of the end of the numeric prefix of val
// (optional sign, digits and one '.', per CSS lengths).
func scanLengthNumber(val string) int {
	idx := 0
	if val[0] == '+' || val[0] == '-' {
		idx++
	}

	for idx < len(val) && (val[idx] >= '0' && val[idx] <= '9' || val[idx] == '.') {
		idx++
	}

	return idx
}

// isLengthUnit reports whether unit is one of the CSS units ParseLength
// accepts.
func isLengthUnit(unit string) bool {
	switch unit {
	case "px", "pt", "pc", "in", "cm", "mm", "em", "rem", "ex", "ch", "%", "vw", "vh":
		return true
	}

	return false
}

// parseFiniteFloat parses a plain decimal number such as "12", ".5", "-2" or
// "1e3". It rejects NaN, infinities, out-of-range values and the spellings
// strconv.ParseFloat also takes ("inf", "nan", hex floats, underscores).
func parseFiniteFloat(s string) (float64, error) {
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && c != '.' && c != '+' && c != '-' && c != 'e' && c != 'E' {
			return 0, strconv.ErrSyntax
		}
	}

	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, err
	}

	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, strconv.ErrRange
	}

	return f, nil
}

// ParseNumber parses a bare number, e.g. line-height or font-weight.
func ParseNumber(val string) (float64, bool) {
	val = strings.TrimSpace(val)
	if val == "" {
		return 0, false
	}

	f, err := parseFiniteFloat(val)
	if err != nil {
		return 0, false
	}

	return f, true
}

// maxColorVarDepth caps nested var() fallbacks while parsing a color.
// The bound is the same order as maxMathDepth: a deeper fallback is not a color.
const maxColorVarDepth = 64

// ParseColor parses #rgb, #rrggbb, #rrggbbaa, rgb()/rgba() with integer,
// float or percentage channels, hsl()/hsla(), the full CSS Color 4 named-color
// list, and the modern functions oklab(), oklch(), color-mix(in srgb, ...) and
// light-dark(). It returns RGB in 0..255 and alpha in 0..1; ok=false for
// anything unrecognized.
func ParseColor(val string) (int, int, int, float64, bool) {
	return parseColorDepth(val, 0)
}

// parseColorDepth is ParseColor with a var() fallback depth. depth counts
// fallbacks already entered. At maxColorVarDepth another var() is rejected.
func parseColorDepth(val string, depth int) (int, int, int, float64, bool) {
	val = strings.TrimSpace(val)
	if val == "" {
		return 0, 0, 0, 0, false
	}
	// CSS variables: var(--name, fallback). Resolve the fallback only (no custom props).
	// ponytail: ParseColor accepts bare var() without a prop map (API is color-
	// string only). Layout resolves custom props via ResolveCustomProps before
	// color parse; upgrade if ParseColor gains a props argument.
	if strings.HasPrefix(strings.ToLower(val), "var(") {
		if depth >= maxColorVarDepth {
			return 0, 0, 0, 0, false
		}

		if fb, okFB := cssVarFallback(val); okFB {
			return parseColorDepth(fb, depth+1)
		}

		return 0, 0, 0, 0, false
	}

	if val[0] == '#' {
		return parseHexColor(val[1:])
	}

	low := val

	for i := range len(val) {
		if val[i] >= 'A' && val[i] <= 'Z' {
			low = strings.ToLower(val)

			break
		}
	}

	if low == "transparent" {
		return 0, 0, 0, 0, true
	}

	if name, found := namedColorTable[low]; found {
		return name[0], name[1], name[2], 1, true
	}

	if strings.HasPrefix(low, "rgb") {
		return parseRGBAny(val, low)
	}

	if strings.HasPrefix(low, "hsl") {
		return parseHSLAny(val, low)
	}

	return parseModernColor(val, low)
}

// parseHexColor parses #rgb, #rgba, #rrggbb and #rrggbbaa forms (hex is the
// content after '#').
func parseHexColor(hex string) (int, int, int, float64, bool) {
	switch len(hex) {
	case hexRGBLen:
		if !isHex(hex) {
			return 0, 0, 0, 0, false
		}

		return hexNibble(hex[0]), hexNibble(hex[1]), hexNibble(hex[2]), 1, true
	case hexRGBALen:
		if !isHex(hex) {
			return 0, 0, 0, 0, false
		}

		return hexNibble(hex[0]), hexNibble(hex[1]), hexNibble(hex[2]), float64(hexNibble(hex[3])) / maxRGBChannel, true
	case hexRRGGBBLen:
		if !isHex(hex) {
			return 0, 0, 0, 0, false
		}

		return hexByte(hex[0:2]), hexByte(hex[2:4]), hexByte(hex[4:6]), 1, true
	case hexRRGGBBAALen:
		if !isHex(hex) {
			return 0, 0, 0, 0, false
		}

		return hexByte(hex[0:2]), hexByte(hex[2:4]), hexByte(hex[4:6]), float64(hexByte(hex[6:8])) / maxRGBChannel, true
	}

	return 0, 0, 0, 0, false
}

// parseRGBColor parses rgb()/rgba() with integer, float or percentage
// channels (low is the lower-cased original). The channel list is scanned in
// place between '(' and ')': no split slice, no per-channel allocation except
// the trimmed channel strings themselves.
func parseRGBColor(val, low string) (int, int, int, float64, bool) {
	open := strings.IndexByte(val, '(')
	closeIdx := strings.LastIndexByte(val, ')')

	if open < 0 || closeIdx < open {
		return 0, 0, 0, 0, false
	}

	channels := hexRGBLen
	if strings.HasPrefix(low, "rgba") {
		channels = rgbaChannelCount
	}

	var vals [rgbaChannelCount]float64

	alphaRaw := ""

	idx := open + 1
	for channel := range channels {
		start := idx

		for idx < closeIdx && val[idx] != ',' {
			idx++
		}

		if channel == rgbaChannelCount-1 {
			alphaRaw = val[start:idx]
		}

		chVal, ok := parseColorChannel(val[start:idx])
		if !ok {
			return 0, 0, 0, 0, false
		}

		vals[channel] = chVal
		idx++
	}

	// the scan must have consumed exactly the channel list: anything between
	// the last comma and ')' (including a trailing comma) is a mismatch
	if idx != closeIdx+1 {
		return 0, 0, 0, 0, false
	}

	red := clampByte(vals[0])
	green := clampByte(vals[1])
	blue := clampByte(vals[2])

	if channels != rgbaChannelCount {
		return red, green, blue, 1, true
	}

	alpha := vals[3]
	if strings.HasSuffix(strings.TrimSpace(alphaRaw), "%") {
		alpha /= maxRGBChannel
	}

	return red, green, blue, clampAlpha(alpha), true
}

// parseHSLColor parses hsl()/hsla() with hue in degrees (optional deg suffix),
// saturation and lightness as percentages, and optional alpha like rgba().
func parseHSLColor(val, low string) (int, int, int, float64, bool) {
	open := strings.IndexByte(val, '(')
	closeIdx := strings.LastIndexByte(val, ')')

	if open < 0 || closeIdx < open {
		return 0, 0, 0, 0, false
	}

	channels := hslChannelCount
	if strings.HasPrefix(low, "hsla") {
		channels = rgbaChannelCount
	}

	hue, sat, light, alpha, alphaRaw, parsed := parseHSLChannels(val, open+1, closeIdx, channels)
	if !parsed {
		return 0, 0, 0, 0, false
	}

	red, green, blue := hslToRGB(hue, sat, light)

	if channels != rgbaChannelCount {
		return red, green, blue, 1, true
	}

	if strings.HasSuffix(strings.TrimSpace(alphaRaw), "%") {
		alpha /= maxRGBChannel
	}

	return red, green, blue, clampAlpha(alpha), true
}

func parseHSLChannels(val string, idx, closeIdx, channels int) (float64, float64, float64, float64, string, bool) {
	var chans [rgbaChannelCount]float64

	alphaRaw := ""

	for channel := range channels {
		start := idx

		for idx < closeIdx && val[idx] != ',' {
			idx++
		}

		raw := val[start:idx]
		if channel == rgbaChannelCount-1 {
			alphaRaw = raw
		}

		chVal, parsed := parseOneHSLChannel(channel, raw)
		if !parsed {
			return 0, 0, 0, 0, "", false
		}

		chans[channel] = chVal
		idx++
	}

	if idx != closeIdx+1 {
		return 0, 0, 0, 0, "", false
	}

	return chans[0], chans[1], chans[hslChannelCount-1], chans[rgbaChannelCount-1], alphaRaw, true
}

func parseOneHSLChannel(channel int, raw string) (float64, bool) {
	switch channel {
	case 0:
		return parseHueChannel(raw)
	case 1, hslChannelCount - 1:
		return parsePercentUnit(raw)
	default:
		return parseColorChannel(raw)
	}
}

func parseHueChannel(chVal string) (float64, bool) {
	chVal = strings.TrimSpace(chVal)
	if strings.HasSuffix(strings.ToLower(chVal), "deg") {
		chVal = strings.TrimSpace(chVal[:len(chVal)-3])
	}

	if chVal == "" || strings.Contains(chVal, "%") {
		return 0, false
	}

	f, err := parseFiniteFloat(chVal)
	if err != nil {
		return 0, false
	}

	return f, true
}

func parsePercentUnit(chVal string) (float64, bool) {
	chVal = strings.TrimSpace(chVal)
	if !strings.HasSuffix(chVal, "%") {
		return 0, false
	}

	f, err := parseFiniteFloat(strings.TrimSuffix(chVal, "%"))
	if err != nil {
		return 0, false
	}

	return f, true
}

func hslToRGB(hue, sat, light float64) (int, int, int) {
	red, green, blue := hslToRGBFloat(hue, sat, light)

	return clampByte(red * maxRGBChannel),
		clampByte(green * maxRGBChannel),
		clampByte(blue * maxRGBChannel)
}

// hslToRGBFloat converts HSL to unclamped sRGB channels on a 0..1 scale.
// hslToRGB folds the result into bytes; the wide-gamut parser reuses this
// core for hue-wheel math without the fold.
func hslToRGBFloat(hue, sat, light float64) (float64, float64, float64) {
	hue = math.Mod(hue, hslCircleDeg)
	if hue < 0 {
		hue += hslCircleDeg
	}

	sat = clampUnit(sat / percentScale)
	light = clampUnit(light / percentScale)

	chroma := (1 - math.Abs(2*light-1)) * sat
	hSector := hue / hslSectorDeg
	xVal := chroma * (1 - math.Abs(math.Mod(hSector, hslEvenPeriod)-1))
	mVal := light - chroma/hslChromaHalf

	red, green, blue := hslSectorRGB(hSector, chroma, xVal)

	return red + mVal, green + mVal, blue + mVal
}

func hslSectorRGB(hSector, chroma, xVal float64) (float64, float64, float64) {
	switch {
	case hSector < 1:
		return chroma, xVal, 0
	case hSector < hslSectorYG:
		return xVal, chroma, 0
	case hSector < hslSectorGC:
		return 0, chroma, xVal
	case hSector < hslSectorCB:
		return 0, xVal, chroma
	case hSector < hslSectorBM:
		return xVal, 0, chroma
	default:
		return chroma, 0, xVal
	}
}

func clampUnit(fVal float64) float64 {
	if fVal < 0 {
		return 0
	}

	if fVal > 1 {
		return 1
	}

	return fVal
}

// parseColorChannel parses one rgb()/rgba() channel: a number with an
// optional trailing '%' scaling 0..100 onto 0..255.
func parseColorChannel(chVal string) (float64, bool) {
	chVal = strings.TrimSpace(chVal)
	if strings.HasSuffix(chVal, "%") {
		f, err := parseFiniteFloat(strings.TrimSuffix(chVal, "%"))
		if err != nil {
			return 0, false
		}

		return f * maxRGBChannel / percentScale, true
	}

	f, err := parseFiniteFloat(chVal)
	if err != nil {
		return 0, false
	}

	return f, true
}

// clampAlpha clamps an alpha value to 0..1.
func clampAlpha(alpha float64) float64 {
	if alpha > 1 {
		return 1
	}

	if alpha < 0 {
		return 0
	}

	return alpha
}

// cssVarFallback extracts the fallback from var(--name, fallback). Nested
// var() in the fallback is not expanded further here.
func cssVarFallback(v string) (string, bool) {
	_, fb, ok := parseVarFn(v)

	return fb, ok && fb != ""
}

// parseVarFn parses a top-level var(--name) or var(--name, fallback).
// ok is false when v is not a var() function.
func parseVarFn(val string) (string, string, bool) {
	val = strings.TrimSpace(val)
	if len(val) < 6 || !strings.EqualFold(val[:4], "var(") {
		return "", "", false
	}

	if matchingVarParen(val, varFunctionPrefixLen) != len(val)-1 {
		return "", "", false
	}

	inner := val[4:]
	if !strings.HasSuffix(inner, ")") {
		return "", "", false
	}

	inner = strings.TrimSpace(inner[:len(inner)-1])
	depth := 0

	for idx := range len(inner) {
		switch inner[idx] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				name := strings.TrimSpace(inner[:idx])
				fallback := strings.TrimSpace(inner[idx+1:])

				return name, fallback, name != ""
			}
		}
	}

	name := strings.TrimSpace(inner)

	return name, "", name != ""
}

// ResolveVar expands CSS var() references in v using lookup(--name).
// Unresolved var() uses the CSS fallback when present; otherwise the empty
// string (caller treats as invalid / keeps the prior cascaded value).
// Nested var() expands up to a small depth.
func ResolveVar(val2 string, lookup func(name string) (string, bool)) string {
	out, base := resolveVar(val2, lookup)

	return rebaseURLs(out, base)
}

// resolveVar is ResolveVar that also returns the base WithVarBase recorded.
func resolveVar(val2 string, lookup func(name string) (string, bool)) (string, string) {
	base := ""
	val2 = strings.TrimSpace(val2)
	for range 16 {
		if !strings.HasPrefix(strings.ToLower(val2), "var(") {
			if indexVarFunction(val2, 0) >= 0 {
				return ResolveVars(val2, lookup), base
			}

			return val2, base
		}

		name, fallback, ok := parseVarFn(val2)
		if !ok {
			if end := matchingVarParen(val2, varFunctionPrefixLen); end >= 0 && end < len(val2)-1 {
				return ResolveVars(val2, lookup), base
			}

			return val2, base
		}

		name, own, marked := strings.Cut(name, varBaseMark)
		if marked {
			base = own
		}

		if lookup != nil {
			if val, found := lookup(name); found && strings.TrimSpace(val) != "" {
				val2 = strings.TrimSpace(val)

				continue
			}
		}

		if fallback != "" {
			val2 = fallback

			continue
		}

		return "", base
	}

	return val2, base
}

// ResolveVars expands every var() function embedded in a CSS value. ResolveVar
// handles a value whose complete input is one var() function; declarations such
// as "1px solid var(--line)" need the same substitution while preserving their
// surrounding tokens.
func ResolveVars(value string, lookup func(name string) (string, bool)) string {
	out, _ := resolveVarsCapped(value, lookup)

	return out
}

// resolveVarsCapped is ResolveVars that also reports when the result passed
// maxResolvedValueLen. An over-long result is returned empty (invalid).
func resolveVarsCapped(value string, lookup func(name string) (string, bool)) (string, bool) {
	if !strings.Contains(strings.ToLower(value), "var(") {
		return value, false
	}

	var out strings.Builder

	start, urls := 0, 0
	for start < len(value) {
		idx := indexVarFunction(value, start)
		if idx < 0 {
			out.WriteString(value[start:])
			urls += len(URLRefs(value[start:]))

			break
		}

		out.WriteString(value[start:idx])

		end := matchingVarParen(value, idx+varFunctionPrefixLen)
		if end < 0 {
			out.WriteString(value[idx:])
			urls += len(URLRefs(value[idx:]))

			break
		}

		// url() takes its address literally, so var() cannot sit inside one.
		piece := ResolveVar(value[idx:end+1], lookup)
		if insideURL(value[:idx]) || !wholeValue(piece) {
			return "", false
		}

		urls += len(URLRefs(value[start:idx])) + len(URLRefs(piece))
		out.WriteString(piece)

		if out.Len() > maxResolvedValueLen {
			return "", true
		}

		start = end + 1
	}

	if out.Len() > maxResolvedValueLen {
		return "", true
	}

	// Browsers substitute tokens, so two pieces never join into a url().
	if len(URLRefs(out.String())) > urls {
		return "", false
	}

	return out.String(), false
}

const varFunctionPrefixLen = len("var")

func indexVarFunction(value string, start int) int {
	if start < 0 {
		start = 0
	}
	if start >= len(value) {
		return -1
	}

	// Case-insensitive scan for "var(" without allocating a lowered copy of
	// the remainder per call (values carry many var() refs).
	const varCallLen = len("var(")

	for idx := start; idx+varCallLen <= len(value); idx++ {
		if value[idx] == '"' || value[idx] == '\'' {
			idx = closingQuote(value, idx)

			continue
		}

		if value[idx] != 'v' && value[idx] != 'V' {
			continue
		}

		if hasFoldPrefix(value[idx:], "var(") {
			return idx
		}
	}

	return -1
}

func matchingVarParen(value string, open int) int {
	depth := 0

	for idx := open; idx < len(value); idx++ {
		switch value[idx] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return idx
			}
		}
	}

	return -1
}

// maxCustomPropDepth bounds var() chains between custom properties; a longer
// chain resolves to invalid (empty). maxCustomPropEvals bounds the total work
// one ResolveCustomProps call spends on depth-capped chains.
const (
	maxCustomPropDepth = 64
	maxCustomPropEvals = 1 << 16
	// maxResolvedValueLen bounds one var()-expanded value in bytes. Longer
	// results are invalid, so doubling chains cannot build huge strings.
	maxResolvedValueLen = 64 << 10
)

// ResolveCustomProps walks a custom-property graph: the inherited overlay
// plus declared --* values, with var() chains expanded once using a memo and
// a cycle stack (cycles resolve to invalid → empty). The single place
// custom-property policy lives.
func ResolveCustomProps(declared, inherited map[string]string) map[string]string {
	work := make(map[string]string, len(inherited)+len(declared))
	for k, v := range inherited {
		work[k] = v
	}

	for k, v := range declared {
		work[k] = v
	}

	memo := map[string]string{}
	budget := maxCustomPropEvals

	// eval resolves one custom property. tainted reports that the value was
	// cut short by the depth cap or the work budget: such a value is not
	// memoized, so every property's result depends only on its own chain
	// length and never on the map iteration order that reached it.
	var eval func(name string, stack map[string]bool) (string, bool)

	eval = func(name string, stack map[string]bool) (string, bool) {
		if v, ok := memo[name]; ok {
			return v, false
		}

		raw, ok := work[name]
		if !ok {
			return "", false
		}

		if !strings.Contains(strings.ToLower(raw), "var(") {
			memo[name] = raw

			return raw, false
		}

		if stack[name] {
			return "", false
		}

		if len(stack) >= maxCustomPropDepth || budget <= 0 {
			return "", true
		}

		budget--

		stack[name] = true
		tainted := false
		val, tooLong := resolveVarsCapped(raw, func(n string) (string, bool) {
			s, cut := eval(n, stack)
			tainted = tainted || cut
			_, exists := work[n]

			return s, exists && strings.TrimSpace(s) != ""
		})

		delete(stack, name)

		if tainted {
			return "", true
		}

		if tooLong {
			// Over-long is a property of the value, not of the walk order,
			// so the invalid result is safe to memoize.
			memo[name] = ""

			return "", false
		}

		memo[name] = val

		return val, false
	}

	for name := range work {
		if _, tainted := eval(name, map[string]bool{}); tainted {
			memo[name] = ""
		}
	}

	return memo
}

func isHex(s string) bool {
	for i := range len(s) {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}

	return true
}

func hexNibble(buf byte) int {
	v := hexVal(buf)

	return v*16 + v
}

func hexByte(s string) int {
	hi := hexVal(s[0])
	lo := hexVal(s[1])

	return hi*16 + lo
}

func hexVal(buf byte) int {
	switch {
	case buf >= '0' && buf <= '9':
		return int(buf - '0')
	case buf >= 'a' && buf <= 'f':
		return int(buf-'a') + hexLetterBase
	case buf >= 'A' && buf <= 'F':
		return int(buf-'A') + hexLetterBase
	}

	return 0
}

func clampByte(fVal float64) int {
	if !(fVal >= 0) { // also catches NaN
		return 0
	}

	if fVal > maxRGBChannel {
		return maxRGBChannel
	}

	return int(fVal + roundHalfUp)
}

// ParseFontFamily splits a font-family value on commas and trims quotes.
func ParseFontFamily(value string) []string {
	var out []string

	for {
		comma := strings.IndexByte(value, ',')

		part := value
		if comma >= 0 {
			part = value[:comma]
		}

		part = strings.TrimSpace(part)
		part = strings.Trim(part, "\"'")

		if part != "" {
			out = append(out, part)
		}

		if comma < 0 {
			break
		}

		value = value[comma+1:]
	}

	return out
}

// The full named-color table lives in color_names.go.
