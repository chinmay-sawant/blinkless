package layout

import (
	"math"
	"strconv"
	"strings"
)

// Property names of the speech group (CSS Speech Module Level 1). The engine
// parses, normalizes, expands shorthands (cue, pause, rest), resolves
// inheritance, and exports computed text on Box.Declared for hosts.
const (
	declPropCue           = "cue"
	declPropCueBefore     = "cue-before"
	declPropCueAfter      = "cue-after"
	declPropPause         = "pause"
	declPropPauseBefore   = "pause-before"
	declPropPauseAfter    = "pause-after"
	declPropRest          = "rest"
	declPropRestBefore    = "rest-before"
	declPropRestAfter     = "rest-after"
	declPropSpeak         = "speak"
	declPropSpeakAs       = "speak-as"
	declPropVoiceBalance  = "voice-balance"
	declPropVoiceDuration = "voice-duration"
	declPropVoiceFamily   = "voice-family"
	declPropVoicePitch    = "voice-pitch"
	declPropVoiceRange    = "voice-range"
	declPropVoiceRate     = "voice-rate"
	declPropVoiceStress   = "voice-stress"
	declPropVoiceVolume   = "voice-volume"
)

// declaredGroupSpeech names the speech declared group.
const declaredGroupSpeech = "speech"

// declaredSpeechNames lists all 19 stored speech properties.
func declaredSpeechNames() []string {
	return []string{
		declPropCue, declPropCueBefore, declPropCueAfter,
		declPropPause, declPropPauseBefore, declPropPauseAfter,
		declPropRest, declPropRestBefore, declPropRestAfter,
		declPropSpeak, declPropSpeakAs,
		declPropVoiceBalance, declPropVoiceDuration, declPropVoiceFamily,
		declPropVoicePitch, declPropVoiceRange, declPropVoiceRate,
		declPropVoiceStress, declPropVoiceVolume,
	}
}

// declaredSpeechInheritedNames lists the 9 inherited speech properties.
// voice-duration and cue*/pause*/rest* do not inherit per CSS Speech Level 1.
func declaredSpeechInheritedNames() []string {
	return []string{
		declPropSpeak, declPropSpeakAs,
		declPropVoiceBalance, declPropVoiceFamily,
		declPropVoicePitch, declPropVoiceRange, declPropVoiceRate,
		declPropVoiceStress, declPropVoiceVolume,
	}
}

// declaredSpeechInherits reports whether a speech property inherits by default.
func declaredSpeechInherits(prop string) bool {
	switch prop {
	case declPropSpeak, declPropSpeakAs,
		declPropVoiceBalance, declPropVoiceFamily,
		declPropVoicePitch, declPropVoiceRange, declPropVoiceRate,
		declPropVoiceStress, declPropVoiceVolume:
		return true
	}

	return false
}

// declaredSpeechProp reports whether prop belongs to the speech group.
func declaredSpeechProp(prop string) bool {
	switch prop {
	case declPropCue, declPropCueBefore, declPropCueAfter,
		declPropPause, declPropPauseBefore, declPropPauseAfter,
		declPropRest, declPropRestBefore, declPropRestAfter,
		declPropSpeak, declPropSpeakAs,
		declPropVoiceBalance, declPropVoiceDuration, declPropVoiceFamily,
		declPropVoicePitch, declPropVoiceRange, declPropVoiceRate,
		declPropVoiceStress, declPropVoiceVolume:
		return true
	}

	return false
}

// declaredSpeechField returns the stored field of a speech property, or nil.
func declaredSpeechField(store *declaredStyle, prop string) *string {
	if field := declaredSpeechField1(store, prop); field != nil {
		return field
	}

	return declaredSpeechField2(store, prop)
}

func declaredSpeechField1(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropCue:
		return &store.Cue
	case declPropCueBefore:
		return &store.CueBefore
	case declPropCueAfter:
		return &store.CueAfter
	case declPropPause:
		return &store.Pause
	case declPropPauseBefore:
		return &store.PauseBefore
	case declPropPauseAfter:
		return &store.PauseAfter
	case declPropRest:
		return &store.Rest
	case declPropRestBefore:
		return &store.RestBefore
	case declPropRestAfter:
		return &store.RestAfter
	}

	return nil
}

func declaredSpeechField2(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropSpeak:
		return &store.Speak
	case declPropSpeakAs:
		return &store.SpeakAs
	case declPropVoiceBalance:
		return &store.VoiceBalance
	case declPropVoiceDuration:
		return &store.VoiceDuration
	case declPropVoiceFamily:
		return &store.VoiceFamily
	case declPropVoicePitch:
		return &store.VoicePitch
	case declPropVoiceRange:
		return &store.VoiceRange
	case declPropVoiceRate:
		return &store.VoiceRate
	case declPropVoiceStress:
		return &store.VoiceStress
	case declPropVoiceVolume:
		return &store.VoiceVolume
	}

	return nil
}

