package layout

import (
	"strings"
)

// Property names of the scroll group (CSS Scroll Snap, Overscroll, Overflow,
// Scroll Anchoring, and Scrollbars). The engine parses, validates, expands
// shorthands, resolves inheritance (scrollbar-color), and exports computed
// text on Box.Declared for hosts.
const (
	declPropOverflowAnchor          = "overflow-anchor"
	declPropOverscrollBehavior      = "overscroll-behavior"
	declPropOverscrollBehaviorBlock = "overscroll-behavior-block"
	declPropOverscrollBehaviorInl   = "overscroll-behavior-inline"
	declPropOverscrollBehaviorX     = "overscroll-behavior-x"
	declPropOverscrollBehaviorY     = "overscroll-behavior-y"
	declPropScrollAxisLock          = "scroll-axis-lock"
	declPropScrollBehavior          = "scroll-behavior"
	declPropScrollInitialTarget     = "scroll-initial-target"
	declPropScrollMarkerGroup       = "scroll-marker-group"
	declPropScrollMarginBlock       = "scroll-margin-block"
	declPropScrollMarginBlockEnd    = "scroll-margin-block-end"
	declPropScrollMarginBlockStart  = "scroll-margin-block-start"
	declPropScrollMarginInline      = "scroll-margin-inline"
	declPropScrollMarginInlineEnd   = "scroll-margin-inline-end"
	declPropScrollMarginInlineStart = "scroll-margin-inline-start"
	declPropScrollPadding           = "scroll-padding"
	declPropScrollPaddingBlock      = "scroll-padding-block"
	declPropScrollPaddingBlockEnd   = "scroll-padding-block-end"
	declPropScrollPaddingBlockStart = "scroll-padding-block-start"
	declPropScrollPaddingBottom     = "scroll-padding-bottom"
	declPropScrollPaddingInline     = "scroll-padding-inline"
	declPropScrollPaddingInlineEnd  = "scroll-padding-inline-end"
	declPropScrollPaddingInlineSt   = "scroll-padding-inline-start"
	declPropScrollPaddingLeft       = "scroll-padding-left"
	declPropScrollPaddingRight      = "scroll-padding-right"
	declPropScrollPaddingTop        = "scroll-padding-top"
	declPropScrollSnapAlign         = "scroll-snap-align"
	declPropScrollSnapStop          = "scroll-snap-stop"
	declPropScrollSnapType          = "scroll-snap-type"
	declPropScrollTargetGroup       = "scroll-target-group"
	declPropScrollbarColor          = "scrollbar-color"
	declPropScrollbarGutter         = "scrollbar-gutter"
	declPropScrollbarWidth          = "scrollbar-width"
)

// declaredGroupScroll names the scroll declared group.
const declaredGroupScroll = "scroll"

// declaredScrollNames lists all 34 stored scroll properties.
func declaredScrollNames() []string {
	return []string{
		declPropOverflowAnchor,
		declPropOverscrollBehavior, declPropOverscrollBehaviorBlock, declPropOverscrollBehaviorInl,
		declPropOverscrollBehaviorX, declPropOverscrollBehaviorY,
		declPropScrollAxisLock, declPropScrollBehavior, declPropScrollInitialTarget, declPropScrollMarkerGroup,
		declPropScrollMarginBlock, declPropScrollMarginBlockEnd, declPropScrollMarginBlockStart,
		declPropScrollMarginInline, declPropScrollMarginInlineEnd, declPropScrollMarginInlineStart,
		declPropScrollPadding, declPropScrollPaddingBlock, declPropScrollPaddingBlockEnd,
		declPropScrollPaddingBlockStart, declPropScrollPaddingBottom, declPropScrollPaddingInline,
		declPropScrollPaddingInlineEnd, declPropScrollPaddingInlineSt, declPropScrollPaddingLeft,
		declPropScrollPaddingRight, declPropScrollPaddingTop,
		declPropScrollSnapAlign, declPropScrollSnapStop, declPropScrollSnapType, declPropScrollTargetGroup,
		declPropScrollbarColor, declPropScrollbarGutter, declPropScrollbarWidth,
	}
}

// declaredScrollInheritedNames lists the inherited scroll properties.
// Per CSS Scrollbars 1, only scrollbar-color inherits.
func declaredScrollInheritedNames() []string {
	return []string{declPropScrollbarColor}
}

// declaredScrollInherits reports whether a scroll property inherits by default.
func declaredScrollInherits(prop string) bool {
	return prop == declPropScrollbarColor
}

// declaredScrollProp reports whether prop belongs to the scroll group.
func declaredScrollProp(prop string) bool {
	return declaredScrollField(&emptyDeclaredStyle, prop) != nil
}

