package layout

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

const (
	inlineMeasureWidth     = 1 << 30
	defaultLineHeightRatio = 1.2
)

func (e *engine) collectInline(nodes []*html.Node, out *[]inlineItem, blockStyle *ResolvedStyle) {
	start := len(*out)

	for _, n := range nodes {
		e.collectInlineNode(n, out)
	}

	// Block-container unicode-bidi scope: a block's own value orders the
	// items it directly contributes (nested inline elements with their own
	// scope already ordered and marked themselves during collection).
	if blockStyle != nil && isScopedBidi(blockStyle.inlineText().UnicodeBidi) {
		e.applyBidiScope(blockStyle, *out, start)
	}

	// Lite RTL: only mirror when a run contains strong RTL letters (Arabic /
	// Hebrew). Latin/digit content under direction:rtl stays in logical order
	// and is right-aligned via text-align in emitLine (Chrome match for
	// direction:rtl with "ABC 123"). Full Unicode bidi is out of scope.
	if len(*out)-start > 1 && hasStrongRTLText(*out, start) {
		reverseInlineRange(*out, start)
	}
}

func hasStrongRTLText(items []inlineItem, start int) bool {
	for idx := start; idx < len(items); idx++ {
		if items[idx].forceBreak || items[idx].blockBox != nil || items[idx].img || items[idx].bidiScoped {
			continue
		}

		for _, letter := range items[idx].text {
			if isStrongRTLLetter(letter) {
				return true
			}
		}
	}

	return false
}

func isStrongRTLLetter(letter rune) bool {
	// Arabic, Arabic Supplement, Arabic Extended-A, Hebrew.
	switch {
	case letter >= 0x0590 && letter <= 0x05FF:
		return true
	case letter >= 0x0600 && letter <= 0x06FF:
		return true
	case letter >= 0x0750 && letter <= 0x077F:
		return true
	case letter >= 0x08A0 && letter <= 0x08FF:
		return true
	default:
		return false
	}
}

func reverseInlineRange(items []inlineItem, start int) {
	// Reverse per hard-break segment so <br> stays as line terminator
	// after mirroring. Segments between breaks are reversed independently.
	segStart := start

	for idx := start; idx <= len(items); idx++ {
		isEnd := idx == len(items)
		isBreak := !isEnd && items[idx].forceBreak

		if isEnd || isBreak {
			reverseUnscopedSegment(items, segStart, idx)

			if isBreak {
				segStart = idx + 1
			}
		}
	}
}

// reverseUnscopedSegment reverses maximal runs of items that no unicode-bidi
// scope owns. Scoped runs keep the order their scope owner gave them.
//
// Word collection attaches a separator to the word it follows ("ABC 123"
// collects as "ABC " + "123"). Reversing the items as-is moves that separator
// behind the whole run, where trailing-space trimming drops it and the two
// words collide ("123ABC"). When the run's last item carries no separator,
// every item's separator is rotated to the front of its own word first, so the
// reversed run reads word, space, word (or in reverse: "123", space, "ABC").
// Runs that already end with a separator keep the old order: there the raw
// reversal leaves every boundary separator in place, and rotating would
// duplicate the trailing gap.
func reverseUnscopedSegment(items []inlineItem, start, end int) {
	for idx := start; idx < end; {
		for idx < end && items[idx].bidiScoped {
			idx++
		}

		runEnd := idx
		for runEnd < end && !items[runEnd].bidiScoped {
			runEnd++
		}

		if runEnd > idx && !hasTrailingWordSeparator(items[runEnd-1]) {
			for pos := idx; pos < runEnd; pos++ {
				rotateTrailingWhitespaceToFront(&items[pos])
			}
		}

		for lo, hi := idx, runEnd-1; lo < hi; lo, hi = lo+1, hi-1 {
			items[lo], items[hi] = items[hi], items[lo]
		}

		idx = runEnd
	}
}

// hasTrailingWordSeparator reports whether an item ends with the run of spaces
// or tabs that rotateTrailingWhitespaceToFront moves.
func hasTrailingWordSeparator(item inlineItem) bool {
	return strings.TrimRight(item.text, " \t") != item.text
}

// rotateTrailingWhitespaceToFront moves an item's trailing run of spaces and
// tabs to the front of its text, so the separator stays between its word and
// the neighbor on the other side after a reversal. Only rune order inside one
// item changes, so the measured width stays valid.
func rotateTrailingWhitespaceToFront(item *inlineItem) {
	body := strings.TrimRight(item.text, " \t")
	if body == item.text {
		return
	}

	item.text = item.text[len(body):] + body
}

// isScopedBidi reports whether a unicode-bidi value orders its own run scope
// rather than participating in the document-level content heuristic.
func isScopedBidi(mode string) bool {
	switch mode {
	case unicodeBidiEmbed, unicodeBidiIsolate, unicodeBidiOverride, unicodeBidiIsolateOverride, unicodeBidiPlaintext:
		return true
	default:
		return false
	}
}

// applyBidiScope orders and marks one unicode-bidi scope. bidi-override and
// isolate-override reverse when the used direction is rtl. embed and isolate
// reverse their own strong-RTL runs under direction:rtl; plaintext ignores
// direction and uses the strong-RTL content heuristic (first-strong subset).
// All scoped items are marked so the document heuristic leaves them alone.
func (e *engine) applyBidiScope(sty *ResolvedStyle, items []inlineItem, start int) {
	if sty == nil || !isScopedBidi(sty.inlineText().UnicodeBidi) || start >= len(items) {
		return
	}

	if bidiScopeReverses(sty, items, start) {
		reverseInlineRange(items, start)

		mode := sty.inlineText().UnicodeBidi
		if mode == unicodeBidiOverride || mode == unicodeBidiIsolateOverride {
			for idx := start; idx < len(items); idx++ {
				e.reverseOverrideItemWords(&items[idx])
			}
		}
	}

	for idx := start; idx < len(items); idx++ {
		items[idx].bidiScoped = true
	}
}

// reverseOverrideItemWords reverses space-separated words inside a single
// unscoped text item (such as a white-space:nowrap run under bidi-override).
func (e *engine) reverseOverrideItemWords(item *inlineItem) {
	if item.img || item.forceBreak || item.blockBox != nil || item.bidiScoped {
		return
	}

	leadLen := len(item.text) - len(strings.TrimLeft(item.text, " \t"))
	trailLen := len(item.text) - len(strings.TrimRight(item.text, " \t"))
	if leadLen+trailLen >= len(item.text) {
		return
	}

	lead := item.text[:leadLen]
	trail := item.text[len(item.text)-trailLen:]
	core := item.text[leadLen : len(item.text)-trailLen]

	if !strings.ContainsAny(core, " \t") {
		return
	}

	words := strings.Fields(core)
	if len(words) <= 1 {
		return
	}

	for lo, hi := 0, len(words)-1; lo < hi; lo, hi = lo+1, hi-1 {
		words[lo], words[hi] = words[hi], words[lo]
	}

	item.text = lead + strings.Join(words, " ") + trail
	if item.style != nil {
		item.w = e.inlineTextWidth(item.text, item.style, item.chrome)
	}
}

