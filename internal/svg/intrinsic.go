package svg

import (
	"bytes"
	"encoding/xml"
	"math"
	"strconv"
	"strings"
)

// rootLenUnits lists the units of a root width or height in CSS pixels. A
// document drawn as an image has the initial font size, so em is fixed too.
//
//nolint:gochecknoglobals // read-only table
var rootLenUnits = []struct {
	suffix string
	pixels float64
}{
	{"px", 1},
	{"pt", 96.0 / 72},
	{"pc", 16},
	{"in", 96},
	{"cm", 96 / 2.54},
	{"mm", 96 / 25.4},
	{"rem", 16},
	{"em", 16},
	{"ex", 8},
}

// IntrinsicSize returns the size in CSS pixels that the root width and height
// attributes give an SVG document used as an image. The viewBox gives the ratio
// when one of them is missing. ok is false when neither is a length: the size of
// the raster stands then.
func IntrinsicSize(data []byte) (width, height int, ok bool) {
	exactW, exactH := intrinsicSize(data)
	if exactW <= 0 || exactH <= 0 || exactW > math.MaxInt32 || exactH > math.MaxInt32 {
		return 0, 0, false
	}

	return max(1, int(math.Round(exactW))), max(1, int(math.Round(exactH))), true
}

func intrinsicSize(data []byte) (float64, float64) {
	attrs := rootAttrs(data)
	width, height := rootLenPx(attrs["width"]), rootLenPx(attrs["height"])

	if width > 0 && height > 0 || width <= 0 && height <= 0 {
		return width, height
	}

	box := splitNums(attrs["viewbox"])
	if len(box) < viewBoxNumParts || box[2] <= 0 || box[3] <= 0 {
		return 0, 0
	}

	if width > 0 {
		return width, width * box[3] / box[2]
	}

	return height * box[2] / box[3], height
}

// rootAttrs returns the attributes of the first svg start tag by lower-case
// name, or nil.
func rootAttrs(data []byte) map[string]string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.AutoClose = xml.HTMLAutoClose
	dec.Entity = xml.HTMLEntity

	for {
		tok, err := dec.Token()
		if err != nil {
			return nil
		}

		elem, ok := tok.(xml.StartElement)
		if !ok || !strings.EqualFold(elem.Name.Local, svgRootTag) {
			continue
		}

		attrs := map[string]string{}
		for _, attr := range elem.Attr {
			attrs[strings.ToLower(attr.Name.Local)] = attr.Value
		}

		return attrs
	}
}

// rootLenPx reads a width or height attribute. It returns 0 for a value that
// gives no size of its own: a percentage, auto, or nothing.
func rootLenPx(raw string) float64 {
	raw = strings.ToLower(strings.TrimSpace(raw))
	pixels := 1.0

	for _, unit := range rootLenUnits {
		if number, ok := strings.CutSuffix(raw, unit.suffix); ok {
			raw, pixels = number, unit.pixels

			break
		}
	}

	number, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || number <= 0 || math.IsInf(number, 0) {
		return 0
	}

	return number * pixels
}

// intrinsicScale returns how much denser than scale a raster of targetW by
// targetH has to be to hold the intrinsic size of data, within maxSide.
func intrinsicScale(data []byte, scale float64, targetW, targetH, maxSide int) float64 {
	width, height := intrinsicSize(data)
	want := math.Min(math.Max(width, height), float64(normalizeRasterMaxSide(maxSide)))

	return math.Max(scale, want/float64(max(targetW, targetH, 1)))
}