// declaredScrollField returns the stored field of a scroll property, or nil.
func declaredScrollField(store *declaredStyle, prop string) *string {
	if field := declaredScrollField1(store, prop); field != nil {
		return field
	}

	if field := declaredScrollField2(store, prop); field != nil {
		return field
	}

	return declaredScrollField3(store, prop)
}

func declaredScrollField1(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropOverflowAnchor:
		return &store.OverflowAnchor
	case declPropOverscrollBehavior:
		return &store.OverscrollBehavior
	case declPropOverscrollBehaviorBlock:
		return &store.OverscrollBehaviorBlock
	case declPropOverscrollBehaviorInl:
		return &store.OverscrollBehaviorInline
	case declPropOverscrollBehaviorX:
		return &store.OverscrollBehaviorX
	case declPropOverscrollBehaviorY:
		return &store.OverscrollBehaviorY
	case declPropScrollAxisLock:
		return &store.ScrollAxisLock
	case declPropScrollBehavior:
		return &store.ScrollBehavior
	case declPropScrollInitialTarget:
		return &store.ScrollInitialTarget
	case declPropScrollMarkerGroup:
		return &store.ScrollMarkerGroup
	case declPropScrollMarginBlock:
		return &store.ScrollMarginBlock
	case declPropScrollMarginBlockEnd:
		return &store.ScrollMarginBlockEnd
	}

	return nil
}

func declaredScrollField2(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropScrollMarginBlockStart:
		return &store.ScrollMarginBlockStart
	case declPropScrollMarginInline:
		return &store.ScrollMarginInline
	case declPropScrollMarginInlineEnd:
		return &store.ScrollMarginInlineEnd
	case declPropScrollMarginInlineStart:
		return &store.ScrollMarginInlineStart
	case declPropScrollPadding:
		return &store.ScrollPadding
	case declPropScrollPaddingBlock:
		return &store.ScrollPaddingBlock
	case declPropScrollPaddingBlockEnd:
		return &store.ScrollPaddingBlockEnd
	case declPropScrollPaddingBlockStart:
		return &store.ScrollPaddingBlockStart
	case declPropScrollPaddingBottom:
		return &store.ScrollPaddingBottom
	case declPropScrollPaddingInline:
		return &store.ScrollPaddingInline
	case declPropScrollPaddingInlineEnd:
		return &store.ScrollPaddingInlineEnd
	case declPropScrollPaddingInlineSt:
		return &store.ScrollPaddingInlineStart
	}

	return nil
}

func declaredScrollField3(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropScrollPaddingLeft:
		return &store.ScrollPaddingLeft
	case declPropScrollPaddingRight:
		return &store.ScrollPaddingRight
	case declPropScrollPaddingTop:
		return &store.ScrollPaddingTop
	case declPropScrollSnapAlign:
		return &store.ScrollSnapAlign
	case declPropScrollSnapStop:
		return &store.ScrollSnapStop
	case declPropScrollSnapType:
		return &store.ScrollSnapType
	case declPropScrollTargetGroup:
		return &store.ScrollTargetGroup
	case declPropScrollbarColor:
		return &store.ScrollbarColor
	case declPropScrollbarGutter:
		return &store.ScrollbarGutter
	case declPropScrollbarWidth:
		return &store.ScrollbarWidth
	}

	return nil
}

// normalizeScrollDeclared validates and normalizes one scroll group property.
func normalizeScrollDeclared(prop, value string) (string, bool) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "", false
	}

	switch prop {
	case declPropOverflowAnchor, declPropScrollAxisLock:
		return navOneKeyword(text, []string{"auto", "none"})
	case declPropOverscrollBehavior:
		return normalizeOverscrollShorthand(text)
	case declPropOverscrollBehaviorBlock, declPropOverscrollBehaviorInl,
		declPropOverscrollBehaviorX, declPropOverscrollBehaviorY:
		return navOneKeyword(text, []string{"contain", "none", "auto", "chain"})
	case declPropScrollBehavior:
		return navOneKeyword(text, []string{"auto", "smooth"})
	case declPropScrollInitialTarget:
		return navOneKeyword(text, []string{"none", "nearest"})
	case declPropScrollMarkerGroup:
		return normalizeScrollMarkerGroup(text)
	case declPropScrollMarginBlock, declPropScrollMarginInline:
		return normalizeSignedLengthList(text, 2)
	case declPropScrollMarginBlockStart, declPropScrollMarginBlockEnd,
		declPropScrollMarginInlineStart, declPropScrollMarginInlineEnd:
		return normalizeSignedLengthToken(text)
	case declPropScrollPadding:
		return normalizeScrollPaddingList(text, 4)
	case declPropScrollPaddingBlock, declPropScrollPaddingInline:
		return normalizeScrollPaddingList(text, 2)
	case declPropScrollPaddingBlockStart, declPropScrollPaddingBlockEnd,
		declPropScrollPaddingInlineSt, declPropScrollPaddingInlineEnd,
		declPropScrollPaddingTop, declPropScrollPaddingRight,
		declPropScrollPaddingBottom, declPropScrollPaddingLeft:
		return normalizeScrollPaddingToken(text)
	case declPropScrollSnapAlign:
		return normalizeScrollSnapAlign(text)
	case declPropScrollSnapStop:
		return navOneKeyword(text, []string{"normal", "always"})
	case declPropScrollSnapType:
		return normalizeScrollSnapType(text)
	case declPropScrollTargetGroup:
		return navOneKeyword(text, []string{"none", "auto"})
	case declPropScrollbarColor:
		return normalizeScrollbarColor(text)
	case declPropScrollbarGutter:
		return normalizeScrollbarGutter(text)
	case declPropScrollbarWidth:
		return navOneKeyword(text, []string{"auto", "thin", "none"})
	}

	return "", false
}