// bidiScopeReverses reports whether this engine's run-level model displays
// the scope in reverse logical order.
func bidiScopeReverses(sty *ResolvedStyle, items []inlineItem, start int) bool {
	if sty == nil {
		return false
	}

	switch sty.inlineText().UnicodeBidi {
	case unicodeBidiOverride, unicodeBidiIsolateOverride:
		return sty.positioning().Direction == cssDirectionRTL
	case unicodeBidiPlaintext:
		return hasStrongRTLText(items, start)
	case unicodeBidiEmbed, unicodeBidiIsolate:
		return sty.positioning().Direction == cssDirectionRTL && hasStrongRTLText(items, start)
	default:
		return false
	}
}

func (e *engine) collectInlineNode(node *html.Node, out *[]inlineItem) {
	sty := e.stylePtr(node)

	switch node.Type {
	case html.TextNode:
		e.collectInlineText(node, sty, out)
	case html.ElementNode:
		e.collectInlineElement(node, sty, out)
	case html.CommentNode, html.DoctypeNode, html.NodeUnknown:
		return
	}
}

// inlineTextCtx resolves the parent and container styles for one text node
// once and caches the vertical and chrome bits derived from them. Collection
// previously looked up the parent style up to three times per text node
// (vertical check plus two chrome checks, each with its own container
// lookup); threading this context through removes those repeat lookups.
type inlineTextCtx struct {
	parentStyle    *ResolvedStyle
	containerStyle *ResolvedStyle
	vertical       bool
	chromeApplies  bool
	atomic         bool
}

func (e *engine) resolveInlineTextCtx(node *html.Node) inlineTextCtx {
	var ctx inlineTextCtx

	parent := node.Parent
	if parent == nil || parent.Type != html.ElementNode {
		return ctx
	}

	ctx.parentStyle = e.stylePtr(parent)

	ctx.vertical = isVerticalWritingMode(ctx.parentStyle.positioning().WritingMode)

	var container *html.Node
	if parent.Parent != nil && parent.Parent.Type == html.ElementNode {
		container = parent.Parent
		ctx.containerStyle = e.stylePtr(container)
	}

	ctx.chromeApplies = inlineChromeAppliesStyles(ctx.parentStyle, ctx.containerStyle)
	if ctx.chromeApplies && parent.Name == "mark" {
		ctx.atomic = ctx.parentStyle.PaddingLeft > 0 || ctx.parentStyle.PaddingRight > 0 ||
			inlineHasBorderPtr(ctx.parentStyle)
	}

	return ctx
}

// inlineChromeAppliesStyles reports whether text under parentStyle paints
// inline chrome. containerStyle may be nil when the parent has no element
// container. Split from the node-based helper so the per-text-node context
// resolves both styles once instead of once per check.
func inlineChromeAppliesStyles(parentStyle, containerStyle *ResolvedStyle) bool {
	if parentStyle == nil {
		return false
	}

	if parentStyle.Display != cssDisplayInline || parentStyle.Position != positionStatic ||
		isVerticalWritingMode(parentStyle.positioning().WritingMode) {
		return false
	}

	if containerStyle == nil {
		return true
	}

	switch containerStyle.Display {
	case displayFlex, displayInlineFlex, displayGrid, displayInlineGrid, displaySubgrid:
		return false
	default:
		return true
	}
}

func inlineHasBorderPtr(style *ResolvedStyle) bool {
	if style == nil {
		return false
	}

	return style.borders().BorderLeft.Width > 0 || style.borders().BorderRight.Width > 0 ||
		style.borders().BorderTop.Width > 0 || style.borders().BorderBottom.Width > 0
}

// collectInlineText flattens one text node under its white-space mode.
func (e *engine) collectInlineText(node *html.Node, sty *ResolvedStyle, out *[]inlineItem) {
	if sty == nil || sty.Display == cssDisplayNone {
		return
	}

	start := len(*out)
	ctx := e.resolveInlineTextCtx(node)

	if ctx.vertical {
		verticalCopy := *sty
		verticalCopy.WhiteSpace = cssWhiteSpaceNowrap
		e.collectWrappedTextPtr(node, &verticalCopy, out)

		for idx := start; idx < len(*out); idx++ {
			(*out)[idx].style = &verticalCopy
			(*out)[idx].noSplit = true
		}

		if !ctx.chromeApplies {
			return
		}

		e.markInlineChrome(node, out, start)

		return
	}

	switch {
	case ctx.atomic:
		// Keep padded/outlined inline labels together when they fit on
		// the next line. Splitting each word into a separate decorated
		// item produces a sequence of tiny pills and can strand the last
		// word on a new line even though the complete label fits.
		atomicCopy := *sty
		atomicCopy.WhiteSpace = cssWhiteSpaceNowrap
		e.collectWrappedTextPtr(node, &atomicCopy, out)
	case sty.WhiteSpace == cssWhiteSpacePre,
		sty.WhiteSpace == cssWhiteSpacePreWrap,
		sty.WhiteSpace == cssWhiteSpacePreLine:
		e.collectPreservingNewlines(node, sty, out)
	default:
		e.collectWrappedTextPtr(node, sty, out)
	}

	e.splitTextSpacingTrim(out, start)

	if !ctx.chromeApplies {
		return
	}

	e.markInlineChrome(node, out, start)
}

func isVerticalWritingMode(mode string) bool {
	return mode == writingModeVerticalRL || mode == writingModeVerticalLR
}

// collectPreservingNewlines splits on newlines for pre / pre-wrap / pre-line.
// pre keeps each line as one unbreakable run; pre-wrap preserves spaces and
// wraps; pre-line collapses spaces, preserves newlines, and wraps.
func (e *engine) collectPreservingNewlines(node *html.Node, sty *ResolvedStyle, out *[]inlineItem) {
	text := node.Text
	collapse := sty.WhiteSpace == cssWhiteSpacePreLine
	wrap := sty.WhiteSpace != cssWhiteSpacePre
	leadBreak, trailBreak := false, false

	if wordSpaceReplacement(sty) != 0 && strings.ContainsRune(text, wordSpaceZWSP) {
		leadBreak, trailBreak = e.wordSpaceBreakNeighbors(node)
	}

	for start := 0; ; {
		end := strings.IndexByte(text[start:], '\n')
		last := end < 0

		var line string
		if last {
			line = text[start:]
		} else {
			line = text[start : start+end]
		}

		// A newline is a forced break. A br beside the text node counts too.
		line = guardWordSpaceLine(line, sty, start > 0 || leadBreak, !last || trailBreak)
		e.emitWhiteSpaceLine(line, sty, collapse, wrap, out)

		if last {
			return
		}

		*out = append(*out, inlineItem{forceBreak: true})
		start += end + 1
	}
}

