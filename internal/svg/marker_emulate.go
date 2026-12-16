package svg

import (
	"bytes"
	"strconv"
	"strings"
)

// The pinned canvas parser handles orient="auto-start-reverse" by adding 180
// radians instead of 180 degrees to every marker slot, so both marker-start
// and marker-end point the wrong way. It also applies the reversal to marker-end
// and marker-mid. The SVG meaning is narrower: auto for mid and end, and a
// 180-degree reversal around the marker reference point for marker-start only.
//
// The emulation below rewrites every auto-start-reverse marker to orient="auto"
// and emits a reversed twin definition whose shapes carry a 180-degree rotate
// transform about the marker's refX/refY. Marker-start references are retargeted
// to the twin; marker-mid and marker-end keep the original forward marker.

const (
	emulateMarkerASROrient = "auto-start-reverse"
	emulateMarkerASRPrefix = "__blinkless-asr-"
)

type emulateASRMarker struct {
	start      int
	openEnd    int
	closeStart int
	end        int
	id         string
	revID      string
	attrs      []emulateAttr
	selfClose  bool
	refX       float64
	refY       float64
}

// emulateAutoStartReverseMarkers implements correct auto-start-reverse marker
// orientation before canvas.ParseSVG sees the document. Unchanged input is
// returned as the original slice.
func emulateAutoStartReverseMarkers(data []byte) []byte {
	if !bytesContainsFold(data, []byte(emulateMarkerASROrient)) {
		return data
	}

	markers, ids := emulateScanASRMarkers(data)
	if len(markers) == 0 {
		return data
	}

	refs := make(map[string]string, len(markers))
	for _, marker := range markers {
		if marker.end == 0 || marker.id == "" {
			continue
		}

		revID := emulateMarkerASRRevID(marker.id, ids)
		ids[revID] = true
		marker.revID = revID
		refs[marker.id] = revID
	}

	byStart := make(map[int]*emulateASRMarker, len(markers))
	byClose := make(map[int]*emulateASRMarker, len(markers))
	for _, marker := range markers {
		byStart[marker.start] = marker
		if !marker.selfClose && marker.closeStart > 0 {
			byClose[marker.closeStart] = marker
		}
	}

	var out bytes.Buffer

	flush, pos, tags := 0, 0, 0

	for pos < len(data) && tags < maxEmulateTags {
		tags++

		rel := bytes.IndexByte(data[pos:], '<')
		if rel < 0 {
			break
		}

		start := pos + rel

		end, ok := emulateTagEnd(data, start)
		if !ok {
			break
		}

		pos = end + 1

		if start+1 < len(data) && data[start+1] == '/' {
			if marker, ok := byClose[start]; ok {
				out.Write(data[flush:start])
				out.Write(data[start : end+1])
				out.WriteString(emulateCloneASRMarker(data, marker, refs))
				flush = end + 1
			}

			continue
		}

		name, attrs, selfClose := emulateParseTag(data, start, end)
		if name == "" {
			continue
		}

		if marker, ok := byStart[start]; ok {
			out.Write(data[flush:start])
			out.WriteString(emulateEmitStartTag(name, emulateReplaceAttr(attrs, "orient", "auto"), selfClose))
			if selfClose && marker.revID != "" {
				out.WriteString(emulateCloneASRMarker(data, marker, refs))
			}

			flush = end + 1

			continue
		}

		if rewritten, changed := emulateRewriteMarkerRefs(attrs, refs); changed {
			out.Write(data[flush:start])
			out.WriteString(emulateEmitStartTag(name, rewritten, selfClose))
			flush = end + 1
		}
	}

	if flush == 0 {
		return data
	}

	out.Write(data[flush:])

	return out.Bytes()
}

// emulateScanASRMarkers finds marker definitions with auto-start-reverse and
// records their full spans plus every id already in the document.
func emulateScanASRMarkers(data []byte) ([]*emulateASRMarker, map[string]bool) {
	var markers []*emulateASRMarker

	ids := map[string]bool{}

	var stack []*emulateASRMarker

	pos, tags := 0, 0

	for pos < len(data) && tags < maxEmulateTags {
		tags++

		rel := bytes.IndexByte(data[pos:], '<')
		if rel < 0 {
			break
		}

		start := pos + rel

		end, ok := emulateTagEnd(data, start)
		if !ok {
			break
		}

		pos = end + 1

		if start+1 < len(data) && data[start+1] == '/' {
			if emulateClosingTagName(data, start, end) == "marker" && len(stack) > 0 {
				marker := stack[len(stack)-1]
				stack = stack[:len(stack)-1]

				if marker != nil {
					marker.closeStart = start
					marker.end = end + 1
				}
			}

			continue
		}

		name, attrs, selfClose := emulateParseTag(data, start, end)
		if name == "" {
			continue
		}

		index := emulateAttrMap(attrs)
		if id := strings.TrimSpace(index["id"]); id != "" {
			ids[id] = true
		}

		if name != "marker" {
			continue
		}

		var marker *emulateASRMarker
		if strings.EqualFold(strings.TrimSpace(index["orient"]), emulateMarkerASROrient) {
			marker = &emulateASRMarker{
				start:     start,
				openEnd:   end + 1,
				id:        strings.TrimSpace(index["id"]),
				attrs:     attrs,
				selfClose: selfClose,
			}
			marker.refX, marker.refY = emulateMarkerRefPoint(index)
			markers = append(markers, marker)

			if selfClose {
				marker.closeStart = end
				marker.end = end + 1
			}
		}

		if !selfClose {
			stack = append(stack, marker)
		}
	}

	return markers, ids
}

