package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

const (
	cssTagIframe          = "iframe"
	iframeDefaultWidthPx  = 300.0
	iframeDefaultHeightPx = 150.0
	iframeEmbeddedMaxLen  = 4 << 20
)

// frameSizingAxis reports whether frame-sizing requests the embedded document's
// width axis or height axis (in horizontal writing mode).
func frameSizingAxis(value string) (bool, bool) {
	switch value {
	case "content-width", "content-inline-size":
		return true, false
	case "content-height", "content-block-size":
		return false, true
	default:
		return false, false
	}
}

// buildIframeBox builds one replaced iframe box at (posX, posY). It paints the
// box chrome (background and borders); embedded document content is measured
// only when the document carries <meta name="responsive-embedded-sizing"> and
// frame-sizing requests a content axis.
func (e *engine) buildIframeBox(node *html.Node, sty ResolvedStyle, availW, posX, posY float64) *box {
	contentW, contentH := e.iframeContentSize(node, sty, availW)

	widthAxis, heightAxis := frameSizingAxis(sty.declared().FrameSizing)
	contentW, contentH = e.applyFrameSizingContentSize(node, widthAxis, heightAxis, contentW, contentH)

	padL := e.scalePt(sty.PaddingLeft)
	padR := e.scalePt(sty.PaddingRight)
	padT := e.scalePt(sty.PaddingTop)
	padB := e.scalePt(sty.PaddingBottom)
	borders := sty.borders()
	borderL := e.scalePt(borderPaint(borders.BorderLeft))
	borderR := e.scalePt(borderPaint(borders.BorderRight))
	borderT := e.scalePt(borderPaint(borders.BorderTop))
	borderB := e.scalePt(borderPaint(borders.BorderBottom))

	boxNode := e.allocBox(node, e.stylePtr(node), boxKindReplaced, posX, posY)
	boxNode.w = contentW + padL + padR + borderL + borderR
	boxNode.height = contentH + padT + padB + borderT + borderB

	if !hidesPaint(&sty) {
		e.prependChrome(len(e.ops), boxNode, &sty, posX, posY, boxNode.w, boxNode.height)
	}

	return boxNode
}

func (e *engine) applyFrameSizingContentSize(
	node *html.Node, widthAxis, heightAxis bool, contentW, contentH float64,
) (float64, float64) {
	if !widthAxis && !heightAxis {
		return contentW, contentH
	}

	embW, embH, ok := e.measureOptedInEmbedded(node, contentW)
	if !ok {
		return contentW, contentH
	}

	if widthAxis {
		contentW = embW
	}

	if heightAxis {
		contentH = embH
	}

	return contentW, contentH
}

// iframeContentSize resolves the iframe content size: CSS lengths/percentages
// win, then width/height attributes, then the HTML default 300x150 CSS px.
func (e *engine) iframeContentSize(node *html.Node, sty ResolvedStyle, availW float64) (float64, float64) {
	contentW := e.scalePt(pxToPt(iframeDefaultWidthPx))
	contentH := e.scalePt(pxToPt(iframeDefaultHeightPx))

	if attrW, attrH := e.imageAttrDims(node); attrW > 0 || attrH > 0 {
		if attrW > 0 {
			contentW = attrW
		}

		if attrH > 0 {
			contentH = attrH
		}
	}

	contentW = e.iframeCSSWidth(sty, availW, contentW)
	contentH = e.iframeCSSHeight(sty, contentH)
	sz := sty.geometry()
	contentW = clampMeasuredIframeSize(
		e, contentW, sz.MinWidth, sz.MinWidthPercent, sz.MaxWidth, sz.MaxWidthPercent,
	)
	contentH = clampMeasuredIframeSize(
		e, contentH, sz.MinHeight, sz.MinHeightPercent, sz.MaxHeight, sz.MaxHeightPercent,
	)

	return contentW, contentH
}

func (e *engine) iframeCSSWidth(sty ResolvedStyle, availW, contentW float64) float64 {
	if sty.WidthPercent >= 0 {
		if cb := e.imageContainingWidth(); cb > 0 {
			return cb * sty.WidthPercent / 100.0
		} else if availW > 0 {
			return availW * sty.WidthPercent / 100.0
		}

		return contentW
	} else if sty.Width >= 0 {
		return e.scalePt(sty.Width)
	}

	return contentW
}

func (e *engine) iframeCSSHeight(sty ResolvedStyle, contentH float64) float64 {
	if sty.HeightPercent >= 0 {
		if cbH := e.containingBlockHeight(); cbH >= 0 {
			return cbH * sty.HeightPercent / 100.0
		}

		return contentH
	} else if sty.Height >= 0 {
		return e.scalePt(sty.Height)
	}

	return contentH
}