// normalizeSpeechDeclared validates and normalizes one CSS Speech property.
func normalizeSpeechDeclared(prop, value string) (string, bool) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "", false
	}

	switch prop {
	case declPropCue:
		b, a, ok := splitCuePair(text)
		if !ok {
			return "", false
		}

		if b == a {
			return b, true
		}

		return b + " " + a, true
	case declPropCueBefore, declPropCueAfter:
		return normalizeCueLonghand(text)
	case declPropPause, declPropRest:
		b, a, ok := splitPauseRestPair(text)
		if !ok {
			return "", false
		}

		if b == a {
			return b, true
		}

		return b + " " + a, true
	case declPropPauseBefore, declPropPauseAfter, declPropRestBefore, declPropRestAfter:
		return normalizePauseRestLonghand(text)
	case declPropSpeak:
		return navOneKeyword(text, []string{"auto", "never", "always"})
	case declPropSpeakAs:
		return normalizeSpeakAs(text)
	case declPropVoiceBalance:
		return normalizeVoiceBalance(text)
	case declPropVoiceDuration:
		return normalizeVoiceDuration(text)
	case declPropVoiceFamily:
		return normalizeVoiceFamily(text)
	case declPropVoicePitch, declPropVoiceRange:
		return normalizeVoicePitchOrRange(text)
	case declPropVoiceRate:
		return normalizeVoiceRate(text)
	case declPropVoiceStress:
		return navOneKeyword(text, []string{"normal", "strong", "moderate", "none", "reduced"})
	case declPropVoiceVolume:
		return normalizeVoiceVolume(text)
	}

	return "", false
}

// applySpeechShorthand expands cue, pause, and rest shorthands onto their
// -before and -after longhands in addition to the shorthand field itself.
func applySpeechShorthand(style *ResolvedStyle, prop, value string, parent *ResolvedStyle, hasParent bool) {
	var beforeProp, afterProp string

	switch prop {
	case declPropCue:
		beforeProp, afterProp = declPropCueBefore, declPropCueAfter
	case declPropPause:
		beforeProp, afterProp = declPropPauseBefore, declPropPauseAfter
	case declPropRest:
		beforeProp, afterProp = declPropRestBefore, declPropRestAfter
	default:
		return
	}

	keyword := strings.ToLower(strings.TrimSpace(value))
	if cssWideKeyword(keyword) {
		applyDeclaredProps(style, beforeProp, keyword, parent, hasParent)
		applyDeclaredProps(style, afterProp, keyword, parent, hasParent)

		return
	}

	var b, a string
	var ok bool

	if prop == declPropCue {
		b, a, ok = splitCuePair(strings.TrimSpace(value))
	} else {
		b, a, ok = splitPauseRestPair(strings.TrimSpace(value))
	}

	if !ok {
		return
	}

	store := style.ensureDeclared()
	*declaredField(store, beforeProp) = b
	*declaredField(store, afterProp) = a
}

// parseSpeechDecibel parses a finite signed <decibel> token (e.g. -6dB, +3.5db)
// and normalizes the unit suffix to "dB".
func parseSpeechDecibel(token string) (string, bool) {
	lower := strings.ToLower(token)
	if !strings.HasSuffix(lower, "db") {
		return "", false
	}

	numStr := token[:len(token)-2]
	n, err := strconv.ParseFloat(numStr, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return "", false
	}

	return numStr + "dB", true
}

// parseSpeechTime parses a non-negative <time> in s or ms.
func parseSpeechTime(token string) (string, bool) {
	lower := strings.ToLower(token)

	var suffix string

	switch {
	case strings.HasSuffix(lower, "ms"):
		suffix = "ms"
	case strings.HasSuffix(lower, "s"):
		suffix = "s"
	default:
		return "", false
	}

	numStr := lower[:len(lower)-len(suffix)]
	n, err := strconv.ParseFloat(numStr, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return "", false
	}

	return lower, true
}

// parseSpeechFrequency parses a non-negative <frequency> in Hz or kHz.
func parseSpeechFrequency(token string) (string, bool) {
	lower := strings.ToLower(token)

	var suffix, norm string

	switch {
	case strings.HasSuffix(lower, "khz"):
		suffix, norm = "khz", "kHz"
	case strings.HasSuffix(lower, "hz"):
		suffix, norm = "hz", "Hz"
	default:
		return "", false
	}

	numStr := token[:len(token)-len(suffix)]
	n, err := strconv.ParseFloat(numStr, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return "", false
	}

	return numStr + norm, true
}