// applyScrollShorthand expands overscroll-behavior, scroll-margin-block/inline,
// and scroll-padding/block/inline into their longhands.
func applyScrollShorthand(style *ResolvedStyle, prop, value string, parent *ResolvedStyle, hasParent bool) {
	keyword := strings.ToLower(strings.TrimSpace(value))

	switch prop {
	case declPropOverscrollBehavior:
		if cssWideKeyword(keyword) {
			applyDeclaredProps(style, declPropOverscrollBehaviorX, keyword, parent, hasParent)
			applyDeclaredProps(style, declPropOverscrollBehaviorY, keyword, parent, hasParent)

			return
		}

		norm, ok := normalizeOverscrollShorthand(strings.TrimSpace(value))
		if !ok {
			return
		}

		fields := strings.Fields(norm)
		store := style.ensureDeclared()
		store.OverscrollBehaviorX = fields[0]
		store.OverscrollBehaviorY = fields[len(fields)-1]
	case declPropScrollMarginBlock:
		applyScrollPairShorthand(style, value, parent, hasParent, declPropScrollMarginBlockStart, declPropScrollMarginBlockEnd, true)
	case declPropScrollMarginInline:
		applyScrollPairShorthand(style, value, parent, hasParent, declPropScrollMarginInlineStart, declPropScrollMarginInlineEnd, true)
	case declPropScrollPaddingBlock:
		applyScrollPairShorthand(style, value, parent, hasParent, declPropScrollPaddingBlockStart, declPropScrollPaddingBlockEnd, false)
	case declPropScrollPaddingInline:
		applyScrollPairShorthand(style, value, parent, hasParent, declPropScrollPaddingInlineSt, declPropScrollPaddingInlineEnd, false)
	case declPropScrollPadding:
		if cssWideKeyword(keyword) {
			for _, lp := range []string{
				declPropScrollPaddingTop, declPropScrollPaddingRight,
				declPropScrollPaddingBottom, declPropScrollPaddingLeft,
			} {
				applyDeclaredProps(style, lp, keyword, parent, hasParent)
			}

			return
		}

		norm, ok := normalizeScrollPaddingList(strings.TrimSpace(value), 4)
		if !ok {
			return
		}

		t, r, b, l := expandFourSides(strings.Fields(norm))
		store := style.ensureDeclared()
		store.ScrollPaddingTop = t
		store.ScrollPaddingRight = r
		store.ScrollPaddingBottom = b
		store.ScrollPaddingLeft = l
	}
}

func applyScrollPairShorthand(
	style *ResolvedStyle, value string, parent *ResolvedStyle, hasParent bool,
	startProp, endProp string, isMargin bool,
) {
	keyword := strings.ToLower(strings.TrimSpace(value))
	if cssWideKeyword(keyword) {
		applyDeclaredProps(style, startProp, keyword, parent, hasParent)
		applyDeclaredProps(style, endProp, keyword, parent, hasParent)

		return
	}

	var norm string
	var ok bool

	if isMargin {
		norm, ok = normalizeSignedLengthList(strings.TrimSpace(value), 2)
	} else {
		norm, ok = normalizeScrollPaddingList(strings.TrimSpace(value), 2)
	}

	if !ok {
		return
	}

	fields := strings.Fields(norm)
	store := style.ensureDeclared()
	*declaredField(store, startProp) = fields[0]
	*declaredField(store, endProp) = fields[len(fields)-1]
}

