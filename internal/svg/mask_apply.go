package svg

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	"image/png"
	"regexp"
	"strings"
)

// SVG mask references. The pinned canvas parser ignores <mask> and the mask
// attribute, so a masked element would paint unmasked. rasterizeMasked
// rebuilds the picture in layers: the document with every masked element
// removed is drawn first, then each masked element is drawn alone, multiplied
// by the alpha its <mask> produces (luminance by default, alpha when the mask
// says mask-type:alpha), and laid over the result in document order.
//
// Covered: mask="url(#id)" and style="mask:url(#id)" on an element outside
// defs, mask, pattern and clipPath, with the ancestors' tags kept so
// inherited paint survives. Not covered: mask regions (maskUnits and
// x/y/width/height), maskContentUnits=objectBoundingBox, masks nested in
// masks, and ancestors that carry a transform (the element stays unmasked).
// Elements drawn later than a masked one but overlapping it end up below it.

const maxMaskTargets = 16

var (
	maskAttrRe      = regexp.MustCompile(`(?i)\smask\s*=\s*("[^"]*"|'[^']*')`)
	maskElementRe   = regexp.MustCompile(`(?is)<mask\b.*?</mask\s*>`)
	maskStyleRe     = regexp.MustCompile(`(?i)(^|[;\s"'])mask\s*:\s*url\([^)]*\)\s*;?`)
	maskURLRe       = regexp.MustCompile(`(?i)url\(\s*['"]?#([^'")\s]+)['"]?\s*\)`)
	maskSkipParents = map[string]bool{"defs": true, "mask": true, "pattern": true, "clippath": true, "symbol": true}
	maskHoistNames  = map[string]bool{
		"defs": true, "style": true, "lineargradient": true, "radialgradient": true,
		"pattern": true, "clippath": true, "filter": true,
	}
)

type maskTag struct {
	name       string
	start, end int
}

type maskTarget struct {
	start, end int
	id         string
	ancestors  []maskTag
}

func maskMayExist(data []byte) bool {
	return bytesContainsFold(data, []byte("<mask")) && bytesContainsFold(data, []byte("mask"))
}

// maskIDOf returns the referenced id when attrs hold a mask url.
func maskIDOf(attrs map[string]string) string {
	if v := strings.TrimSpace(attrs["mask"]); v != "" {
		if m := maskURLRe.FindStringSubmatch(v); m != nil {
			return m[1]
		}
	}

	if st := attrs["style"]; st != "" {
		if decl := styleDeclarations(st)["mask"]; decl != "" {
			if m := maskURLRe.FindStringSubmatch(decl); m != nil {
				return m[1]
			}
		}
	}

	return ""
}

// scanMaskTargets walks the tags once. It returns the masked elements and the
// spans of hoistable definition blocks and the root start tag.
func scanMaskTargets(data []byte, maskIDs map[string]bool) (targets []maskTarget, hoist [][2]int, root maskTag) {
	type frame struct {
		tag    maskTag
		target int
		skip   bool
		hoist  bool
	}

	var stack []frame

	pos, tags := 0, 0
	skipDepth, maskedDepth := 0, 0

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

		if bytes.HasPrefix(data[start:], []byte("</")) {
			if len(stack) == 0 {
				continue
			}

			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]

			if top.skip {
				skipDepth--
			}

			if top.target >= 0 {
				targets[top.target].end = end + 1
				maskedDepth--
			}

			if top.hoist && skipDepth == 0 && maskedDepth == 0 {
				hoist = append(hoist, [2]int{top.tag.start, end + 1})
			}

			continue
		}

		name, attrs, selfClose := emulateParseTag(data, start, end)
		if name == "" {
			continue
		}

		if name == svgRootTag && root.end == 0 {
			root = maskTag{name: name, start: start, end: end + 1}
		}

		attrMap := emulateAttrMap(attrs)
		fr := frame{tag: maskTag{name: name, start: start, end: end + 1}, target: -1}

		if maskSkipParents[name] {
			fr.skip = true
		}

		if skipDepth == 0 && maskedDepth == 0 && name != "mask" && len(targets) < maxMaskTargets {
			if id := maskIDOf(attrMap); id != "" && maskIDs[id] {
				t := maskTarget{start: start, end: end + 1, id: id}
				for _, f := range stack {
					t.ancestors = append(t.ancestors, f.tag)
				}

				targets = append(targets, t)
				fr.target = len(targets) - 1
			}
		}

		if maskHoistNames[name] && !selfClose {
			fr.hoist = true
		}

		if selfClose {
			if fr.target >= 0 {
				// Self-closing: the element ends with its tag.
				continue
			}

			continue
		}

		if fr.skip {
			skipDepth++
		}

		if fr.target >= 0 {
			maskedDepth++
		}

		stack = append(stack, fr)
	}

	return targets, hoist, root
}

func maskIDSet(data []byte) map[string]bool {
	ids := map[string]bool{}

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

		name, attrs, _ := emulateParseTag(data, start, end)
		if name == "mask" {
			if id := emulateAttrMap(attrs)["id"]; id != "" {
				ids[id] = true
			}
		}
	}

	return ids
}

func stripMaskRef(tag []byte) []byte {
	tag = maskAttrRe.ReplaceAll(tag, nil)

	return maskStyleRe.ReplaceAll(tag, []byte("$1"))
}

