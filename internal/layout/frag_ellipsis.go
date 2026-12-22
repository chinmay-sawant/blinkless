package layout

import "strings"

// blockEllipsisMarker is the text added to the last visible line of a block
// that line-clamp or max-lines cut short. With no block-ellipsis declared the
// marker is the single character U+2026, the old line-clamp behavior.
// no-ellipsis adds nothing, ellipsis adds U+2026, and a string adds that
// string.
func blockEllipsisMarker(style *ResolvedStyle) string {
	if style == nil {
		return "…"
	}

	switch value := style.declared().BlockEllipsis; value {
	case "", "auto", textOverflowEllipsis:
		return "…"
	case fragNoEllipsis:
		return ""
	default:
		return fragUnquote(value)
	}
}

// appendBlockEllipsis ends the line with the marker, giving up trailing
// characters, then whole items, until it fits lineW. A marker wider than the
// line still runs past it.
func (e *engine) appendBlockEllipsis(line []inlineItem, marker string, lineW float64) []inlineItem {
	for {
		used := 0.0
		for i := range line {
			used += line[i].marginL + line[i].w + line[i].marginR
		}

		last := &line[len(line)-1]
		// A space left by wrapping would sit between the last word and the marker.
		text := strings.TrimRight(last.text, " ")
		width := e.measureTextFace(text, last.style)
		// What the item adds to its glyphs, such as letter spacing.
		extra := last.w - e.measureTextFace(last.text, last.style)
		markerW := e.measureTextFace(marker, last.style)
		room := lineW - (used - last.w) - markerW - extra

		if width > room+layoutCoordEpsilon {
			text = e.truncateForEllipsis(text, room, last.style)
		}

		if text != "" || len(line) == 1 || line[len(line)-2].text == "" {
			last.text = text + marker
			last.w = e.measureTextFace(last.text, last.style) + extra

			return line
		}

		line = line[:len(line)-1]
	}
}

// fragQuoteLen is the length of an empty quoted string: just the two quotes.
const fragQuoteLen = 2

// fragUnquote removes the quotes and backslash escapes of one string.
func fragUnquote(text string) string {
	if len(text) < fragQuoteLen {
		return text
	}

	var out strings.Builder

	for i := 1; i < len(text)-1; i++ {
		if text[i] == '\\' && i+1 < len(text)-1 {
			i++
		}

		out.WriteByte(text[i])
	}

	return out.String()
}