func (e *engine) emitWhiteSpaceLine(line string, style *ResolvedStyle, collapse, wrap bool, out *[]inlineItem) {
	if collapse {
		line = collapseWS(line)
	}

	if line == "" {
		return
	}

	if !wrap {
		*out = append(*out, e.textItem(line, style))

		return
	}

	if collapse {
		e.emitCollapsedWords(line, style, out)

		return
	}

	e.emitPreservedWrap(line, style, out)
}

func (e *engine) emitCollapsedWords(text string, style *ResolvedStyle, out *[]inlineItem) {
	wordStart := 0

	for wordStart < len(text) {
		for wordStart < len(text) && text[wordStart] == ' ' {
			wordStart++
		}

		if wordStart >= len(text) {
			break
		}

		wordEnd := wordStart
		for wordEnd < len(text) && text[wordEnd] != ' ' {
			wordEnd++
		}

		end := wordEnd
		if wordEnd < len(text) {
			end = wordEnd + 1
		}

		*out = append(*out, e.textItem(text[wordStart:end], style))
		wordStart = end
	}
}

func (e *engine) emitPreservedWrap(line string, style *ResolvedStyle, out *[]inlineItem) {
	idx := 0

	for idx < len(line) {
		if line[idx] == ' ' || line[idx] == '\t' {
			end := idx + 1
			for end < len(line) && (line[end] == ' ' || line[end] == '\t') {
				end++
			}

			*out = append(*out, e.textItem(line[idx:end], style))
			idx = end

			continue
		}

		end := idx + 1
		for end < len(line) && line[end] != ' ' && line[end] != '\t' {
			end++
		}

		*out = append(*out, e.textItem(line[idx:end], style))
		idx = end
	}
}

// collectWrappedText flattens a normal white-space text node into word items.
func (e *engine) collectWrappedText(node *html.Node, sty ResolvedStyle, out *[]inlineItem) {
	e.collectWrappedTextPtr(node, &sty, out)
}

// collectWrappedTextPtr is the pointer-based hot path used by inline
// collection. The value wrapper above preserves the external test hook;
// internal callers pass the already-resolved node style so the per-fragment
// loop pays no second map lookup and no copy.
func (e *engine) collectWrappedTextPtr(node *html.Node, sty *ResolvedStyle, out *[]inlineItem) {
	// Whitespace-only text nodes still separate adjacent inlines
	// (wiki "Cuba"+" "+"Spain" / pretty-printed newlines between
	// anchors). collapseWS would drop them. Skip only after a
	// replaced element so `<img>\n<span margin-left>` does not add
	// a space on top of the margin (TestLogoTitleGap).
	if !hasNonHTMLSpace(node.Text) {
		e.appendWhitespaceSeparator(node, sty, out)

		return
	}

	text := collapseWS(node.Text)
	if text == "" {
		return
	}

	text = e.guardWordSpaceEdges(node, text, sty)

	// white-space:nowrap — keep the run unbreakable (wiki .reference
	// cite markers in narrow table columns) while still preserving leading
	// and trailing inter-inline word separators.
	if sty.WhiteSpace == cssWhiteSpaceNowrap {
		text = strings.TrimLeft(text, " ")
		if needsLeadingSpace(node.Text, *out) && !isAttachPunct(text) {
			text = " " + text
		}

		*out = append(*out, e.textItem(text, sty))
		e.preserveTrailingGap(node, sty, out)

		return
	}

	startOut := len(*out)
	needLead := needsLeadingSpace(node.Text, *out)

	// Hoist run invariants out of the per-fragment loop: the line height
	// resolves the face on the normal path, and the vertical column width
	// does face math too. Every word shares sty, so hoisting the pure reads
	// changes no value.
	lineH := e.lineHeightOf(sty) * e.scale
	verticalRun := isVerticalWritingMode(sty.positioning().WritingMode)

	var vertW float64

	if verticalRun {
		vertW = verticalWritingColumnWidth(e, sty)
	}

	e.appendCollapsedWords(text, sty, lineH, vertW, verticalRun, needLead, startOut, out)

	// Preserve a trailing word-separator when the source text node
	// ended with whitespace (so "foo <b>bar</b>" keeps the gap).
	if len(*out) > startOut {
		e.preserveTrailingGap(node, sty, out)
	}
}

// appendWhitespaceSeparator keeps a whitespace-only text node as one space so
// adjacent inlines stay apart. A run right after a replaced element adds none.
func (e *engine) appendWhitespaceSeparator(node *html.Node, sty *ResolvedStyle, out *[]inlineItem) {
	if node.Text == "" {
		return
	}

	if len(*out) > 0 && (*out)[len(*out)-1].img && (*out)[len(*out)-1].blockBox == nil {
		return
	}

	*out = append(*out, e.textItem(" ", sty))
}

// needsLeadingSpace reports whether collapseWS stripped a separator that the
// previous item still needs.
func needsLeadingSpace(source string, out []inlineItem) bool {
	if source == "" || !isWSSpaceByte(source[0]) || len(out) == 0 {
		return false
	}

	prev := &out[len(out)-1]

	return !prev.forceBreak && !strings.HasSuffix(prev.text, " ")
}

// appendCollapsedWords appends one item per collapsed word. Substrings of text
// share the underlying bytes; inter-word spaces stay attached to the preceding
// word ("hello ", "world") so paint and justify see the same trailing-space
// convention as before.
func (e *engine) appendCollapsedWords(
	text string, sty *ResolvedStyle, lineH, vertW float64,
	verticalRun, needLead bool, startOut int, out *[]inlineItem,
) {
	wordStart := 0

	for wordStart < len(text) {
		wordStart = e.appendCollapsedWord(text, wordStart, sty, lineH, vertW, verticalRun, needLead, startOut, out)
	}
}

// appendCollapsedWord skips separators, appends the next word, and returns the
// offset after it.
func (e *engine) appendCollapsedWord(
	text string, wordStart int, sty *ResolvedStyle, lineH, vertW float64,
	verticalRun, needLead bool, startOut int, out *[]inlineItem,
) int {
	// Skip any residual spaces (collapseWS normally leaves single separators
	// only between words).
	for wordStart < len(text) && text[wordStart] == ' ' {
		wordStart++
	}

	if wordStart >= len(text) {
		return wordStart
	}

	wordEnd := wordStart
	for wordEnd < len(text) && text[wordEnd] != ' ' {
		wordEnd++
	}

	// Include one trailing space when another word follows.
	end := wordEnd
	if wordEnd < len(text) {
		end = wordEnd + 1
	}

	word := wordWithLeadSpace(text[wordStart:end], needLead, startOut, len(*out))

	*out = append(*out, e.wrappedWordItem(word, sty, lineH, vertW, verticalRun))

	return end
}