func emulateClosingTagName(data []byte, start, end int) string {
	inner := bytes.TrimLeft(data[start+1:end], "/ \t\r\n")
	nameEnd := emulateScanTagName(inner)

	return strings.ToLower(string(inner[:nameEnd]))
}

func emulateMarkerASRRevID(id string, ids map[string]bool) string {
	candidate := emulateMarkerASRPrefix + id

	for n := 2; ids[candidate]; n++ {
		candidate = emulateMarkerASRPrefix + id + "-" + strconv.Itoa(n)
	}

	return candidate
}

// emulateCloneASRMarker builds the reversed twin definition. Its shapes are
// rotated 180 degrees about the marker reference point so the start marker
// points outward while the original definition keeps the forward auto angle.
func emulateCloneASRMarker(data []byte, marker *emulateASRMarker, refs map[string]string) string {
	if marker.revID == "" {
		return ""
	}

	attrs := emulateReplaceAttr(marker.attrs, "id", marker.revID)
	attrs = emulateReplaceAttr(attrs, "orient", "auto")

	var out strings.Builder

	out.WriteString(emulateEmitStartTag("marker", attrs, marker.selfClose))

	if marker.selfClose {
		return out.String()
	}

	rotate := "rotate(180 " + num(marker.refX) + " " + num(marker.refY) + ")"

	content := data[marker.openEnd:marker.closeStart]
	out.WriteString(emulateCloneMarkerContent(content, rotate, refs))
	out.WriteString("</marker>")

	return out.String()
}

func emulateCloneMarkerContent(data []byte, rotate string, refs map[string]string) string {
	var out strings.Builder

	flush, pos, tags := 0, 0, 0

	for pos < len(data) && tags < maxEmulateTags {
		tags++

		rel := bytes.IndexByte(data[pos:], '<')
		if rel < 0 {
			break
		}

		start := pos + rel

		end, ok := emulateTagEnd(data, start)
		if !ok {
			break
		}

		pos = end + 1

		name, attrs, selfClose := emulateParseTag(data, start, end)
		if name == "" || !emulateIsShape(name) {
			continue
		}

		attrs, _ = emulateRewriteMarkerRefs(attrs, refs)
		attrs = emulateRotateShapeAttrs(attrs, rotate)

		out.Write(data[flush:start])
		out.WriteString(emulateEmitStartTag(name, attrs, selfClose))
		flush = end + 1
	}

	out.Write(data[flush:])

	return out.String()
}

func emulateRotateShapeAttrs(attrs []emulateAttr, rotate string) []emulateAttr {
	out := make([]emulateAttr, 0, len(attrs)+1)
	out = append(out, attrs...)

	for i := range out {
		if !strings.EqualFold(out[i].name, "transform") {
			continue
		}

		if existing := strings.TrimSpace(out[i].value); existing != "" {
			out[i].value = rotate + " " + out[i].value
		} else {
			out[i].value = rotate
		}

		return out
	}

	return append(out, emulateAttr{name: "transform", value: rotate})
}

// emulateRewriteMarkerRefs retargets marker-start references that name an
// auto-start-reverse marker to its reversed twin. marker-end and marker-mid
// references stay on the forward definition.
func emulateRewriteMarkerRefs(attrs []emulateAttr, refs map[string]string) ([]emulateAttr, bool) {
	if len(refs) == 0 {
		return attrs, false
	}

	var out []emulateAttr

	changed := false

	for _, attr := range attrs {
		low := strings.ToLower(attr.name)

		switch low {
		case "marker-start":
			if rewritten, ok := emulateRewriteMarkerURL(attr.value, refs); ok {
				if out == nil {
					out = append([]emulateAttr(nil), attrs...)
				}

				out = emulateSetAttrValue(out, attr.name, rewritten)
				changed = true
			}
		case "style":
			if rewritten, ok := emulateRewriteMarkerStartStyle(attr.value, refs); ok {
				if out == nil {
					out = append([]emulateAttr(nil), attrs...)
				}

				out = emulateSetAttrValue(out, attr.name, rewritten)
				changed = true
			}
		}
	}

	if !changed {
		return attrs, false
	}

	return out, true
}