// rasterizeMasked returns ok=false when data has no applicable mask
// reference, so the caller rasterizes normally.
func rasterizeMasked(ctx context.Context, data []byte, maxSide int) ([]byte, int, int, bool) {
	ids := maskIDSet(data)
	if len(ids) == 0 {
		return nil, 0, 0, false
	}

	targets, hoist, root := scanMaskTargets(data, ids)
	if len(targets) == 0 || root.end == 0 {
		return nil, 0, 0, false
	}

	var base bytes.Buffer

	last := 0

	for _, t := range targets {
		base.Write(data[last:t.start])
		last = t.end
	}

	base.Write(data[last:])

	basePNG, w, h, err := rasterizeCanvas(ctx, maskElementRe.ReplaceAll(base.Bytes(), nil), maxSide)
	if err != nil {
		return nil, 0, 0, false
	}

	canvasImg, err := png.Decode(bytes.NewReader(basePNG))
	if err != nil {
		return nil, 0, 0, false
	}

	out := image.NewNRGBA(canvasImg.Bounds())
	draw.Draw(out, out.Bounds(), canvasImg, canvasImg.Bounds().Min, draw.Src)

	for _, t := range targets {
		if layer := maskedLayer(ctx, data, t, hoist, root, maxSide, out.Bounds()); layer != nil {
			draw.Draw(out, out.Bounds(), layer, image.Point{}, draw.Over)
		} else if plain := plainLayer(ctx, data, t, hoist, root, maxSide, out.Bounds()); plain != nil {
			draw.Draw(out, out.Bounds(), plain, image.Point{}, draw.Over)
		}
	}

	var buf bytes.Buffer
	if err := encodeRasterPNG(&buf, out, out.Bounds().Dx(), out.Bounds().Dy()); err != nil {
		return nil, 0, 0, false
	}

	return buf.Bytes(), w, h, true
}

// layerDoc builds a document holding only the target, its ancestors and the
// definition blocks.
func layerDoc(data []byte, t maskTarget, hoist [][2]int, root maskTag) ([]byte, bool) {
	var doc bytes.Buffer

	doc.Write(data[root.start:root.end])

	for _, span := range hoist {
		if span[0] >= root.end {
			doc.Write(data[span[0]:span[1]])
		}
	}

	var skipRoot int

	for idx, anc := range t.ancestors {
		if anc.name == svgRootTag && anc.start == root.start {
			skipRoot = idx + 1

			continue
		}

		tag := data[anc.start:anc.end]
		if bytes.Contains(bytes.ToLower(tag), []byte("transform")) {
			return nil, false
		}

		doc.Write(tag)
	}

	doc.Write(stripMaskRef(data[t.start:startTagEnd(data, t)]))
	doc.Write(data[startTagEnd(data, t):t.end])

	for idx := len(t.ancestors) - 1; idx >= skipRoot; idx-- {
		doc.WriteString("</" + t.ancestors[idx].name + ">")
	}

	doc.WriteString("</svg>")

	return maskElementRe.ReplaceAll(doc.Bytes(), nil), true
}

func startTagEnd(data []byte, t maskTarget) int {
	end, ok := emulateTagEnd(data, t.start)
	if !ok {
		return t.end
	}

	return end + 1
}

func decodeLayer(ctx context.Context, doc []byte, maxSide int, bounds image.Rectangle) *image.NRGBA {
	pngBytes, _, _, err := rasterizeCanvas(ctx, doc, maxSide)
	if err != nil {
		return nil
	}

	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil || img.Bounds().Dx() != bounds.Dx() || img.Bounds().Dy() != bounds.Dy() {
		return nil
	}

	layer := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(layer, layer.Bounds(), img, img.Bounds().Min, draw.Src)

	return layer
}

func plainLayer(
	ctx context.Context, data []byte, t maskTarget, hoist [][2]int, root maskTag, maxSide int, bounds image.Rectangle,
) *image.NRGBA {
	doc, ok := layerDoc(data, t, hoist, root)
	if !ok {
		return nil
	}

	return decodeLayer(ctx, doc, maxSide, bounds)
}

func maskedLayer(
	ctx context.Context, data []byte, t maskTarget, hoist [][2]int, root maskTag, maxSide int, bounds image.Rectangle,
) *image.NRGBA {
	layer := plainLayer(ctx, data, t, hoist, root, maxSide, bounds)
	if layer == nil {
		return nil
	}

	rootEl, maskEl, err := findMaskInDocument(data, t.id)
	if err != nil {
		return nil
	}

	mode, err := svgMaskMode(maskEl, "")
	if err != nil {
		return nil
	}

	maskSrc, err := maskRasterSource(rootEl, maskEl, 0, 0)
	if err != nil {
		return nil
	}

	maskPNG, _, _, err := rasterizeCanvas(ctx, maskSrc, maxSide)
	if err != nil {
		return nil
	}

	maskImg, err := png.Decode(bytes.NewReader(maskPNG))
	if err != nil || maskImg.Bounds().Dx() != bounds.Dx() || maskImg.Bounds().Dy() != bounds.Dy() {
		return nil
	}

	alphaPNG, err := alphaMaskPNG(maskImg, mode, svgMaskColorSpace(maskEl))
	if err != nil {
		return nil
	}

	alphaImg, err := png.Decode(bytes.NewReader(alphaPNG))
	if err != nil {
		return nil
	}

	alphaNRGBA := image.NewNRGBA(alphaImg.Bounds())
	draw.Draw(alphaNRGBA, alphaNRGBA.Bounds(), alphaImg, alphaImg.Bounds().Min, draw.Src)

	for y := range bounds.Dy() {
		for x := range bounds.Dx() {
			li := layer.PixOffset(x, y)
			ma := uint32(alphaNRGBA.Pix[alphaNRGBA.PixOffset(x, y)+3])
			blended := (uint32(layer.Pix[li+3])*ma + maskOpaqueChannel/2) / maskOpaqueChannel
			if blended > maskOpaqueChannel {
				blended = maskOpaqueChannel
			}

			layer.Pix[li+3] = uint8(blended)
		}
	}

	return layer
}