// wordWithLeadSpace re-introduces the separator collapseWS stripped when the
// run starts a line and the previous item does not already end with a space.
// Attaching punctuation stays glued to the previous word.
func wordWithLeadSpace(word string, needLead bool, startOut, outLen int) string {
	if startOut == outLen && needLead && !isAttachPunct(word) {
		return " " + word
	}

	return word
}

// isWSSpaceByte reports that b is one of the CSS white-space characters.
func isWSSpaceByte(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\r', '\f':
		return true
	}

	return false
}

// preserveTrailingGap keeps a trailing word separator when the source text
// node ended with whitespace. The appended space reuses the cached
// single-space advance instead of remeasuring the lengthened word: advances,
// letter-spacing, and word-spacing all decompose additively across the
// split, and the dropped adjacent pair carries no autospace gap while the
// ideograph gate is off. Autospace text keeps the full remeasure.
func (e *engine) preserveTrailingGap(node *html.Node, nodeStyle *ResolvedStyle, out *[]inlineItem) {
	if len(*out) == 0 || len(node.Text) == 0 {
		return
	}

	last := node.Text[len(node.Text)-1]
	if !isWSSpaceByte(last) {
		return
	}

	item := &(*out)[len(*out)-1]
	if strings.HasSuffix(item.text, " ") {
		return
	}

	item.text += " "

	if !autospaceIdeographAlpha(nodeStyle.inlineText().TextAutospace) {
		item.w += e.measureTextFace(" ", nodeStyle)

		return
	}

	item.w = e.inlineTextWidth(item.text, nodeStyle, item.chrome)
}

// collectInlineElement flattens one element node into inline items. The
// wrap-before/after/inside hooks (wrap_break.go) wrap the collection:
// wrap-before: line injects a forced break, avoid flags mark the boundary
// items, and wrap-inside: avoid groups the run when it fits one line.
func (e *engine) collectInlineElement(node *html.Node, sty *ResolvedStyle, out *[]inlineItem) {
	if sty == nil || sty.Display == cssDisplayNone {
		return
	}

	if wrapBreakLineBeforePtr(sty) {
		*out = append(*out, inlineItem{forceBreak: true})
	}

	start := len(*out)

	e.collectInlineElementInner(node, sty, out)

	// Fast path: without any wrap-before/after/inside property the hook
	// provably writes nothing, so the common table-cell path skips it.
	if hasWrapBreakPropsPtr(sty) {
		e.applyWrapBreakFlagsPtr(sty, *out, start)
	}

	if wrapBreakLineAfterPtr(sty) {
		*out = append(*out, inlineItem{forceBreak: true})
	}
}

// hasWrapBreakProps reports whether sty carries any css-text-4 lite wrap
// property. applyWrapBreakFlags only writes for avoid/avoid-line/line
// values, so an element without these properties skips the hook entirely.
func hasWrapBreakProps(sty ResolvedStyle) bool {
	return hasWrapBreakPropsPtr(&sty)
}

// hasWrapBreakPropsPtr is the pointer-based hook gate used by inline
// collection; the value wrapper above preserves the external test hook.
func hasWrapBreakPropsPtr(sty *ResolvedStyle) bool {
	if sty == nil {
		return false
	}

	return sty.inlineText().WrapBefore != "" || sty.inlineText().WrapAfter != "" || sty.inlineText().WrapInside != ""
}

func wrapBreakLineBeforePtr(sty *ResolvedStyle) bool {
	return sty != nil && sty.inlineText().WrapBefore == wrapBreakLine
}

func wrapBreakLineAfterPtr(sty *ResolvedStyle) bool {
	return sty != nil && sty.inlineText().WrapAfter == wrapBreakLine
}

// applyWrapBreakFlagsPtr marks the items one inline element contributed
// without copying the style record. It mirrors applyWrapBreakFlags in
// wrap_break.go field for field; that value-based entry point stays for
// external callers.
func (e *engine) applyWrapBreakFlagsPtr(sty *ResolvedStyle, items []inlineItem, start int) {
	if sty == nil || start >= len(items) {
		return
	}

	markWrapBoundaries(sty, items, start)

	if !wrapBreakAvoids(sty.inlineText().WrapInside) {
		return
	}

	if !e.wrapInsideGroupFits(items, start) {
		return
	}

	for idx := start; idx < len(items); idx++ {
		items[idx].avoidInside = true
	}
}

// markWrapBoundaries flags the first and last item when the element's
// wrap-before or wrap-after asks to avoid a break there.
func markWrapBoundaries(sty *ResolvedStyle, items []inlineItem, start int) {
	if wrapBreakAvoids(sty.inlineText().WrapBefore) && !items[start].forceBreak {
		items[start].avoidBefore = true
	}

	if wrapBreakAvoids(sty.inlineText().WrapAfter) && !items[len(items)-1].forceBreak {
		items[len(items)-1].avoidAfter = true
	}
}

// wrapBreakAvoids reports whether value is one of the css-text-4 avoid
// keywords the inline wrapper honours.
func wrapBreakAvoids(value string) bool {
	return value == wrapBreakAvoid || value == wrapBreakAvoidLine
}

// collectInlineElementInner is the unwrapped inline element collection (kept
// separate so the wrap-break hook cannot be skipped by an early return).
func (e *engine) collectInlineElementInner(node *html.Node, sty *ResolvedStyle, out *[]inlineItem) {
	if e.collectInlineAtomic(node, sty, out) {
		return
	}

	if sty.Display == cssDisplayInlineBlock || sty.Display == displayInlineFlex ||
		sty.Display == displayInlineGrid {
		e.collectInlineBlockItem(node, sty, out)

		return
	}

	if sty.Display == cssDisplayInline {
		e.collectInlineSpanPtr(node, sty, out)

		return
	}
	// block-level element inside inline context: lay out at a throwaway
	// offset, then shift its ops into the line when placed.
	opStart := len(e.ops)
	cblock := e.build(node, availWForInline(), 0, 0)
	opEnd := len(e.ops)

	if cblock != nil {
		*out = append(*out, inlineItem{
			img: true, w: cblock.w, h: cblock.height, style: e.stylePtr(node),
			blockBox: cblock, opStart: opStart, opEnd: opEnd,
		})
	}
}

// collectInlineAtomic flattens void and atomic elements (br, img, svg) plus
// ruby containers, reporting whether the node was consumed. A ruby element in
// an inline context pairs each rt/rtc run with its base run (see
// collectRubyElement); blockified ruby falls through to the block path.
func (e *engine) collectInlineAtomic(node *html.Node, sty *ResolvedStyle, out *[]inlineItem) bool {
	switch node.Name {
	case cssTagBR:
		*out = append(*out, inlineItem{forceBreak: true})
	case wordSpaceTagWBR:
		e.collectWbr(node, sty, out)
	case cssTagImg:
		e.collectImageItem(node, sty, out)
	case cssTagSVG:
		e.collectInlineSVGItem(node, *sty, out)
	case cssTagIframe:
		e.collectIframeItem(node, sty, out)
	case rubyElementName:
		if sty.Display != cssDisplayInline {
			return false
		}

		e.collectRubyElement(node, *sty, out)
	default:
		return false
	}

	return true
}

