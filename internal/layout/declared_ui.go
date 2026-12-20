package layout

import (
	"strconv"
	"strings"
)

// The seven user-interface properties the engine stores for the host:
// appearance, caret-color, cursor, pointer-events, resize, touch-action and
// user-select. A drawing list has no pointer, caret or form chrome, so the
// engine does not act on them. It checks the value against the grammar,
// normalizes it, and exports it on Box.Declared, where a host that does have a
// pointer (a window, a browser view) reads it. cursor, caret-color and
// pointer-events inherit; the other four do not.

// appearanceKeywords are the standard and legacy compat appearance values.
var appearanceKeywords = []string{
	"none", "auto", "base", "base-select",
	"button", "checkbox", "radio", "push-button", "square-button", "textfield", "textarea",
	"searchfield", "menulist", "menulist-button", "listbox", "slider-horizontal", "slider-vertical",
	"sliderthumb-horizontal", "sliderthumb-vertical", "progress-bar", "meter", "caret", "inner-spin-button",
	"media-slider", "media-volume-slider", "searchfield-cancel-button",
}

// pointerEventsKeywords keep the camel case the SVG grammar uses.
var pointerEventsKeywords = []string{
	"auto", "none", "visiblePainted", "visibleFill", "visibleStroke", "visible",
	"painted", "fill", "stroke", "all", "bounding-box",
}

var (
	resizeKeywords     = []string{"none", "both", "horizontal", "vertical", "block", "inline"}
	userSelectKeywords = []string{"auto", "text", "none", "contain", "all"}
	cursorKeywords     = []string{
		"auto", "default", "none", "context-menu", "help", "pointer", "progress", "wait", "cell", "crosshair",
		"text", "vertical-text", "alias", "copy", "move", "no-drop", "not-allowed", "grab", "grabbing",
		"all-scroll", "col-resize", "row-resize", "n-resize", "e-resize", "s-resize", "w-resize",
		"ne-resize", "nw-resize", "se-resize", "sw-resize", "ew-resize", "ns-resize", "nesw-resize",
		"nwse-resize", "zoom-in", "zoom-out",
	}
)

// normalizeUIDeclared checks and normalizes one user-interface property. The
// third result is false when prop is not one of the seven.
func normalizeUIDeclared(prop, text string) (string, bool, bool) {
	switch prop {
	case declPropAppearance:
		out, ok := uiKeyword(text, appearanceKeywords)

		return out, ok, true
	case declPropPointerEvents:
		out, ok := uiKeyword(text, pointerEventsKeywords)

		return out, ok, true
	case declPropResize:
		out, ok := uiKeyword(text, resizeKeywords)

		return out, ok, true
	case declPropUserSelect:
		out, ok := uiKeyword(text, userSelectKeywords)

		return out, ok, true
	case declPropCursor:
		out, ok := normalizeCursor(text)

		return out, ok, true
	case declPropCaretColor:
		out, ok := normalizeCaretColor(text)

		return out, ok, true
	case declPropTouchAction:
		out, ok := normalizeTouchAction(text)

		return out, ok, true
	}

	return "", false, false
}

// uiKeyword matches text against set ignoring case and returns the set's
// spelling, so pointer-events keeps its camel case.
func uiKeyword(text string, set []string) (string, bool) {
	for _, k := range set {
		if strings.EqualFold(text, k) {
			return k, true
		}
	}

	return "", false
}

// normalizeCursor accepts [ [ <url> | <image-set()> ] [ <x> <y> ]? , ]*
// <keyword>. Image entries keep their text; the keyword is lower case.
func normalizeCursor(text string) (string, bool) {
	list := splitTopLevelCommas(text)
	out := make([]string, 0, len(list))

	for i, entry := range list {
		entry = strings.TrimSpace(entry)

		if i == len(list)-1 {
			word, ok := uiKeyword(entry, cursorKeywords)
			if !ok {
				return "", false
			}

			out = append(out, word)

			break
		}

		img, ok := cursorImage(entry)
		if !ok {
			return "", false
		}

		out = append(out, img)
	}

	return strings.Join(out, ", "), true
}

// cursorImage accepts one image entry: url(...) or image-set(...), optionally
// followed by a hotspot of two numbers.
func cursorImage(entry string) (string, bool) {
	fields := navFields(entry)
	if len(fields) != 1 && len(fields) != 3 {
		return "", false
	}

	lower := strings.ToLower(fields[0])
	if !strings.HasSuffix(fields[0], ")") ||
		(!strings.HasPrefix(lower, "url(") && !strings.HasPrefix(lower, "image-set(")) {
		return "", false
	}

	for _, num := range fields[1:] {
		if _, err := strconv.ParseFloat(num, 64); err != nil {
			return "", false
		}
	}

	return strings.Join(fields, " "), true
}

// normalizeCaretColor accepts auto | <color> [ auto | <color> ]?.
func normalizeCaretColor(text string) (string, bool) {
	fields := navFields(text)
	if len(fields) == 0 || len(fields) > 2 {
		return "", false
	}

	out := make([]string, 0, len(fields))

	for _, field := range fields {
		switch {
		case strings.EqualFold(field, "auto"):
			out = append(out, "auto")
		case navColorValue(field):
			out = append(out, field)
		default:
			return "", false
		}
	}

	return strings.Join(out, " "), true
}

// normalizeTouchAction accepts auto | none | manipulation, or one horizontal
// pan, one vertical pan and pinch-zoom in any order. The result lists them in
// that fixed order.
func normalizeTouchAction(text string) (string, bool) {
	fields := navFields(text)
	if len(fields) == 0 {
		return "", false
	}

	if len(fields) == 1 {
		if word, ok := uiKeyword(fields[0], []string{"auto", "none", "manipulation"}); ok {
			return word, true
		}
	}

	var panX, panY, pinch string

	for _, field := range fields {
		word := strings.ToLower(field)

		switch word {
		case "pan-x", "pan-left", "pan-right":
			if panX != "" {
				return "", false
			}

			panX = word
		case "pan-y", "pan-up", "pan-down":
			if panY != "" {
				return "", false
			}

			panY = word
		case "pinch-zoom":
			if pinch != "" {
				return "", false
			}

			pinch = word
		default:
			return "", false
		}
	}

	out := make([]string, 0, 3)

	for _, word := range []string{panX, panY, pinch} {
		if word != "" {
			out = append(out, word)
		}
	}

	return strings.Join(out, " "), true
}

// appearanceNone reports whether the element computes appearance:none (or the
// -webkit- alias). The unprefixed property wins when both are set.
func (style ResolvedStyle) appearanceNone() bool {
	d := style.declared()
	if d.Appearance != "" {
		return d.Appearance == "none"
	}

	return d.WebkitAppearance == "none"
}