func clampMeasuredIframeSize(
	eng *engine, size, minSize, minPercent, maxSize, maxPercent float64,
) float64 {
	if minSize >= 0 && minPercent < 0 && size < eng.scalePt(minSize) {
		size = eng.scalePt(minSize)
	}

	if maxSize >= 0 && maxPercent < 0 && size > eng.scalePt(maxSize) {
		size = eng.scalePt(maxSize)
	}

	if size < 0 {
		size = 0
	}

	return size
}

// measureOptedInEmbedded parses and measures an opted-in embedded document at
// the frame's content width. Recursion is bounded to one level by rejecting
// embedded documents that themselves contain an iframe element.
func (e *engine) measureOptedInEmbedded(node *html.Node, contentW float64) (float64, float64, bool) {
	source, ok := e.iframeEmbeddedSource(node)
	if !ok || strings.Contains(strings.ToLower(source), "<iframe") {
		return 0, 0, false
	}

	root, err := html.Parse(source)
	if err != nil || root == nil || !embeddedSizingOptIn(root) {
		return 0, 0, false
	}

	opts := e.opts
	if contentW > 0 {
		opts.Width = contentW
	}

	opts.Height = 0
	opts.Sheets = embeddedStyleSheets(root)

	res, err := LayoutContext(e.ctx, root, opts)
	if err != nil || res == nil {
		return 0, 0, false
	}

	return embeddedContentRightEdge(res, contentW), res.Height, true
}

// embeddedContentRightEdge returns the rightmost painted edge of an embedded
// document. Result.MaxContentX floors at the laid-out viewport width, which
// would hide a content-width frame narrower than the initial containing
// block (for example a 60px box in a 100px frame). The canvas background is
// not content.
func embeddedContentRightEdge(res *Result, fallback float64) float64 {
	if res == nil {
		return fallback
	}

	maxX := 0.0

	for i := range res.Ops {
		op := &res.Ops[i]
		if op.IsCanvasBackground() {
			continue
		}

		switch op.Kind {
		case OpFillRect, OpStrokeRect, OpLine, OpImage, OpPath, OpText, OpBullet, OpGridRun:
			if ext := op.X + op.W; ext > maxX {
				maxX = ext
			}
		default:
			continue
		}
	}

	if maxX <= 0 {
		return fallback
	}

	if fallback > 0 && maxX > fallback {
		return fallback
	}

	return maxX
}

func (e *engine) iframeEmbeddedSource(node *html.Node) (string, bool) {
	if doc := strings.TrimSpace(node.Attribute("srcdoc")); doc != "" {
		return doc, true
	}

	src := strings.TrimSpace(node.Attribute("src"))
	if src == "" || strings.EqualFold(src, "about:blank") || e.checkContext() || !e.hasImageResolver() {
		return "", false
	}

	data, err := e.resolveImageData(src)
	if err != nil || len(data) == 0 || len(data) > iframeEmbeddedMaxLen {
		return "", false
	}

	return string(data), true
}

func embeddedSizingOptIn(node *html.Node) bool {
	if node == nil {
		return false
	}

	if node.Type == html.ElementNode && node.Name == "meta" &&
		strings.EqualFold(strings.TrimSpace(node.Attribute("name")), "responsive-embedded-sizing") {
		return true
	}

	for _, child := range node.Children {
		if embeddedSizingOptIn(child) {
			return true
		}
	}

	return false
}

func embeddedStyleSheets(root *html.Node) []*css.Stylesheet {
	var sheets []*css.Stylesheet

	var walk func(node *html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Name == "style" {
			if sheet, err := css.Parse(node.TextContent()); err == nil && sheet != nil {
				sheets = append(sheets, sheet)
			}
		}

		for _, child := range node.Children {
			walk(child)
		}
	}

	walk(root)

	return sheets
}

// collectIframeItem flattens an inline <iframe> into one atomic inline item.
func (e *engine) collectIframeItem(node *html.Node, sty *ResolvedStyle, out *[]inlineItem) {
	opStart := len(e.ops)
	frameBox := e.buildIframeBox(node, *sty, e.inlineCBW, 0, 0)
	opEnd := len(e.ops) - 1

	if frameBox == nil {
		return
	}

	frameBox.opStart, frameBox.opEnd = opStart, opEnd

	*out = append(*out, inlineItem{
		img: true, w: frameBox.w, h: frameBox.height, style: e.stylePtr(node),
		blockBox: frameBox, opStart: opStart, opEnd: opEnd + 1,
		marginL: e.scalePt(sty.MarginLeft), marginR: e.scalePt(sty.MarginRight),
		marginT: e.scalePt(sty.MarginTop), marginB: e.scalePt(sty.MarginBottom),
		marginBaseline: true,
	})
}