// collectImageItem flattens an <img> element into one inline item.
func (e *engine) collectImageItem(node *html.Node, sty *ResolvedStyle, out *[]inlineItem) {
	// Measure only: emitInlineImage places the bitmap (and thumb separator).
	// buildImage still takes a value (layout_images.go, outside this change),
	// so one copy happens at this boundary; everything below uses the pointer.
	imgBox := e.buildImage(node, *sty, 0, 0, false)
	*out = append(*out, inlineItem{
		img:      true,
		thumbImg: e.thumbImageInsideFigure(node),
		imgRef:   imgBox.img,
		alt:      node.Attribute("alt"),
		w:        imgBox.w,
		h:        imgBox.height,
		style:    e.stylePtr(node),
		marginL:  e.scalePt(sty.MarginLeft),
		marginR:  e.scalePt(sty.MarginRight),
		marginT:  e.scalePt(sty.MarginTop),
		marginB:  e.scalePt(sty.MarginBottom),
		// Replaced elements rest their bottom margin edge on the baseline.
		marginBaseline: true,
	})
}

// collectInlineBlockItem lays out a display:inline-block element at its
// containing-block width and flattens it into one inline item.
func (e *engine) collectInlineBlockItem(node *html.Node, sty *ResolvedStyle, out *[]inlineItem) {
	avail := e.inlineBlockAvail(node, sty, e.inlineCBW)
	opStart := len(e.ops)
	cblock := e.build(node, avail, 0, 0)
	opEnd := len(e.ops)

	if cblock != nil {
		// An inline-block with no in-flow line boxes and no block children,
		// or one that clips its overflow, has its bottom margin edge as the
		// baseline; otherwise the bottom border edge approximates the last
		// in-flow baseline. A last in-flow child in a vertical writing mode
		// has no horizontal baseline to inherit, so Chrome also falls back to
		// the bottom margin edge (Chrome 143: case 13's vertical-lr/rl
		// containers).
		marginBaseline := cblock.firstBaseline == 0 && len(cblock.children) == 0
		if sty.Overflow != "" && sty.Overflow != visibleKeyword {
			marginBaseline = true
		}

		if !marginBaseline && cblock.firstBaseline == 0 {
			if last := e.lastInFlowBlockChild(node); last != nil &&
				isVerticalWritingMode(e.stylePtr(last).positioning().WritingMode) {
				marginBaseline = true
			}
		}

		*out = append(*out, inlineItem{
			img: true, w: cblock.w, h: cblock.height, style: e.stylePtr(node),
			blockBox: cblock, opStart: opStart, opEnd: opEnd,
			marginL: e.scalePt(sty.MarginLeft), marginR: e.scalePt(sty.MarginRight),
			marginT: e.scalePt(sty.MarginTop), marginB: e.scalePt(sty.MarginBottom),
			marginBaseline: marginBaseline,
		})
		e.noteInlineBaselineSource(&(*out)[len(*out)-1])
	}
}

// collectInlineSpan flattens a display:inline element (e.g. <a>), applying
// hrefs, pseudo-content and horizontal margins to the generated items.
func (e *engine) collectInlineSpan(node *html.Node, sty ResolvedStyle, out *[]inlineItem) {
	e.collectInlineSpanPtr(node, &sty, out)
}

// collectInlineSpanPtr is the pointer-based span collector used by inline
// collection. The value wrapper above preserves the ruby.go call site;
// internal callers pass the already-resolved element style.
func (e *engine) collectInlineSpanPtr(node *html.Node, sty *ResolvedStyle, out *[]inlineItem) {
	href := ""

	if node.Name == cssTagA {
		h := strings.TrimSpace(node.Attribute("href"))
		if isLinkHref(h) {
			href = h
		}
	}

	before := len(*out)

	e.appendPseudoItem(node, sty, pseudoBefore, out)

	for _, c := range node.Children {
		e.collectInlineNode(c, out)
	}

	e.appendPseudoItem(node, sty, pseudoAfter, out)

	// Horizontal margins on inline elements (e.g. .co { margin-left: 10px }
	// after a logo) apply to the first/last generated items.
	if before < len(*out) {
		(*out)[before].marginL += e.scalePt(sty.MarginLeft)
		(*out)[len(*out)-1].marginR += e.scalePt(sty.MarginRight)
	}

	if href != "" {
		for i := before; i < len(*out); i++ {
			(*out)[i].href = href
		}
	}

	// The element's own unicode-bidi value orders the items it collected,
	// including text in nested elements that declare no scope of their own.
	e.applyBidiScope(sty, *out, before)
}

// appendPseudoItem appends the ::before/::after pseudo content of node: an
// image item for url() content, otherwise a decorated text item.
func (e *engine) appendPseudoItem(node *html.Node, sty *ResolvedStyle, pseudo string, out *[]inlineItem) {
	// No content rule anywhere means neither probe can produce an item.
	if !e.hasPseudoContent() {
		return
	}

	if src := e.pseudoContentURL(node, pseudo); src != "" {
		if ref := e.resolveImage(src); ref != nil && ref.data != nil {
			e.appendPseudoImage(node, sty, pseudo, ref, out)

			return
		}
	} else if txt := e.pseudoContent(node, pseudo); txt != "" {
		item := e.textItem(txt, e.pseudoStyle(node, pseudo, *sty))
		e.enableInlineChrome(&item)
		*out = append(*out, item)
	}
}

// appendPseudoImage appends one url() pseudo-element image at its font-sized
// fallback dimensions when the image reports no size of its own.
func (e *engine) appendPseudoImage(
	node *html.Node, sty *ResolvedStyle, pseudo string, ref *imageRef, out *[]inlineItem,
) {
	pstyle := e.pseudoStyle(node, pseudo, *sty)
	imgW := e.scalePt(pxToPt(float64(ref.w)))
	imgH := e.scalePt(pxToPt(float64(ref.h)))

	if imgW <= 0 {
		imgW = e.scalePt(pstyle.FontSize)
	}

	if imgH <= 0 {
		imgH = e.scalePt(pstyle.FontSize)
	}

	*out = append(*out, inlineItem{
		img: true, imgRef: ref, w: imgW, h: imgH, style: pstyle,
	})
}