// parseSpeechSemitones parses a finite signed <semitones> token ending in st.
func parseSpeechSemitones(token string) (string, bool) {
	lower := strings.ToLower(token)
	if !strings.HasSuffix(lower, "st") {
		return "", false
	}

	numStr := lower[:len(lower)-2]
	n, err := strconv.ParseFloat(numStr, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return "", false
	}

	return lower, true
}

// parseSpeechPercent parses a finite <percentage>, optionally requiring >= 0.
func parseSpeechPercent(token string, nonNegative bool) (string, bool) {
	if !strings.HasSuffix(token, "%") {
		return "", false
	}

	numStr := token[:len(token)-1]
	n, err := strconv.ParseFloat(numStr, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return "", false
	}

	if nonNegative && n < 0 {
		return "", false
	}

	return token, true
}

// isSpeechURL reports whether token is a well-formed url(...) token.
func isSpeechURL(token string) bool {
	lower := strings.ToLower(token)
	if !strings.HasPrefix(lower, "url(") || !strings.HasSuffix(token, ")") {
		return false
	}

	return strings.TrimSpace(token[4:len(token)-1]) != ""
}

// normalizeCueLonghand accepts none or <url> [<decibel>].
func normalizeCueLonghand(text string) (string, bool) {
	toks := splitTop(text)
	if len(toks) == 0 || len(toks) > 2 {
		return "", false
	}

	if len(toks) == 1 && strings.EqualFold(toks[0], "none") {
		return "none", true
	}

	if !isSpeechURL(toks[0]) {
		return "", false
	}

	if len(toks) == 1 {
		return toks[0], true
	}

	db, ok := parseSpeechDecibel(toks[1])
	if !ok {
		return "", false
	}

	return toks[0] + " " + db, true
}

// splitCuePair parses 1 or 2 cue values; 1 value duplicates to before and after.
func splitCuePair(text string) (string, string, bool) {
	toks := splitTop(text)
	if len(toks) == 0 || len(toks) > 4 {
		return "", "", false
	}

	parseOne := func(start int) (string, int, bool) {
		if start >= len(toks) {
			return "", start, false
		}

		if strings.EqualFold(toks[start], "none") {
			return "none", start + 1, true
		}

		if !isSpeechURL(toks[start]) {
			return "", start, false
		}

		if start+1 < len(toks) {
			if db, ok := parseSpeechDecibel(toks[start+1]); ok {
				return toks[start] + " " + db, start + 2, true
			}
		}

		return toks[start], start + 1, true
	}

	before, next, ok := parseOne(0)
	if !ok {
		return "", "", false
	}

	if next == len(toks) {
		return before, before, true
	}

	after, end, ok := parseOne(next)
	if !ok || end != len(toks) {
		return "", "", false
	}

	return before, after, true
}

// normalizePauseRestLonghand accepts none | x-weak | weak | medium | strong | x-strong
// or non-negative <time>.
func normalizePauseRestLonghand(text string) (string, bool) {
	if strings.ContainsAny(text, " \t") {
		return "", false
	}

	if kw, ok := navOneKeyword(text, []string{"none", "x-weak", "weak", "medium", "strong", "x-strong"}); ok {
		return kw, true
	}

	return parseSpeechTime(text)
}

// splitPauseRestPair parses 1 or 2 pause/rest values; 1 duplicates to both.
func splitPauseRestPair(text string) (string, string, bool) {
	fields := strings.Fields(text)
	if len(fields) == 0 || len(fields) > 2 {
		return "", "", false
	}

	before, ok := normalizePauseRestLonghand(fields[0])
	if !ok {
		return "", "", false
	}

	if len(fields) == 1 {
		return before, before, true
	}

	after, ok := normalizePauseRestLonghand(fields[1])
	if !ok {
		return "", "", false
	}

	return before, after, true
}

// normalizeSpeakAs accepts normal, or 1..3 unique clauses from
// {spell-out, digits, literal-punctuation | no-punctuation}.
func normalizeSpeakAs(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 0 || len(fields) > 3 {
		return "", false
	}

	if len(fields) == 1 && fields[0] == "normal" {
		return "normal", true
	}

	var spell, digits bool
	var punct string

	for _, tok := range fields {
		switch {
		case tok == "spell-out" && !spell:
			spell = true
		case tok == "digits" && !digits:
			digits = true
		case (tok == "literal-punctuation" || tok == "no-punctuation") && punct == "":
			punct = tok
		default:
			return "", false
		}
	}

	out := make([]string, 0, 3)
	if spell {
		out = append(out, "spell-out")
	}

	if digits {
		out = append(out, "digits")
	}

	if punct != "" {
		out = append(out, punct)
	}

	return strings.Join(out, " "), len(out) > 0
}