func expandFourSides(fields []string) (string, string, string, string) {
	switch len(fields) {
	case 1:
		return fields[0], fields[0], fields[0], fields[0]
	case 2:
		return fields[0], fields[1], fields[0], fields[1]
	case 3:
		return fields[0], fields[1], fields[2], fields[1]
	default:
		return fields[0], fields[1], fields[2], fields[3]
	}
}

func normalizeOverscrollShorthand(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 0 || len(fields) > 2 {
		return "", false
	}

	for _, tok := range fields {
		if !isOneOf(tok, "contain", "none", "auto", "chain") {
			return "", false
		}
	}

	return strings.Join(fields, " "), true
}

func normalizeScrollMarkerGroup(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 0 || len(fields) > 2 {
		return "", false
	}

	if len(fields) == 1 && fields[0] == "none" {
		return "none", true
	}

	var pos, mode string

	for _, tok := range fields {
		switch {
		case isOneOf(tok, "before", "after") && pos == "":
			pos = tok
		case isOneOf(tok, "links", "tabs") && mode == "":
			mode = tok
		default:
			return "", false
		}
	}

	switch {
	case pos != "" && mode != "":
		return pos + " " + mode, true
	case pos != "":
		return pos, true
	case mode != "":
		return mode, true
	}

	return "", false
}

func normalizeSignedLengthToken(token string) (string, bool) {
	if strings.ContainsAny(token, " \t") {
		return "", false
	}

	number, unit, ok := shapesNumberUnit(token)
	if !ok || unit == "%" {
		return "", false
	}

	if unit == "" {
		return "0", number == 0
	}

	if !shapesLengthUnit(unit) {
		return "", false
	}

	return strings.ToLower(token), true
}

func normalizeSignedLengthList(text string, maxCount int) (string, bool) {
	fields := strings.Fields(text)
	if len(fields) == 0 || len(fields) > maxCount {
		return "", false
	}

	out := make([]string, 0, len(fields))

	for _, tok := range fields {
		norm, ok := normalizeSignedLengthToken(tok)
		if !ok {
			return "", false
		}

		out = append(out, norm)
	}

	return strings.Join(out, " "), true
}

func normalizeScrollPaddingToken(token string) (string, bool) {
	if strings.ContainsAny(token, " \t") {
		return "", false
	}

	if strings.EqualFold(token, "auto") {
		return "auto", true
	}

	number, unit, ok := shapesNumberUnit(token)
	if !ok || number < 0 {
		return "", false
	}

	if unit == "" {
		return "0", number == 0
	}

	if unit != "%" && !shapesLengthUnit(unit) {
		return "", false
	}

	return strings.ToLower(token), true
}

func normalizeScrollPaddingList(text string, maxCount int) (string, bool) {
	fields := strings.Fields(text)
	if len(fields) == 0 || len(fields) > maxCount {
		return "", false
	}

	out := make([]string, 0, len(fields))

	for _, tok := range fields {
		norm, ok := normalizeScrollPaddingToken(tok)
		if !ok {
			return "", false
		}

		out = append(out, norm)
	}

	return strings.Join(out, " "), true
}

func normalizeScrollSnapAlign(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 0 || len(fields) > 2 {
		return "", false
	}

	for _, tok := range fields {
		if !isOneOf(tok, "none", "start", "end", "center") {
			return "", false
		}
	}

	return strings.Join(fields, " "), true
}

func normalizeScrollSnapType(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 0 || len(fields) > 2 {
		return "", false
	}

	if len(fields) == 1 && fields[0] == "none" {
		return "none", true
	}

	if !isOneOf(fields[0], "x", "y", "block", "inline", "both", "pair") {
		return "", false
	}

	if len(fields) == 2 && !isOneOf(fields[1], "mandatory", "proximity") {
		return "", false
	}

	return strings.Join(fields, " "), true
}

func normalizeScrollbarColor(text string) (string, bool) {
	if strings.EqualFold(text, "auto") {
		return "auto", true
	}

	toks := splitTop(text)
	if len(toks) != 2 {
		return "", false
	}

	c1, ok1 := svgPaintColorText(toks[0])
	c2, ok2 := svgPaintColorText(toks[1])
	if !ok1 || !ok2 {
		return "", false
	}

	return c1 + " " + c2, true
}

func normalizeScrollbarGutter(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 0 || len(fields) > 2 {
		return "", false
	}

	if len(fields) == 1 && fields[0] == "auto" {
		return "auto", true
	}

	if len(fields) == 1 && fields[0] == "stable" {
		return "stable", true
	}

	if len(fields) == 2 && ((fields[0] == "stable" && fields[1] == "both-edges") ||
		(fields[0] == "both-edges" && fields[1] == "stable")) {
		return "stable both-edges", true
	}

	return "", false
}