// inlineBlockAvail returns the containing-block width used to lay out an
// inline-block: specified width when present, otherwise shrink-to-fit capped
// at a generous max so auto-width badges size to their content.
func (e *engine) inlineBlockAvail(nodeN *html.Node, sty *ResolvedStyle, cbW float64) float64 {
	if sty.WidthPercent >= 0 {
		// Prefer the inline formatting-context width; fall back to viewport.
		if cbW > 0 {
			return cbW * sty.WidthPercent / percentDivisor
		}

		if e.opts.Width > 0 {
			return e.opts.Width * sty.WidthPercent / percentDivisor
		}
	}

	if sty.Width >= 0 {
		// buildBlock applies box-sizing to the specified width; pass enough
		// avail that auto-fill does not stretch a definite-width box.
		width := e.scalePt(sty.Width)
		if sty.geometry().BoxSizing != borderBox {
			width += e.scalePt(sty.PaddingLeft) + e.scalePt(sty.PaddingRight) +
				e.scalePt(sty.borders().BorderLeft.Width) + e.scalePt(sty.borders().BorderRight.Width)
		}

		return width + e.scalePt(sty.MarginLeft) + e.scalePt(sty.MarginRight)
	}

	if isInputCheckbox(nodeN) {
		return defaultCheckboxSize(e, *sty) + e.scalePt(sty.MarginLeft) + e.scalePt(sty.MarginRight)
	}

	if fieldW, ok := e.fieldSizingContentWidth(nodeN, sty); ok {
		return fieldW + e.scalePt(sty.MarginLeft) + e.scalePt(sty.MarginRight)
	}

	if isSizeContainer(sty) || containsSize(sty) {
		return e.containmentInlineBlockAvail(sty)
	}

	// measureCellContent already returns the max-content border-box width,
	// including horizontal padding and borders. Add only the outer margins;
	// adding the chrome again makes inline-block pills grow by a second set of
	// padding/border widths and leaves misleading empty space on the right.
	// An empty box measures 0 and stays 0 wide, matching Chrome.
	intr := e.measureCellContent(nodeN, sty) +
		e.scalePt(sty.MarginLeft) + e.scalePt(sty.MarginRight) +
		e.nestedBlockHChrome(nodeN)

	return intr
}

// containmentInlineBlockAvail is the size-containment width for an inline-block.
// contain-intrinsic-width/inline-size is an explicit intrinsic inner (content)
// size (CSS Sizing 4 section 5.2), so the used border-box width always adds the
// horizontal chrome regardless of box-sizing. This matches the block-axis
// consumer (flowChildren) and the float path (floatIntrinsicAvail), which both
// add padding and border around the intrinsic content size. Without an
// intrinsic width the box keeps its as-if-empty chrome-only size. Outer margins
// apply in every case; an empty box is 0 wide, matching Chrome.
func (e *engine) containmentInlineBlockAvail(sty *ResolvedStyle) float64 {
	chrome := e.scalePt(sty.PaddingLeft) + e.scalePt(sty.PaddingRight) +
		e.scalePt(sty.borders().BorderLeft.Width) + e.scalePt(sty.borders().BorderRight.Width)
	intr := chrome

	if intrinsicW := containmentIntrinsicWidth(sty); intrinsicW >= 0 {
		intr = e.scalePt(intrinsicW) + chrome
	}

	intr += e.scalePt(sty.MarginLeft) + e.scalePt(sty.MarginRight)

	return intr
}

// nestedBlockHChrome sums horizontal margin+padding+border of direct
// block-level children. measureCellContent walks their text but omits that
// chrome, which undersizes inline-block wrappers around margin demos
// (fixture-61 margin / margin-block / margin-inline).
func (e *engine) nestedBlockHChrome(node *html.Node) float64 {
	if node == nil {
		return 0
	}

	var sum float64

	for _, child := range node.Children {
		if child.Type != html.ElementNode {
			continue
		}

		childStyle := e.stylePtr(child)
		if childStyle == nil || !isCellBlockish(childStyle.Display) {
			continue
		}

		// A specified-width blockish child was already counted with its
		// margins by measureCellMinMax (specifiedBlockOuterWidth); adding the
		// chrome here doubled the wrapper width (case-13 inline-block).
		if countedBySpecifiedBlockMeasure(child, childStyle) {
			continue
		}

		sum += e.scalePt(childStyle.MarginLeft) + e.scalePt(childStyle.MarginRight) +
			e.scalePt(childStyle.PaddingLeft) + e.scalePt(childStyle.PaddingRight) +
			e.scalePt(childStyle.borders().BorderLeft.Width) + e.scalePt(childStyle.borders().BorderRight.Width)
	}

	return sum
}

// inlineMeasureWidth is a generous width for block-in-inline measurement.
func availWForInline() float64 { return inlineMeasureWidth }

func (e *engine) textItem(text string, style *ResolvedStyle) inlineItem {
	text = transformWordSpaceText(text, style)
	textWidth := e.measureTextFace(transformInlineText(text, style.inlineText().TextTransform), style)
	lineHeight := e.lineHeightOf(style) * e.scale

	if isVerticalWritingMode(style.positioning().WritingMode) {
		// In a vertical writing context the text advance runs along the
		// block axis. The inline line still occupies only one glyph-width
		// column; using the full measured string width here makes centered
		// labels shift left by half their length.
		textWidth = verticalWritingColumnWidth(e, style)
	}

	return inlineItem{
		text: text, style: style, w: textWidth, h: lineHeight,
	}
}

// wrappedWordItem builds one wrapped word item. It mirrors textItem exactly
// for the wrapped-word loop, with the run-invariant line height and vertical
// column width hoisted by the caller so the per-fragment loop pays no repeat
// face or writing-mode work.
func (e *engine) wrappedWordItem(word string, style *ResolvedStyle, lineH, vertW float64, vertical bool) inlineItem {
	word = transformWordSpaceText(word, style)

	advance := e.measureTextFace(transformInlineText(word, style.inlineText().TextTransform), style)
	if vertical {
		advance = vertW
	}

	return inlineItem{
		text: word, style: style, w: advance, h: lineH,
	}
}

func (e *engine) enableInlineChrome(item *inlineItem) {
	if item == nil || item.style == nil || item.forceBreak || item.chrome {
		return
	}

	item.chrome = true
	item.w += e.inlineChromeLeft(item.style) + e.inlineChromeRight(item.style)
	item.h += e.inlineChromeTop(item.style) + e.inlineChromeBottom(item.style)
}

func (e *engine) inlineTextWidth(text string, st *ResolvedStyle, chrome bool) float64 {
	w := e.measureTextFace(text, st)
	if chrome {
		w += e.inlineChromeLeft(st) + e.inlineChromeRight(st)
	}

	return w
}

func (e *engine) inlineChromeLeft(st *ResolvedStyle) float64 {
	return e.scalePt(st.PaddingLeft) + e.scalePt(st.borders().BorderLeft.Width)
}

func (e *engine) inlineChromeRight(st *ResolvedStyle) float64 {
	return e.scalePt(st.PaddingRight) + e.scalePt(st.borders().BorderRight.Width)
}

func (e *engine) inlineChromeTop(st *ResolvedStyle) float64 {
	return e.scalePt(st.PaddingTop) + e.scalePt(st.borders().BorderTop.Width)
}

func (e *engine) inlineChromeBottom(st *ResolvedStyle) float64 {
	return e.scalePt(st.PaddingBottom) + e.scalePt(st.borders().BorderBottom.Width)
}