// normalizeVoiceBalance accepts left | center | right | leftwards | rightwards
// or any finite <number>.
func normalizeVoiceBalance(text string) (string, bool) {
	if kw, ok := navOneKeyword(text, []string{"left", "center", "right", "leftwards", "rightwards"}); ok {
		return kw, true
	}

	n, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return "", false
	}

	return strconv.FormatFloat(n, 'g', -1, 64), true
}

// normalizeVoiceDuration accepts auto or non-negative <time>.
func normalizeVoiceDuration(text string) (string, bool) {
	if strings.EqualFold(text, "auto") {
		return "auto", true
	}

	return parseSpeechTime(text)
}

// normalizeVoiceFamily accepts preserve or a comma-separated list of voice
// names / generic-voice entries with no empty items.
func normalizeVoiceFamily(text string) (string, bool) {
	if strings.EqualFold(text, "preserve") {
		return "preserve", true
	}

	parts := splitCommaRespectParens(text)
	if len(parts) == 0 || strings.Count(text, ",") != len(parts)-1 {
		return "", false
	}

	out := make([]string, 0, len(parts))

	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" || strings.EqualFold(trimmed, "preserve") {
			return "", false
		}

		out = append(out, trimmed)
	}

	return strings.Join(out, ", "), true
}

// normalizeVoicePitchOrRange accepts <frequency> && absolute, or
// [x-low | low | medium | high | x-high] || [<frequency> | <semitones> | <percentage>].
func normalizeVoicePitchOrRange(text string) (string, bool) {
	fields := strings.Fields(text)
	if len(fields) == 0 || len(fields) > 2 {
		return "", false
	}

	// <frequency [0Hz,∞]> && absolute (either order).
	if len(fields) == 2 {
		if strings.EqualFold(fields[0], "absolute") {
			if freq, ok := parseSpeechFrequency(fields[1]); ok {
				return freq + " absolute", true
			}

			return "", false
		}

		if strings.EqualFold(fields[1], "absolute") {
			if freq, ok := parseSpeechFrequency(fields[0]); ok {
				return freq + " absolute", true
			}

			return "", false
		}
	}

	var kw, offset string

	for _, tok := range fields {
		if k, ok := navOneKeyword(tok, []string{"x-low", "low", "medium", "high", "x-high"}); ok {
			if kw != "" {
				return "", false
			}

			kw = k

			continue
		}

		if offset != "" {
			return "", false
		}

		switch {
		case func() bool {
			f, ok := parseSpeechFrequency(tok)
			if ok {
				offset = f
			}

			return ok
		}():
		case func() bool {
			st, ok := parseSpeechSemitones(tok)
			if ok {
				offset = st
			}

			return ok
		}():
		case func() bool {
			pct, ok := parseSpeechPercent(tok, false)
			if ok {
				offset = pct
			}

			return ok
		}():
		default:
			return "", false
		}
	}

	switch {
	case kw != "" && offset != "":
		return kw + " " + offset, true
	case kw != "":
		return kw, true
	case offset != "":
		return offset, true
	}

	return "", false
}

// normalizeVoiceRate accepts [normal | x-slow | slow | medium | fast | x-fast]
// || <percentage [0,∞]>.
func normalizeVoiceRate(text string) (string, bool) {
	fields := strings.Fields(text)
	if len(fields) == 0 || len(fields) > 2 {
		return "", false
	}

	var kw, pct string

	for _, tok := range fields {
		if k, ok := navOneKeyword(tok, []string{"normal", "x-slow", "slow", "medium", "fast", "x-fast"}); ok {
			if kw != "" {
				return "", false
			}

			kw = k

			continue
		}

		if pct != "" {
			return "", false
		}

		p, ok := parseSpeechPercent(tok, true)
		if !ok {
			return "", false
		}

		pct = p
	}

	switch {
	case kw != "" && pct != "":
		return kw + " " + pct, true
	case kw != "":
		return kw, true
	case pct != "":
		return pct, true
	}

	return "", false
}

// normalizeVoiceVolume accepts silent, or
// [x-soft | soft | medium | loud | x-loud] || <decibel>.
func normalizeVoiceVolume(text string) (string, bool) {
	fields := strings.Fields(text)
	if len(fields) == 0 || len(fields) > 2 {
		return "", false
	}

	if len(fields) == 1 && strings.EqualFold(fields[0], "silent") {
		return "silent", true
	}

	var kw, db string

	for _, tok := range fields {
		if k, ok := navOneKeyword(tok, []string{"x-soft", "soft", "medium", "loud", "x-loud"}); ok {
			if kw != "" {
				return "", false
			}

			kw = k

			continue
		}

		if db != "" {
			return "", false
		}

		d, ok := parseSpeechDecibel(tok)
		if !ok {
			return "", false
		}

		db = d
	}

	switch {
	case kw != "" && db != "":
		return kw + " " + db, true
	case kw != "":
		return kw, true
	case db != "":
		return db, true
	}

	return "", false
}