func emulateSetAttrValue(attrs []emulateAttr, name, value string) []emulateAttr {
	canon := strings.ToLower(name)

	for i := range attrs {
		if strings.EqualFold(attrs[i].name, name) {
			attrs[i].name = canon
			attrs[i].value = value

			return attrs
		}
	}

	return append(attrs, emulateAttr{name: canon, value: value})
}

func emulateRewriteMarkerStartStyle(style string, refs map[string]string) (string, bool) {
	if !strings.Contains(strings.ToLower(style), "marker-start") {
		return style, false
	}

	parts := strings.Split(style, ";")
	changed := false

	for i, part := range parts {
		name, value, ok := strings.Cut(part, ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(name), "marker-start") {
			continue
		}

		rewritten, ok := emulateRewriteMarkerURL(strings.TrimSpace(value), refs)
		if !ok {
			continue
		}

		parts[i] = name + ":" + rewritten
		changed = true
	}

	if !changed {
		return style, false
	}

	return strings.Join(parts, ";"), true
}

func emulateRewriteMarkerURL(value string, refs map[string]string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	lower := strings.ToLower(trimmed)

	if !strings.HasPrefix(lower, "url(") || !strings.HasSuffix(trimmed, ")") {
		return value, false
	}

	inner := strings.TrimSpace(trimmed[4 : len(trimmed)-1])
	quote := byte(0)

	if len(inner) >= 2 && (inner[0] == '"' || inner[0] == '\'') && inner[len(inner)-1] == inner[0] {
		quote = inner[0]
		inner = strings.TrimSpace(inner[1 : len(inner)-1])
	}

	if !strings.HasPrefix(inner, "#") {
		return value, false
	}

	id := inner[1:]
	revID, ok := refs[id]
	if !ok {
		return value, false
	}

	if quote != 0 {
		return "url(" + string(quote) + "#" + revID + string(quote) + ")", true
	}

	return "url(#" + revID + ")", true
}

func emulateReplaceAttr(attrs []emulateAttr, name, value string) []emulateAttr {
	out := make([]emulateAttr, len(attrs))
	copy(out, attrs)

	for i := range out {
		if strings.EqualFold(out[i].name, name) {
			out[i].name = name
			out[i].value = value
		}
	}

	return out
}

func emulateEmitStartTag(name string, attrs []emulateAttr, selfClose bool) string {
	var out strings.Builder

	out.WriteByte('<')
	out.WriteString(name)

	for _, attr := range attrs {
		out.WriteByte(' ')
		out.WriteString(attr.name)
		out.WriteString(`="`)
		out.WriteString(strings.ReplaceAll(attr.value, `"`, "&quot;"))
		out.WriteByte('"')
	}

	if selfClose {
		out.WriteString("/>")
	} else {
		out.WriteByte('>')
	}

	return out.String()
}

// emulateMarkerRefPoint mirrors the canvas marker refX/refY resolution for the
// rotate center: keywords and plain lengths, with the 3-unit default size.
func emulateMarkerRefPoint(index map[string]string) (float64, float64) {
	width := emulateSVGLength(index["markerwidth"])
	height := emulateSVGLength(index["markerheight"])

	if width == 0 {
		width = 3
	}

	if height == 0 {
		height = 3
	}

	refx := emulateMarkerRefValue(index["refx"], width, "left", "right")
	refy := emulateMarkerRefValue(index["refy"], height, "top", "bottom")

	return refx, refy
}

func emulateMarkerRefValue(raw string, size float64, lowKeyword, highKeyword string) float64 {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case lowKeyword:
		return 0
	case "center":
		return size / 2
	case highKeyword:
		return size
	default:
		return emulateSVGLength(raw)
	}
}

func emulateSVGLength(raw string) float64 {
	v := strings.TrimSpace(raw)
	if v == "" {
		return 0
	}

	numEnd := 0
	for numEnd < len(v) {
		ch := v[numEnd]
		if ch >= '0' && ch <= '9' || ch == '.' || ch == '+' || ch == '-' || ch == 'e' || ch == 'E' {
			numEnd++

			continue
		}

		break
	}

	value, err := strconv.ParseFloat(v[:numEnd], 64)
	if err != nil {
		return 0
	}

	switch strings.ToLower(strings.TrimSpace(v[numEnd:])) {
	case "", "px":
		return value
	case "mm":
		return value * 96 / 25.4
	case "cm":
		return value * 10 * 96 / 25.4
	case "q":
		return value * 0.25 * 96 / 25.4
	case "in":
		return value * 96
	case "pc":
		return value * 96 / 6
	case "pt":
		return value * 96 / 72
	default:
		return 0
	}
}