// TransformInlineText applies CSS text-transform (uppercase, lowercase, capitalize).
func TransformInlineText(text, transform string) string {
	return transformInlineText(text, transform)
}

func transformInlineText(text, transform string) string {
	switch transform {
	case textTransformUppercase:
		return strings.ToUpper(text)
	case textTransformLowercase:
		return strings.ToLower(text)
	case textTransformCapitalize:
		return capitalizeInlineText(text)
	default:
		return text
	}
}

func capitalizeInlineText(text string) string {
	var out strings.Builder
	out.Grow(len(text))
	upperNext := true

	for _, r := range text {
		if unicode.IsLetter(r) {
			if upperNext {
				out.WriteString(strings.ToUpper(string(r)))
			} else {
				out.WriteRune(r)
			}
			upperNext = false

			continue
		}

		out.WriteRune(r)
		upperNext = unicode.IsSpace(r)
	}

	return out.String()
}

// squeezeInlineSpaces drops artificial space items that sit immediately before
// attaching punctuation (pretty-printed "</a>\n," → "Award ,") or that are
// redundant after a trailing space already on the previous item. Survivors
// are compacted in place; the surviving prefix is returned.
func squeezeInlineSpaces(items []inlineItem) []inlineItem {
	if len(items) < minInlinePairLen {
		return items
	}

	writeIdx := 0

	for i := range items {
		if dropSpaceItem(items, i, items[:writeIdx]) {
			continue // drop space before "," / ")" / "]" …
		}

		items[writeIdx] = items[i]
		writeIdx++
	}

	return items[:writeIdx]
}

// dropSpaceItem reports whether the pure-space item at items[i] should be
// dropped: before attaching punctuation or citation brackets, or after a
// trailing space already on the previous item.
func dropSpaceItem(items []inlineItem, idx int, out []inlineItem) bool {
	item := items[idx]
	if item.img || item.forceBreak || item.blockBox != nil {
		return false
	}

	if strings.TrimSpace(item.text) != "" {
		return false
	}
	// Pure space item.
	if dropBeforeNext(items, idx) {
		return true
	}

	if len(out) == 0 {
		return false
	}

	return strings.HasSuffix(out[len(out)-1].text, " ") // redundant double space
}

// dropBeforeNext reports that the space item at items[i] is followed by
// attaching punctuation or a citation bracket that should not be spaced.
func dropBeforeNext(items []inlineItem, i int) bool {
	if i+1 >= len(items) {
		return false
	}

	next := items[i+1]
	if !next.img && !next.forceBreak && isAttachPunct(next.text) {
		return true
	}

	return strings.HasPrefix(strings.TrimSpace(next.text), "[")
}

// isJustifyGapAfter reports whether CSS text-align:justify may expand after it.
// Only inter-word spaces stretch — not boundaries before punctuation or cites.
func isJustifyGapAfter(it inlineItem) bool {
	if it.img || it.forceBreak || it.blockBox != nil {
		return false
	}

	return strings.HasSuffix(it.text, " ")
}

// isAttachPunct is true for tokens that glue to the previous word (no leading space).
func isAttachPunct(cssSheet string) bool {
	cssSheet = strings.TrimSpace(cssSheet)
	if cssSheet == "" {
		return false
	}

	r, _ := utf8.DecodeRuneInString(cssSheet)
	if r == '\'' || r == '"' {
		// A straight quote closes the previous word only when the token is
		// nothing but closing marks ("'", '",'). A token such as 'b' or "x"
		// starts a quoted word and may begin a line.
		return strings.Trim(cssSheet, ",.;:!?)]}%'\"") == ""
	}

	switch r {
	case ',', '.', ';', ':', '!', '?', ')', ']', '}', '%',
		'\u201d' /* ” */, '\u2019' /* ’ */, '\u2013' /* – */, '\u2014': /* — */
		return true
	}

	return false
}

// noBreakBefore reports that a line break between prev and cur would split
// punctuation or a citation marker unnaturally.
func noBreakBefore(prev, cur inlineItem) bool {
	if cur.forceBreak || prev.forceBreak {
		return false
	}

	// A ruby annotation never starts a line without its base: glue it to the
	// previous item even on overflow, so the pair stays in one segment.
	if cur.rubyAnnot {
		return true
	}

	if isReplacedContent(prev) || isReplacedContent(cur) {
		return false
	}
	// Keep nowrap runs together (wiki .reference / .IPA pieces).
	if isNowrapCluster(prev, cur) {
		return true
	}

	count := strings.TrimSpace(cur.text)
	if count == "" {
		return false
	}
	// Do not start a line with closing/attach punctuation.
	if isAttachPunct(count) {
		return true
	}
	// Digits that continue a cite: "[" then "37" then "]".
	if digitCiteGlue(prev, cur) {
		return true
	}
	// Do not break after opening brackets / quotes.
	return endsWithOpenBracket(strings.TrimRight(prev.text, " "))
}

// digitCiteGlue reports that cur is a digit run continuing a citation begun
// on prev ("[" then "37" then "]").
func digitCiteGlue(prev, cur inlineItem) bool {
	if !isAllDigits(strings.TrimSpace(cur.text)) {
		return false
	}

	pt := strings.TrimSpace(prev.text)

	return strings.HasSuffix(pt, "[") || isAllDigits(pt)
}

// isReplacedContent reports that the item is a replaced or atomic inline
// (image or laid-out inline-block) rather than text.
func isReplacedContent(it inlineItem) bool {
	return it.img || it.blockBox != nil
}

// endsWithOpenBracket reports that s ends with an opening bracket or quote.
func endsWithOpenBracket(s string) bool {
	if s == "" {
		return false
	}

	r, size := utf8.DecodeLastRuneInString(s)
	switch r {
	case '[', '(', '{', '\u201c' /* “ */, '\u2018': /* ‘ */
		return true
	case '"', '\'':
		// A straight quote opens only when it starts the token or follows
		// space or an opening mark. After a letter it closes ('a'), and a
		// line may break after it.
		if size == len(s) {
			return true
		}

		before, _ := utf8.DecodeLastRuneInString(s[:len(s)-size])

		return unicode.IsSpace(before) || strings.ContainsRune("([{", before)
	}

	return false
}

func isAllDigits(cssSheet string) bool {
	if cssSheet == "" {
		return false
	}

	for i := range len(cssSheet) {
		if cssSheet[i] < '0' || cssSheet[i] > '9' {
			return false
		}
	}

	return true
}

// isAllWhitespace reports that s consists only of Unicode whitespace — the
// same emptiness test as strings.TrimSpace(s) == "" without the TrimSpace
// string header allocation.
func isAllWhitespace(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return false
		}
	}

	return true
}

