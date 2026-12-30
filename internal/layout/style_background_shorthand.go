package layout

import (
	"slices"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// backgroundColorInitial is the initial value of background-color.
const backgroundColorInitial = "transparent"

// BackgroundShorthandLayer is one comma-separated layer of a background
// shorthand value, with the tokens the cascade expansion does not read
// today broken out per longhand. Empty fields mean the shorthand did not
// name that component.
type BackgroundShorthandLayer struct {
	Image      string
	Position   string
	Size       string
	Repeat     string
	Attachment string
	Origin     string
	Clip       string
	Blend      string
}

// BackgroundShorthand is a parsed background shorthand: its layers plus the
// color, which only the final layer may carry.
type BackgroundShorthand struct {
	Layers []BackgroundShorthandLayer
	Color  string
}

// BackgroundShorthandDecl is one longhand declaration in property/value
// form, ready for the cascade expansion in style_cascade.go to map onto
// its logicalPropDecl entries.
type BackgroundShorthandDecl struct {
	Prop string
	Val  string
}

// ParseBackgroundShorthand reads the background shorthand grammar: per
// layer an optional image, a position with an optional "/ size", repeat
// keywords, an attachment keyword, one or two box keywords (origin then
// clip; one box sets both), and a blend keyword, plus a color on the final
// layer. A token the grammar does not recognize, or a wide keyword,
// reports false so the caller keeps the raw declaration untouched. This
// parser is the deliverable for row 100.1.1: the cascade expansion in
// style_cascade.go (expandBackgroundDeclaration) still splits out only
// color and image, so no shorthand token beyond those reaches paint yet.
func ParseBackgroundShorthand(value string) (BackgroundShorthand, bool) {
	trimmed := strings.TrimSpace(value)

	if trimmed == "" || cssWideKeyword(strings.ToLower(trimmed)) {
		return BackgroundShorthand{Layers: nil, Color: ""}, false
	}

	layers := splitCommaLayers(trimmed)
	out := BackgroundShorthand{Layers: make([]BackgroundShorthandLayer, 0, len(layers)), Color: ""}

	for idx, raw := range layers {
		layer, color, ok := parseBackgroundShorthandLayer(raw)
		if !ok {
			return BackgroundShorthand{Layers: nil, Color: ""}, false
		}

		out.Layers = append(out.Layers, layer)

		if color != "" {
			if idx != len(layers)-1 {
				return BackgroundShorthand{Layers: nil, Color: ""}, false
			}

			out.Color = color
		}
	}

	if len(out.Layers) == 0 {
		return BackgroundShorthand{Layers: nil, Color: ""}, false
	}

	return out, true
}

// backgroundLayersAccepted reports whether value is a background shorthand that
// names neither a color nor an image, such as "0 0" or "no-repeat". It is valid
// and resets both.
func backgroundLayersAccepted(value string) bool {
	parsed, ok := ParseBackgroundShorthand(value)
	if !ok {
		return false
	}

	for _, layer := range parsed.Layers {
		for _, token := range strings.Fields(layer.Position + " " + layer.Size) {
			// ParseLength also reads a bare number, which only zero may be here.
			number, _, isLength := css.ParseLength(token)
			if isLength && number != 0 && strings.ContainsRune("0123456789.", rune(token[len(token)-1])) {
				return false
			}
		}
	}

	return true
}

// ExpandBackgroundShorthand turns a parsed background shorthand into the
// longhand declarations the painter reads. Components the shorthand names
// expand per layer (comma-joined, missing layers take the longhand
// initial). A component no layer names takes its longhand initial too: the
// shorthand resets every longhand it covers (CSS Backgrounds 3, section 3.10),
// so background: none clears an earlier background-color.
// background-blend-mode is not one of them and is emitted only when named.
func ExpandBackgroundShorthand(value string) ([]BackgroundShorthandDecl, bool) {
	parsed, ok := ParseBackgroundShorthand(value)
	if !ok {
		return nil, false
	}

	decls := make([]BackgroundShorthandDecl, 0, 8)

	color := parsed.Color
	if color == "" {
		color = backgroundColorInitial
	}

	decls = append(decls, BackgroundShorthandDecl{Prop: "background-color", Val: color})

	decls = appendBackgroundShorthandList(decls, parsed, "background-image", "none",
		func(layer BackgroundShorthandLayer) string { return layer.Image })
	decls = appendBackgroundShorthandList(decls, parsed, "background-position", "0% 0%",
		func(layer BackgroundShorthandLayer) string { return layer.Position })
	decls = appendBackgroundShorthandList(decls, parsed, "background-size", "auto",
		func(layer BackgroundShorthandLayer) string { return layer.Size })
	decls = appendBackgroundShorthandList(decls, parsed, "background-repeat", backgroundRepeatRepeat,
		func(layer BackgroundShorthandLayer) string { return layer.Repeat })
	decls = appendBackgroundShorthandList(decls, parsed, "background-attachment", overflowScroll,
		func(layer BackgroundShorthandLayer) string { return layer.Attachment })
	decls = appendBackgroundShorthandList(decls, parsed, "background-origin", "padding-box",
		func(layer BackgroundShorthandLayer) string { return layer.Origin })
	decls = appendBackgroundShorthandList(decls, parsed, "background-clip", "border-box",
		func(layer BackgroundShorthandLayer) string { return layer.Clip })

	if slices.ContainsFunc(parsed.Layers, func(layer BackgroundShorthandLayer) bool { return layer.Blend != "" }) {
		decls = appendBackgroundShorthandList(decls, parsed, "background-blend-mode", "normal",
			func(layer BackgroundShorthandLayer) string { return layer.Blend })
	}

	return decls, true
}

func appendBackgroundShorthandList(
	decls []BackgroundShorthandDecl, parsed BackgroundShorthand,
	prop, initial string, pick func(BackgroundShorthandLayer) string,
) []BackgroundShorthandDecl {
	anySet := false

	for _, layer := range parsed.Layers {
		if pick(layer) != "" {
			anySet = true

			break
		}
	}

	if !anySet {
		return append(decls, BackgroundShorthandDecl{Prop: prop, Val: initial})
	}

	parts := make([]string, 0, len(parsed.Layers))

	for _, layer := range parsed.Layers {
		value := pick(layer)
		if value == "" {
			value = initial
		}

		parts = append(parts, value)
	}

	return append(decls, BackgroundShorthandDecl{Prop: prop, Val: strings.Join(parts, ", ")})
}

//nolint:gocyclo // parseBackgroundShorthandLayer keeps its decision branches together
func parseBackgroundShorthandLayer(raw string) (BackgroundShorthandLayer, string, bool) {
	var layer BackgroundShorthandLayer

	var (
		color    string
		position []string
		size     []string
		repeat   []string
		boxes    []string
		inSize   bool
		sizeDone bool
	)
	tokens := expandBackgroundSlashTokens(splitBackgroundShorthandTokens(raw))

	for _, tok := range tokens {
		lower := strings.ToLower(tok)

		if tok == "/" {
			if inSize || len(position) == 0 {
				return layer, "", false
			}

			inSize = true

			continue
		}

		if inSize && !sizeDone {
			if len(size) == 0 && isBackgroundSizeToken(lower) ||
				len(size) == 1 && isBackgroundSizeToken(lower) && !isBackgroundSizeComplete(size[0]) {
				size = append(size, tok)

				if isBackgroundSizeComplete(tok) && len(size) == 1 {
					sizeDone = true
				}

				continue
			}

			inSize = false
			sizeDone = true
		}

		switch {
		case backgroundShorthandImageToken(lower):
			if layer.Image != "" {
				return layer, "", false
			}

			layer.Image = tok
		case backgroundShorthandBlendToken(lower):
			if layer.Blend != "" {
				return layer, "", false
			}

			layer.Blend = lower
		case isBackgroundAttachmentToken(lower):
			if layer.Attachment != "" {
				return layer, "", false
			}

			layer.Attachment = lower
		case isBackgroundBoxToken(lower):
			boxes = append(boxes, lower)
		case isBackgroundRepeatShorthandToken(lower):
			if len(repeat) >= 2 {
				return layer, "", false
			}

			repeat = append(repeat, lower)
		case isBackgroundPositionToken(lower):
			position = append(position, tok)
		case backgroundShorthandColorToken(tok) != "":
			if color != "" {
				return layer, "", false
			}

			color = tok
		default:
			return layer, "", false
		}
	}

	if len(position) > 4 || len(boxes) > 2 {
		return layer, "", false
	}

	if len(position) > 0 {
		if _, _, ok := ParseBackgroundPosition(strings.Join(position, " ")); !ok && len(position) > 2 {
			return layer, "", false
		}

		layer.Position = strings.Join(position, " ")
	}

	layer.Size = strings.Join(size, " ")
	layer.Repeat = strings.Join(repeat, " ")

	switch len(boxes) {
	case 1:
		layer.Origin = boxes[0]
		layer.Clip = boxes[0]
	case 2:
		layer.Origin = boxes[0]
		layer.Clip = boxes[1]
	}

	var emptyLayer BackgroundShorthandLayer

	if layer == emptyLayer && color == "" {
		return layer, "", false
	}

	return layer, color, true
}

func backgroundShorthandImageToken(lower string) bool {
	if strings.HasPrefix(lower, "url(") || strings.Contains(lower, "gradient(") {
		return true
	}

	return lower == "none"
}

func backgroundShorthandBlendToken(lower string) bool {
	switch lower {
	case "multiply", "screen", "overlay", "darken", "lighten", "color-dodge", "color-burn",
		"hard-light", "soft-light", "difference", "exclusion", "hue", "saturation", "color", "luminosity":
		return true
	default:
		return false
	}
}

func backgroundShorthandColorToken(tok string) string {
	if _, _, _, _, ok := css.ParseColor(tok); ok {
		return tok
	}

	return ""
}

func isBackgroundAttachmentToken(lower string) bool {
	switch lower {
	case overflowScroll, backgroundAttachFixed, "local":
		return true
	default:
		return false
	}
}

func isBackgroundBoxToken(lower string) bool {
	switch lower {
	case "border-box", "padding-box", "content-box", "text":
		return true
	default:
		return false
	}
}

func isBackgroundRepeatShorthandToken(lower string) bool {
	switch lower {
	case backgroundRepeatRepeat, backgroundRepeatNoRepeat, "space", borderRepeatRound,
		"repeat-x", "repeat-y", "repeat-block", "repeat-inline":
		return true
	default:
		return false
	}
}

func isBackgroundPositionToken(lower string) bool {
	if backgroundKeywordAxis(lower) != 0 {
		return true
	}

	_, _, ok := css.ParseLength(lower)

	return ok
}

func isBackgroundSizeToken(lower string) bool {
	if lower == "cover" || lower == "contain" || lower == "auto" {
		return true
	}

	_, _, ok := css.ParseLength(lower)

	return ok
}

func isBackgroundSizeComplete(tok string) bool {
	lower := strings.ToLower(tok)

	return lower == "cover" || lower == "contain"
}

// splitBackgroundShorthandTokens splits one layer on top-level whitespace,
// keeping parenthesized functions such as url(...) and gradients whole even
// when they contain spaces or commas.
func splitBackgroundShorthandTokens(layer string) []string {
	toks := make([]string, 0, 4)
	start := -1
	depth := 0

	var quote byte

	for idx := range len(layer) {
		char := layer[idx]

		if quote != 0 {
			if char == quote {
				quote = 0
			}

			continue
		}

		switch char {
		case '"', '\'':
			quote = char

			if start < 0 {
				start = idx
			}
		case '(':
			depth++

			if start < 0 {
				start = idx
			}
		case ')':
			depth--
		case ' ', '\t', '\n', '\r':
			if depth == 0 && start >= 0 {
				toks = append(toks, layer[start:idx])
				start = -1
			}
		default:
			if start < 0 {
				start = idx
			}
		}
	}

	if start >= 0 {
		toks = append(toks, layer[start:])
	}

	return toks
}

// expandBackgroundSlashTokens turns "center/cover" and "10pt/20pt" into
// separate tokens with an explicit "/" marker. Url and gradient functions
// keep their slashes: they carry parentheses.
func expandBackgroundSlashTokens(toks []string) []string {
	out := make([]string, 0, len(toks))

	for _, tok := range toks {
		if !strings.Contains(tok, "/") || strings.Contains(tok, "(") {
			out = append(out, tok)

			continue
		}

		for idx, part := range strings.Split(tok, "/") {
			if idx > 0 {
				out = append(out, "/")
			}

			if part != "" {
				out = append(out, part)
			}
		}
	}

	return out
}