// coalesceTextItems merges consecutive non-image text runs that share style
// and href so one text op paints the whole phrase. Each merged string is
// built once with a Builder (no per-merge string churn); items are compacted
// in place, returning the surviving prefix.
func (e *engine) coalesceTextItems(line []inlineItem) []inlineItem {
	if len(line) < minInlinePairLen {
		return line
	}

	var builder strings.Builder

	writeIdx := 0
	merged := false

	// prev is the last surviving item, line[writeIdx-1] once writeIdx > 0.
	var prev *inlineItem

	for i := range line {
		cur := line[i]
		mergeable := prev != nil &&
			!cur.img && !prev.img && !cur.forceBreak &&
			cur.href == prev.href &&
			cur.chrome == prev.chrome &&
			!(cur.sliceChrome && prev.sliceChrome && cur.decorID != prev.decorID) &&
			!cur.rubyAnnot && !prev.rubyAnnot &&
			sameInlineStyle(prev.style, cur.style)

		if mergeable {
			if !merged {
				merged = true

				builder.WriteString(prev.text)
			}

			builder.WriteString(cur.text)

			// first item keeps marginL; last item's marginR wins
			prev.w += cur.w
			if prev.chrome {
				// Each collected word includes its own inline padding/border in
				// w. A coalesced run paints one shared chrome box, so remove the
				// duplicate chrome: an edge both items still carry is counted
				// once, and the run keeps an edge when either item has it. A
				// slice cut may already have removed one or both.
				if !prev.noLeft && !cur.noLeft {
					prev.w -= e.inlineChromeLeft(prev.style)
				}

				if !prev.noRight && !cur.noRight {
					prev.w -= e.inlineChromeRight(prev.style)
				}

				prev.noLeft = prev.noLeft && cur.noLeft
				prev.noRight = prev.noRight && cur.noRight
			}

			prev.marginR = cur.marginR

			continue
		}

		if merged {
			prev.text = builder.String()
			builder.Reset()

			merged = false
		}

		line[writeIdx] = cur
		prev = &line[writeIdx]
		writeIdx++
	}

	if merged {
		prev.text = builder.String()
	}

	return line[:writeIdx]
}

// sameInlineStyle compares only the fields inline collection merges on. The
// generated styleInternEqual covers the full ResolvedStyle for interning, so a
// change here must not be folded into that generated function: a stricter
// comparison would split inline runs that paint identically.
//
// The run rotation (writing mode, text-orientation, text-combine-upright) and
// the decoration geometry (inset and the skip longhands) must stay in the
// comparison: a coalesced run paints with the surviving item's style, so
// merging items whose rotation or decoration differs would silently drop the
// second item's value.
func sameInlineStyle(acc, boxN *ResolvedStyle) bool {
	if acc == boxN {
		return true
	}

	if acc == nil || boxN == nil {
		return false
	}

	return acc.FontSize == boxN.FontSize &&
		acc.FontWeight == boxN.FontWeight &&
		acc.FontItalic == boxN.FontItalic &&
		acc.famHash == boxN.famHash &&
		acc.LineHeight == boxN.LineHeight &&
		acc.inlineText().TextTransform == boxN.inlineText().TextTransform &&
		acc.inlineText().LetterSpacing == boxN.inlineText().LetterSpacing &&
		acc.inlineText().WordSpacing == boxN.inlineText().WordSpacing &&
		acc.Visibility == boxN.Visibility &&
		acc.Color == boxN.Color &&
		acc.BGColor == boxN.BGColor &&
		acc.PaddingTop == boxN.PaddingTop && acc.PaddingRight == boxN.PaddingRight &&
		acc.PaddingBottom == boxN.PaddingBottom && acc.PaddingLeft == boxN.PaddingLeft &&
		acc.borders().BorderTop == boxN.borders().BorderTop && acc.borders().BorderRight == boxN.borders().BorderRight &&
		acc.borders().BorderBottom == boxN.borders().BorderBottom && acc.borders().BorderLeft == boxN.borders().BorderLeft &&
		acc.inlineText().TextDecoration == boxN.inlineText().TextDecoration &&
		acc.WhiteSpace == boxN.WhiteSpace &&
		acc.positioning().WritingMode == boxN.positioning().WritingMode &&
		acc.inlineText().TextOrientation == boxN.inlineText().TextOrientation &&
		acc.inlineText().TextCombineUpright == boxN.inlineText().TextCombineUpright &&
		acc.inlineText().TextDecorationInset == boxN.inlineText().TextDecorationInset &&
		acc.inlineText().TextDecorationSkip == boxN.inlineText().TextDecorationSkip &&
		acc.inlineText().TextDecorationSkipBox == boxN.inlineText().TextDecorationSkipBox &&
		acc.inlineText().TextDecorationSkipSelf == boxN.inlineText().TextDecorationSkipSelf &&
		acc.inlineText().TextDecorationSkipSpaces == boxN.inlineText().TextDecorationSkipSpaces &&
		acc.inlineText().TextDecorationSkipInk == boxN.inlineText().TextDecorationSkipInk &&
		acc.inlineText().VerticalAlign == boxN.inlineText().VerticalAlign &&
		acc.inlineText().VerticalAlignShift == boxN.inlineText().VerticalAlignShift &&
		acc.inlineText().InlineSizing == boxN.inlineText().InlineSizing
}

func borderPaint(side border) float64 {
	if side.PaintWidth > 0 {
		return side.PaintWidth
	}

	return side.Width
}

func collapseWS(src string) string {
	// Fast path: already a single-space-collapsed ASCII-friendly run with
	// no tab/newline/formfeed and no double spaces. Skip Builder entirely.
	if collapseWSNoop(src) {
		return strings.TrimRight(src, " ")
	}

	var boxNode strings.Builder

	boxNode.Grow(len(src))

	prevSpace := true

	for pos := 0; pos < len(src); {
		curByte := src[pos]
		// ASCII whitespace (HTML space set).
		if curByte == ' ' || curByte == '\t' || curByte == '\n' || curByte == '\r' || curByte == '\f' {
			if !prevSpace {
				boxNode.WriteByte(' ')

				prevSpace = true
			}

			pos++

			continue
		}
		// ASCII ink: WriteByte avoids utf8.AppendRune per character.
		if curByte < nonASCIIStart {
			boxNode.WriteByte(curByte)

			prevSpace = false
			pos++

			continue
		}
		// Multi-byte UTF-8: copy the full rune bytes without WriteRune→AppendRune.
		_, size := utf8.DecodeRuneInString(src[pos:])
		if size < 1 {
			size = 1
		}

		boxNode.WriteString(src[pos : pos+size])

		prevSpace = false
		pos += size
	}

	return strings.TrimRight(boxNode.String(), " ")
}

// collapseWSNoop reports that s needs no whitespace collapsing (only possible
// trailing spaces remain, handled by TrimRight).
func collapseWSNoop(s string) bool {
	prevSpace := false

	for i := range len(s) {
		c := s[i]
		if c == '\t' || c == '\n' || c == '\r' || c == '\f' {
			return false
		}

		if c == ' ' {
			if prevSpace {
				return false
			}

			prevSpace = true

			continue
		}

		prevSpace = false
	}

	return true
}
