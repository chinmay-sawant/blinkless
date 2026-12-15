package layout

import (
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

const (
	// propPageBreakInside is the legacy name of break-inside.
	propPageBreakInside = "page-break-inside"
	// propBreakInside is the break-inside property name.
	propBreakInside         = "break-inside"
	borderRadiusValueCount  = 4
	borderRadiusPairCount   = 2
	borderRadiusTripleCount = 3
	twoTokens               = 2
	propMarginInlineStart   = "margin-inline-start"
	propMarginInlineEnd     = "margin-inline-end"
	propMarginBlockStart    = "margin-block-start"
	propMarginBlockEnd      = "margin-block-end"
	propPaddingInlineStart  = "padding-inline-start"
	propPaddingInlineEnd    = "padding-inline-end"
	propPaddingBlockStart   = "padding-block-start"
	propPaddingBlockEnd     = "padding-block-end"
	propBlockSize           = "block-size"
	propMinInlineSize       = "min-inline-size"
	propMaxInlineSize       = "max-inline-size"
	propMinBlockSize        = "min-block-size"
	propMaxBlockSize        = "max-block-size"

	gridRowStartProp    = "grid-row-start"
	gridColumnStartProp = "grid-column-start"

	insetTwoSideCount   = 2
	insetThreeSideCount = 3

	verticalAlignSubFactor        = 0.2
	verticalAlignSuperFactor      = 0.4
	verticalAlignLineHeightFactor = 1.2
	percentDivisor                = 100.0
)

func applyDisplayGroup(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	if applyDisplayFlowProps(style, prop, value) {
		return true
	}

	return applyDisplayEffectProps(style, prop, value)
}

// applyDisplayFlowProps owns the display/position/float/clear/box-sizing/
// writing-mode/overflow keyword properties.
func applyDisplayFlowProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "display":
		setDisplayKeyword(style, value)
	case "position":
		setPositionKeyword(style, value)
	case "float":
		setFloatKeyword(style, value)
	case clearKeyword:
		setClearKeyword(style, value)
	case webkitBoxSizingTarget:
		setBoxSizingKeyword(style, value)
	case "writing-mode":
		setWritingModeKeyword(style, value)
	case "direction":
		val := strings.ToLower(strings.TrimSpace(value))
		if val == cssDirectionLTR || val == cssDirectionRTL {
			style.editPositioning().Direction = val
		}
	case "overflow", "overflow-x", "overflow-y":
		setOverflowKeyword(style, prop, value)
	default:
		return false
	}

	return true
}

func setDisplayKeyword(style *ResolvedStyle, value string) {
	if !displayValueAccepted(value) {
		return
	}

	switch value {
	case "-webkit-box":
		// Legacy 2009 flexible box. Map to modern flex so remapped
		// -webkit-box-align/orient/pack/flex participate in layout.
		style.Display = displayFlex
		style.editFlex().IsWebkitBox = true
		style.WhiteSpace = cssWhiteSpaceNowrap
	case "-webkit-inline-box":
		style.Display = displayInlineFlex
		style.editFlex().IsWebkitBox = true
		style.WhiteSpace = cssWhiteSpaceNowrap
	default:
		style.Display = value
	}
}

func setPositionKeyword(style *ResolvedStyle, value string) {
	switch value {
	case positionStatic, "relative", "absolute", positionFixed, "sticky":
		style.Position = value
	}
}

func setFloatKeyword(style *ResolvedStyle, value string) {
	switch value {
	case floatLeft, floatRight, cssDisplayNone, footnoteFloatValue:
		style.Float = value
	}
}

func setClearKeyword(style *ResolvedStyle, value string) {
	switch value {
	case floatLeft, floatRight, clearBoth, cssDisplayNone:
		style.editPositioning().Clear = value
	}
}

func setBoxSizingKeyword(style *ResolvedStyle, value string) {
	switch value {
	case "content-box", borderBox:
		style.editGeometry().BoxSizing = value
	}
}

// setOverflowKeyword applies overflow on either axis; a non-visible overflow
// on an axis creates a sticky scrollport (CSS Position 3).
func setOverflowKeyword(style *ResolvedStyle, prop, value string) {
	overflow, ok := parseOverflowKeyword(value)
	if !ok {
		return
	}

	switch prop {
	case "overflow":
		style.Overflow = overflow
		style.editGeometry().OverflowX = overflow
		style.editGeometry().OverflowY = overflow
	case "overflow-x":
		style.editGeometry().OverflowX = overflow
		if overflow != visibleKeyword {
			style.Overflow = overflow
		}
	case "overflow-y":
		style.editGeometry().OverflowY = overflow
		if overflow != visibleKeyword {
			style.Overflow = overflow
		}
	}
}

func setWritingModeKeyword(style *ResolvedStyle, value string) {
	switch value {
	case writingModeHorizontalTB, writingModeVerticalRL, writingModeVerticalLR:
		style.editPositioning().WritingMode = value
	}
}

// applyDisplayEffectProps owns z-index, opacity, filter:opacity() and visibility.
func applyDisplayEffectProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "z-index":
		setZIndexValue(style, value)
	case "opacity":
		setOpacityValue(style, value)
	case "filter":
		setFilterValue(style, value)
	case "backdrop-filter":
		setBackdropFilterValue(style, value)
	case "visibility":
		setVisibilityValue(style, value)
	default:
		return false
	}

	return true
}

func setZIndexValue(style *ResolvedStyle, value string) {
	if value == overflowAuto {
		style.editPositioning().ZIndexSet = false
		style.editPositioning().ZIndex = 0
	} else if v, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
		style.editPositioning().ZIndex = v
		style.editPositioning().ZIndexSet = true
	}
}

func setOpacityValue(style *ResolvedStyle, value string) {
	if v, ok := parseOpacityValue(value); ok {
		style.Opacity = v
	}
}

func setFilterValue(style *ResolvedStyle, value string) {
	if !validFilterListValue(value) {
		return
	}
	style.editEffects().Filter = value
	if v, ok := parseFilterOpacity(value); ok {
		style.Opacity *= v
	}
}

func setVisibilityValue(style *ResolvedStyle, value string) {
	switch value {
	case visibleKeyword, overflowHidden, borderCollapseValue:
		style.Visibility = value
	}
}

// applyPositionGroup handles the top/right/bottom/left offsets.
func applyPositionGroup(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	if applyLogicalInset(style, prop, value, fsize, ctx) {
		return true
	}

	if applyAnchorInset(style, prop, value) {
		return true
	}

	switch prop {
	case cssVerticalAlignTop:
		positioning := style.editPositioning()
		positioning.AnchorTop = ""
		setInsetSide(positioning, posSideTop, value, fsize, ctx.viewportH)
	case floatRight:
		positioning := style.editPositioning()
		positioning.AnchorRight = ""
		setInsetSide(positioning, posSideRight, value, fsize, ctx.viewportW)
	case cssVerticalAlignBottom:
		positioning := style.editPositioning()
		positioning.AnchorBottom = ""
		setInsetSide(positioning, posSideBottom, value, fsize, ctx.viewportH)
	case floatLeft:
		positioning := style.editPositioning()
		positioning.AnchorLeft = ""
		setInsetSide(positioning, posSideLeft, value, fsize, ctx.viewportW)
	default:
		return false
	}

	return true
}

// applyFlexGroup handles flex layout props and the gap family.
func applyFlexGroup(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	switch prop {
	case gapKeyword, propRowGap, propColumnGap, "grid-gap", "grid-row-gap", "grid-column-gap":
		return applyGapProps(style, prop, value, fsize, ctx)
	case webkitFlexDirectionTarget, webkitFlexWrapTarget, webkitJustifyContentTarget, webkitAlignItemsTarget,
		webkitAlignContentTarget, webkitAlignSelfTarget, "justify-items", "justify-self",
		"flex-flow", propPlaceContent, propPlaceItems, propPlaceSelf:
		return applyFlexAlignmentProps(style, prop, value)
	case flexKeyword, webkitFlexGrowTarget, webkitFlexShrinkTarget, webkitFlexBasisTarget, webkitOrderTarget:
		return applyFlexBasisProps(style, prop, value, fsize, ctx)
	default:
		return false
	}
}

// applyFlexAlignmentProps owns the flex/grid alignment keywords.
func applyFlexAlignmentProps(style *ResolvedStyle, prop, value string) bool {
	if applyPlaceAndFlowShorthands(style, prop, value) {
		return true
	}

	return applyFlexKeywordProps(style, prop, value)
}

func applyFlexKeywordProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "flex-direction":
		setFlexDirectionValue(style, value)
	case "flex-wrap":
		setFlexWrapValue(style, value)
	case "justify-content":
		setJustifyContentValue(style, value)
	case "align-items":
		setAlignItemsValue(style, value)
	case "align-content":
		setAlignContentValue(style, value)
	case "align-self":
		setAlignSelfValue(style, value)
	case "justify-items":
		setJustifyItemsValue(style, value)
	case "justify-self":
		setJustifySelfValue(style, value)
	default:
		return false
	}

	return true
}

func applyPlaceAndFlowShorthands(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "flex-flow":
		parseFlexFlow(style, value)
	case propPlaceContent:
		parsePlaceContent(style, value)
	case propPlaceItems:
		parsePlaceItems(style, value)
	case propPlaceSelf:
		parsePlaceSelf(style, value)
	default:
		return false
	}

	return true
}

func setFlexDirectionValue(style *ResolvedStyle, value string) {
	switch value {
	case fxRow, fxCol, fxRowRev, fxColRev:
		style.editFlex().FlexDirection = value
	}
}

func setFlexWrapValue(style *ResolvedStyle, value string) {
	if value == cssWhiteSpaceNowrap || value == fxWrap || value == fxWrapRev {
		style.editFlex().FlexWrap = value
	}
}

func setJustifyContentValue(style *ResolvedStyle, value string) {
	switch value {
	case flexStartKeyword, fxFlexEnd, fxCenter, fxBetween, fxAround, fxEvenly, fxStart, fxEnd:
		style.editFlex().JustifyContent = value
	}
}

func setAlignItemsValue(style *ResolvedStyle, value string) {
	switch value {
	case fxStretch, flexStartKeyword, fxFlexEnd, fxCenter, fxStart, fxEnd, baselineName:
		style.editFlex().AlignItems = value
	}
}

func setAlignContentValue(style *ResolvedStyle, value string) {
	switch value {
	case flexStartKeyword, fxFlexEnd, fxCenter, fxBetween, fxAround,
		fxEvenly, fxStretch, fxStart, fxEnd:
		style.editFlex().AlignContent = value
	}
}

func setAlignSelfValue(style *ResolvedStyle, value string) {
	switch value {
	case overflowAuto, fxStretch, flexStartKeyword, fxFlexEnd, fxCenter, fxStart, fxEnd, baselineName:
		style.editFlex().AlignSelf = value
	}
}

func setJustifyItemsValue(style *ResolvedStyle, value string) {
	switch value {
	case fxStretch, fxStart, fxEnd, fxCenter, flexStartKeyword, fxFlexEnd:
		style.editFlex().JustifyItems = value
	}
}

func setJustifySelfValue(style *ResolvedStyle, value string) {
	switch value {
	case overflowAuto, fxStretch, fxStart, fxEnd, fxCenter, flexStartKeyword, fxFlexEnd:
		style.editFlex().JustifySelf = value
	}
}

// applyFlexBasisProps owns the flex shorthand, grow/shrink/basis and order.
func applyFlexBasisProps(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case flexKeyword:
		parseFlexShorthand(style, value, fsize, ctx.viewportW)
	case "flex-grow":
		setFlexGrowValue(style, value)
	case "flex-shrink":
		setFlexShrinkValue(style, value)
	case "flex-basis":
		setFlexBasisValue(style, value, fsize, ctx.viewportW)
	case "order":
		setFlexOrderValue(style, value)
	default:
		return false
	}

	return true
}

func setFlexGrowValue(style *ResolvedStyle, value string) {
	if v, ok := parseFiniteFactor(value); ok {
		style.editFlex().FlexGrow = v
	}
}

func setFlexShrinkValue(style *ResolvedStyle, value string) {
	if v, ok := parseFiniteFactor(value); ok {
		style.editFlex().FlexShrink = v
	}
}

func setFlexBasisValue(style *ResolvedStyle, value string, fsize, viewportW float64) {
	if value == overflowAuto {
		style.editFlex().FlexBasis = -1
		style.editFlex().FlexBasisPercent = -1
	} else if v, unit, ok := css.ParseLength(value); ok && unit == "%" {
		style.editFlex().FlexBasisPercent = v
		style.editFlex().FlexBasis = -1
	} else if v, ok := lengthBox(value, fsize, viewportW, overflowAuto); ok {
		style.editFlex().FlexBasis = v
		style.editFlex().FlexBasisPercent = -1
	}
}

func setFlexOrderValue(style *ResolvedStyle, value string) {
	if v, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
		style.editFlex().FlexOrder = v
	}
}

// applyGridGroup handles grid template/placement props.
func applyGridGroup(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	if applyGridTemplateProps(style, prop, value) {
		return true
	}

	return applyGridPlacementProps(style, prop, value)
}

func applyGridTemplateProps(style *ResolvedStyle, prop, value string) bool {
	if applyGridTemplateCoreProps(style, prop, value) {
		return true
	}

	return applyGridTemplateAutoProps(style, prop, value)
}

func applyGridTemplateCoreProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "grid-template-columns":
		style.editGrid().GridTemplateColumns = value
	case "grid-template-rows":
		style.editGrid().GridTemplateRows = value
	case "grid-template-areas":
		style.editGrid().GridTemplateAreas = value
	case "grid-area":
		parseGridArea(style, value)
	default:
		return false
	}

	return true
}

func applyGridTemplateAutoProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "grid-auto-flow":
		style.editGrid().GridAutoFlow = parseGridAutoFlowValue(value)
	case "grid-auto-columns":
		style.editGrid().GridAutoColumns = strings.TrimSpace(value)
	case "grid-auto-rows":
		style.editGrid().GridAutoRows = strings.TrimSpace(value)
	case "grid-template":
		parseGridTemplateShorthand(style, value)
	case "grid":
		parseGridShorthand(style, value)
	default:
		return false
	}

	return true
}

func applyGridPlacementProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "grid-column":
		parseGridColumn(style, value)
	case gridColumnStartProp:
		setGridStartIndex(style, gridColumnStartProp, value)
	case "grid-column-end":
		applyGridEndOnly(style, false, value)
	case "grid-row":
		parseGridRow(style, value)
	case gridRowStartProp:
		setGridStartIndex(style, gridRowStartProp, value)
	case "grid-row-end":
		applyGridEndOnly(style, true, value)
	default:
		return false
	}

	return true
}

func setGridStartValue(style *ResolvedStyle, prop string, line int) {
	if prop == gridRowStartProp {
		style.editGrid().GridRowStart = line
	} else {
		style.editGrid().GridColumnStart = line
	}
}

// setGridStartIndex parses a grid line index: auto (0), -1, or positive. Ignores [name].
func setGridStartIndex(style *ResolvedStyle, prop, value string) {
	clean := strings.TrimSpace(stripGridLineNames(value))

	if clean == "" || strings.EqualFold(clean, "auto") {
		setGridStartValue(style, prop, 0)

		return
	}

	if strings.HasPrefix(clean, "[") {
		return
	}

	line, err := strconv.Atoi(clean)
	if err != nil || line == 0 {
		return
	}

	setGridStartValue(style, prop, line)
}

// applyBoxGroup handles the sizing and box props (width/height/margins/padding).
func applyBoxGroup(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext,
	parent *ResolvedStyle, hasParent bool,
) bool {
	if applyZoomProps(style, prop, value, fsize, ctx, parent, hasParent) {
		return true
	}

	if applyBoxSizingProps(style, prop, value, fsize, ctx) {
		return true
	}

	if applyLogicalBoxProps(style, prop, value, fsize, ctx) {
		return true
	}

	return applyBoxSpacingProps(style, prop, value, fsize, ctx.viewportW)
}

func applyBoxSizingProps(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case propWidth, "height":
		return applyBoxMainSizeProps(style, prop, value, fsize, ctx)
	case "min-width", "min-height":
		return applyBoxMinExtentProps(style, prop, value, fsize, ctx)
	case "max-width", "max-height":
		return applyBoxMaxExtentProps(style, prop, value, fsize, ctx)
	default:
		return false
	}
}

func applyBoxSpacingProps(style *ResolvedStyle, prop, value string, fsize, viewportW float64) bool {
	switch prop {
	case "margin":
		return applyMarginShorthandProps(style, value, fsize, viewportW)
	case "margin-top", "margin-bottom":
		return applyMarginVerticalProps(style, prop, value, fsize, viewportW)
	case "margin-right", "margin-left":
		return applyMarginHorizontalProps(style, prop, value, fsize, viewportW)
	case "padding":
		return applyPaddingShorthandProps(style, value, fsize, viewportW)
	case "padding-top", "padding-right", "padding-bottom", "padding-left":
		return applyPaddingSideProps(style, prop, value, fsize, viewportW)
	default:
		return false
	}
}

func applyBoxMainSizeProps(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case propWidth:
		return setWidthValue(style, value, fsize, ctx)
	case "height":
		return setHeightValue(style, value, fsize, ctx)
	default:
		return false
	}
}

func setWidthValue(style *ResolvedStyle, value string, fsize float64, ctx *styleContext) bool {
	value = strings.TrimSpace(value)
	if applyAnchorSize(style, "width", value) {
		return true
	}
	if style.positioning().AnchorWidth != "" {
		style.editPositioning().AnchorWidth = ""
	}
	if value == "max-content" {
		style.Width = widthMaxContent
		style.WidthPercent = -1
	} else if value == "min-content" {
		style.Width = widthMinContent
		style.WidthPercent = -1
	} else if calcPercent, calcAbsolute, ok := calcFlexWidth(value, fsize); ok {
		if calcPercent >= 0 {
			style.WidthPercent = calcPercent
			style.Width = -1
		} else {
			style.Width = calcAbsolute
			style.WidthPercent = -1
		}
	} else if value == overflowAuto {
		style.Width = -1
		style.WidthPercent = -1
	} else if v, ok := vminVmaxPt(value, ctx.viewportW, ctx.viewportH); ok {
		style.Width = v
		style.WidthPercent = -1
	} else if v, unit, ok := css.ParseLength(value); ok && unit == "%" {
		// Resolve % against the layout containing block (availW), not
		// the viewport — nested width:100% must fill the parent cell.
		style.WidthPercent = v
		style.Width = -1
	} else if v, ok := lengthBox(value, fsize, ctx.viewportW, overflowAuto); ok {
		style.Width = v
		style.WidthPercent = -1
	}

	return true
}

func calcFlexWidth(value string, fsize float64) (float64, float64, bool) {
	if len(value) < len("calc()") || !strings.EqualFold(value[:5], "calc(") || value[len(value)-1] != ')' {
		return -1, 0, false
	}

	parts := strings.Fields(value[5 : len(value)-1])
	if len(parts) == 1 {
		if percent, unit, ok := css.ParseLength(parts[0]); ok && unit == "%" {
			return percent, 0, true
		}
		return -1, 0, false
	}
	if len(parts) != calcParts || (parts[1] != "+" && parts[1] != "-") {
		return -1, 0, false
	}

	for _, part := range []string{parts[0], parts[2]} {
		if _, unit, ok := css.ParseLength(part); ok && unit == "%" {
			other := parts[2]
			if part == parts[2] {
				other = parts[0]
			}
			absolute, parsed := lengthBox(other, fsize, 0, overflowAuto)
			if parsed {
				return -1, absolute, true
			}
		}
	}

	return -1, 0, false
}

func setHeightValue(style *ResolvedStyle, value string, fsize float64, ctx *styleContext) bool {
	if applyAnchorSize(style, "height", value) {
		return true
	}
	if style.positioning().AnchorHeight != "" {
		style.editPositioning().AnchorHeight = ""
	}
	if value == overflowAuto {
		style.Height = -1
		style.HeightPercent = -1
	} else if v, ok := vminVmaxPt(value, ctx.viewportW, ctx.viewportH); ok {
		style.Height = v
		style.HeightPercent = -1
	} else if v, unit, ok := css.ParseLength(value); ok && unit == "%" {
		// Defer % height to layout; indefinite containing block → auto
		// (cyclic percentage honesty for flex/grid children).
		style.HeightPercent = v
		style.Height = -1
	} else if v, ok := lengthBox(value, fsize, ctx.viewportH, overflowAuto); ok {
		style.Height = v
		style.HeightPercent = -1
	}

	return true
}

func applyBoxMinExtentProps(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case "min-width":
		return setMinWidthValue(style, value, fsize, ctx.viewportW)
	case "min-height":
		return setMinHeightValue(style, value, fsize, ctx.viewportH)
	default:
		return false
	}
}

func setMinWidthValue(style *ResolvedStyle, value string, fsize, viewportW float64) bool {
	style.editGeometry().MinWidthSet = true

	if value == overflowAuto || value == cssDisplayNone {
		style.editGeometry().MinWidth = 0
		style.editGeometry().MinWidthPercent = -1
	} else if v, unit, ok := css.ParseLength(value); ok && unit == "%" {
		style.editGeometry().MinWidthPercent = v
		style.editGeometry().MinWidth = 0
	} else if v, ok := lengthBox(value, fsize, viewportW, cssDisplayNone); ok {
		style.editGeometry().MinWidth = v
		style.editGeometry().MinWidthPercent = -1
	}

	return true
}

func setMinHeightValue(style *ResolvedStyle, value string, fsize, viewportH float64) bool {
	if value == overflowAuto || value == cssDisplayNone {
		style.editGeometry().MinHeight = 0
		style.editGeometry().MinHeightPercent = -1
		style.editGeometry().MinHeightSet = false
	} else if v, unit, ok := css.ParseLength(value); ok && unit == "%" {
		style.editGeometry().MinHeightPercent = v
		style.editGeometry().MinHeight = 0
		style.editGeometry().MinHeightSet = true
	} else if v, ok := lengthBox(value, fsize, viewportH, cssDisplayNone); ok {
		style.editGeometry().MinHeight = v
		style.editGeometry().MinHeightPercent = -1
		style.editGeometry().MinHeightSet = true
	}

	return true
}

func applyBoxMaxExtentProps(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case "max-width":
		return setMaxWidthValue(style, value, fsize, ctx.viewportW)
	case "max-height":
		return setMaxHeightValue(style, value, fsize, ctx.viewportH)
	default:
		return false
	}
}

func setMaxWidthValue(style *ResolvedStyle, value string, fsize, viewportW float64) bool {
	if value == cssDisplayNone {
		style.editGeometry().MaxWidth = -1
		style.editGeometry().MaxWidthPercent = -1
	} else if v, unit, ok := css.ParseLength(value); ok && unit == "%" {
		style.editGeometry().MaxWidthPercent = v
		style.editGeometry().MaxWidth = -1
	} else if v, ok := lengthBox(value, fsize, viewportW, cssDisplayNone); ok {
		style.editGeometry().MaxWidth = v
		style.editGeometry().MaxWidthPercent = -1
	}

	return true
}

func setMaxHeightValue(style *ResolvedStyle, value string, fsize, viewportH float64) bool {
	if value == cssDisplayNone {
		style.editGeometry().MaxHeight = -1
		style.editGeometry().MaxHeightPercent = -1
	} else if v, unit, ok := css.ParseLength(value); ok && unit == "%" {
		style.editGeometry().MaxHeightPercent = v
		style.editGeometry().MaxHeight = -1
	} else if v, ok := lengthBox(value, fsize, viewportH, cssDisplayNone); ok {
		style.editGeometry().MaxHeight = v
		style.editGeometry().MaxHeightPercent = -1
	}

	return true
}

func applyMarginShorthandProps(style *ResolvedStyle, value string, fsize, viewportW float64) bool {
	setFourMargin(style, value, fsize, viewportW)

	return true
}

func applyMarginVerticalProps(style *ResolvedStyle, prop, value string, fsize, viewportW float64) bool {
	switch prop {
	case "margin-top":
		style.MarginTop, style.editGeometry().MarginTopAuto = marginLenAuto(value, fsize, viewportW)
	case "margin-bottom":
		style.MarginBottom, style.editGeometry().MarginBottomAuto = marginLenAuto(value, fsize, viewportW)
	default:
		return false
	}

	return true
}

func applyMarginHorizontalProps(style *ResolvedStyle, prop, value string, fsize, viewportW float64) bool {
	switch prop {
	case "margin-right":
		style.MarginRight, style.editGeometry().MarginRightAuto = marginLenAuto(value, fsize, viewportW)
	case "margin-left":
		style.MarginLeft, style.editGeometry().MarginLeftAuto = marginLenAuto(value, fsize, viewportW)
	default:
		return false
	}

	return true
}

func applyPaddingShorthandProps(style *ResolvedStyle, value string, fsize, viewportW float64) bool {
	setFour(style, value,
		&style.PaddingTop, &style.PaddingRight, &style.PaddingBottom, &style.PaddingLeft,
		fsize, viewportW)

	return true
}

func applyPaddingSideProps(style *ResolvedStyle, prop, value string, fsize, viewportW float64) bool {
	switch prop {
	case "padding-top":
		style.PaddingTop = marginLen(value, fsize, viewportW)
	case "padding-right":
		style.PaddingRight = marginLen(value, fsize, viewportW)
	case "padding-bottom":
		style.PaddingBottom = marginLen(value, fsize, viewportW)
	case "padding-left":
		style.PaddingLeft = marginLen(value, fsize, viewportW)
	default:
		return false
	}

	return true
}

func mapsLogicalToPhysical(style *ResolvedStyle) bool {
	return style.positioning().WritingMode == "" || style.positioning().WritingMode == writingModeHorizontalTB
}

func applyLogicalBoxProps(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case cssPropMarginInline, propMarginInlineStart, propMarginInlineEnd,
		cssPropMarginBlock, propMarginBlockStart, propMarginBlockEnd:
		return applyLogicalMargin(style, prop, value, fsize, ctx.viewportW)
	case cssPropPaddingInline, propPaddingInlineStart, propPaddingInlineEnd,
		cssPropPaddingBlock, propPaddingBlockStart, propPaddingBlockEnd:
		return applyLogicalPadding(style, prop, value, fsize, ctx.viewportW)
	case containerInlineSize, propBlockSize,
		propMinInlineSize, propMaxInlineSize,
		propMinBlockSize, propMaxBlockSize:
		return applyLogicalSize(style, prop, value, fsize, ctx)
	default:
		return false
	}
}

func applyLogicalSize(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	if isVerticalWritingMode(style.positioning().WritingMode) {
		return applyLogicalSizeVertical(style, prop, value, fsize, ctx)
	}

	return applyLogicalSizeHorizontal(style, prop, value, fsize, ctx)
}

func applyLogicalSizeVertical(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case containerInlineSize:
		return setHeightValue(style, value, fsize, ctx)
	case propBlockSize:
		return setWidthValue(style, value, fsize, ctx)
	case propMinInlineSize:
		return setMinHeightValue(style, value, fsize, ctx.viewportH)
	case propMaxInlineSize:
		return setMaxHeightValue(style, value, fsize, ctx.viewportH)
	case propMinBlockSize:
		return setMinWidthValue(style, value, fsize, ctx.viewportW)
	case propMaxBlockSize:
		return setMaxWidthValue(style, value, fsize, ctx.viewportW)
	default:
		return false
	}
}

func applyLogicalSizeHorizontal(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case containerInlineSize:
		return setWidthValue(style, value, fsize, ctx)
	case propBlockSize:
		return setHeightValue(style, value, fsize, ctx)
	case propMinInlineSize:
		return setMinWidthValue(style, value, fsize, ctx.viewportW)
	case propMaxInlineSize:
		return setMaxWidthValue(style, value, fsize, ctx.viewportW)
	case propMinBlockSize:
		return setMinHeightValue(style, value, fsize, ctx.viewportH)
	case propMaxBlockSize:
		return setMaxHeightValue(style, value, fsize, ctx.viewportH)
	default:
		return false
	}
}

func applyLogicalInset(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case insetKeyword, cssPropInsetBlock, cssPropInsetInline,
		cssPropInsetBlockStart, cssPropInsetBlockEnd,
		cssPropInsetInlineStart, cssPropInsetInlineEnd:
		if mapsLogicalToPhysical(style) {
			assignLogicalInset(style, prop, value, fsize, ctx.viewportW, ctx.viewportH)
		}

		return true
	default:
		return false
	}
}

func assignLogicalInset(style *ResolvedStyle, prop, value string, fsize, viewportW, viewportH float64) {
	switch prop {
	case insetKeyword:
		applyInsetShorthand(style, value, fsize, viewportW, viewportH)
	case cssPropInsetBlock:
		start, end, parsed := logicalPair(value)
		if parsed {
			positioning := style.editPositioning()
			setInsetSide(positioning, posSideTop, start, fsize, viewportH)
			setInsetSide(positioning, posSideBottom, end, fsize, viewportH)
		}
	case cssPropInsetInline:
		start, end, parsed := logicalPair(value)
		if parsed {
			positioning := style.editPositioning()
			if positioning.Direction == cssDirectionRTL {
				start, end = end, start
			}

			setInsetSide(positioning, posSideLeft, start, fsize, viewportW)
			setInsetSide(positioning, posSideRight, end, fsize, viewportW)
		}
	case cssPropInsetBlockStart:
		positioning := style.editPositioning()
		setInsetSide(positioning, posSideTop, value, fsize, viewportH)
	case cssPropInsetBlockEnd:
		positioning := style.editPositioning()
		setInsetSide(positioning, posSideBottom, value, fsize, viewportH)
	case cssPropInsetInlineStart:
		positioning := style.editPositioning()
		setInsetSide(positioning, inlineInsetSide(positioning, false), value, fsize, viewportW)
	case cssPropInsetInlineEnd:
		positioning := style.editPositioning()
		setInsetSide(positioning, inlineInsetSide(positioning, true), value, fsize, viewportW)
	}
}

func applyInsetShorthand(style *ResolvedStyle, value string, fsize, viewportW, viewportH float64) {
	var val [4]string

	count := splitSpaceTokens(value, val[:])
	if count == 0 {
		return
	}

	top, right, bottom, left := val[0], val[0], val[0], val[0]

	switch {
	case count > insetThreeSideCount:
		top, right, bottom, left = val[0], val[1], val[2], val[3]
	case count == insetThreeSideCount:
		top, right, bottom, left = val[0], val[1], val[2], val[1]
	case count == insetTwoSideCount:
		top, right, bottom, left = val[0], val[1], val[0], val[1]
	}

	positioning := style.editPositioning()
	setInsetSide(positioning, posSideTop, top, fsize, viewportH)
	setInsetSide(positioning, posSideRight, right, fsize, viewportW)
	setInsetSide(positioning, posSideBottom, bottom, fsize, viewportH)
	setInsetSide(positioning, posSideLeft, left, fsize, viewportW)
}

func logicalPair(value string) (string, string, bool) {
	var tok [2]string

	n := splitSpaceTokens(value, tok[:])
	if n == 0 {
		return "", "", false
	}

	if n == 1 {
		return tok[0], tok[0], true
	}

	return tok[0], tok[1], true
}

// applyBorderGroup handles the border shorthand and per-side props.
func applyBorderGroup(
	style *ResolvedStyle, prop, value string, fsize float64, _ *styleContext, parent *ResolvedStyle, hasParent bool,
) bool {
	if applyOutlineProps(style, prop, value, fsize, parent, hasParent) {
		return true
	}

	if applyRadiusLonghand(style, prop, value, fsize) {
		return true
	}

	if applyCornerShapeLonghand(style, prop, value) {
		return true
	}

	if ApplyCornerShapePairProp(style, prop, value, SetCornerShapeByName) {
		return true
	}

	if applyCornerShapeShorthand(style, prop, value, fsize) {
		return true
	}

	if applyCornerSideShorthand(style, prop, value, fsize) {
		return true
	}

	if applyCornerSingleShorthand(style, prop, value, fsize) {
		return true
	}

	switch prop {
	case "border":
		return applyBorderAllSides(style, value, fsize)
	case borderTopProperty, borderRightProperty, borderBottomProperty, borderLeftProperty:
		return applyBorderOneSide(style, prop, value, fsize)
	case borderWidthKeyword, propBorderTopWidth, propBorderRightWidth, propBorderBottomWidth, propBorderLeftWidth:
		return applyBorderWidthProps(style, prop, value, fsize)
	case borderStyleKeyword, borderColorKeyword,
		propBorderTopColor, propBorderRightColor, propBorderBottomColor, propBorderLeftColor,
		propBorderTopStyle, propBorderRightStyle, propBorderBottomStyle, propBorderLeftStyle:
		return applyBorderStyleColorProps(style, prop, value, parent, hasParent)
	case "border-block", "border-block-start", "border-block-end",
		"border-block-width", "border-block-start-width", "border-block-end-width",
		"border-block-style", "border-block-start-style", "border-block-end-style",
		"border-block-color", "border-block-start-color", "border-block-end-color",
		"border-inline", "border-inline-start", "border-inline-end",
		"border-inline-width", "border-inline-start-width", "border-inline-end-width",
		"border-inline-style", "border-inline-start-style", "border-inline-end-style",
		"border-inline-color", "border-inline-start-color", "border-inline-end-color":
		return applyLogicalBorderProps(style, prop, value, fsize)
	case "border-image", "border-image-source", "border-image-slice",
		"border-image-width", "border-image-outset", "border-image-repeat":
		return applyBorderImageProps(style, prop, value)
	case "border-radius":
		return setBorderRadius(style, value, fsize)
	default:
		return false
	}
}

func applyBorderAllSides(style *ResolvedStyle, value string, fsize float64) bool {
	if strings.EqualFold(strings.TrimSpace(value), cssDisplayNone) || strings.TrimSpace(value) == "0" {
		zero := border{Width: 0, PaintWidth: 0, Style: "", Color: [3]float64{0, 0, 0}, Transparent: false}
		borders := style.editBorders()
		borders.BorderTop, borders.BorderRight, borders.BorderBottom, borders.BorderLeft = zero, zero, zero, zero

		return true
	}

	if b, ok := parseBorder(value, fsize, style.Color); ok {
		borders := style.editBorders()
		borders.BorderTop, borders.BorderRight, borders.BorderBottom, borders.BorderLeft = b, b, b, b
	}

	return true
}

func applyBorderOneSide(style *ResolvedStyle, prop, value string, fsize float64) bool {
	switch prop {
	case "border-top":
		setBorderSide(style, &style.editBorders().BorderTop, value, fsize)
	case "border-right":
		setBorderSide(style, &style.editBorders().BorderRight, value, fsize)
	case "border-bottom":
		setBorderSide(style, &style.editBorders().BorderBottom, value, fsize)
	case "border-left":
		setBorderSide(style, &style.editBorders().BorderLeft, value, fsize)
	default:
		return false
	}

	return true
}

func setBorderSide(style *ResolvedStyle, side *border, value string, fsize float64) {
	if strings.EqualFold(strings.TrimSpace(value), cssDisplayNone) || strings.TrimSpace(value) == "0" {
		*side = border{Width: 0, PaintWidth: 0, Style: "", Color: [3]float64{0, 0, 0}, Transparent: false}

		return
	}

	if b, ok := parseBorder(value, fsize, style.Color); ok {
		*side = b
	}
}

func applyBorderWidthProps(style *ResolvedStyle, prop, value string, fsize float64) bool {
	switch prop {
	case borderWidthKeyword:
		setFourBorderWidth(style, value, fsize)
	case propBorderTopWidth:
		style.editBorders().BorderTop.Width = borderWidth(value, fsize)
		style.editBorders().BorderTop.PaintWidth = borderPaintWidth(value, fsize)
	case propBorderRightWidth:
		style.editBorders().BorderRight.Width = borderWidth(value, fsize)
		style.editBorders().BorderRight.PaintWidth = borderPaintWidth(value, fsize)
	case propBorderBottomWidth:
		style.editBorders().BorderBottom.Width = borderWidth(value, fsize)
		style.editBorders().BorderBottom.PaintWidth = borderPaintWidth(value, fsize)
	case propBorderLeftWidth:
		style.editBorders().BorderLeft.Width = borderWidth(value, fsize)
		style.editBorders().BorderLeft.PaintWidth = borderPaintWidth(value, fsize)
	default:
		return false
	}

	return true
}

func expandTRBL[T any](vals []T) [4]T {
	switch len(vals) {
	case 1:
		return [4]T{vals[0], vals[0], vals[0], vals[0]}
	case 2:
		return [4]T{vals[0], vals[1], vals[0], vals[1]}
	case 3:
		return [4]T{vals[0], vals[1], vals[2], vals[1]}
	default:
		return [4]T{vals[0], vals[1], vals[2], vals[3]}
	}
}

func setFourBorderWidth(style *ResolvedStyle, value string, fsize float64) {
	var val [4]string

	count := splitSpaceTokens(value, val[:])
	if count == 0 || count > 4 {
		return
	}

	widths := make([]float64, count)
	pWidths := make([]float64, count)

	for idx := range count {
		widths[idx] = borderWidth(val[idx], fsize)
		pWidths[idx] = borderPaintWidth(val[idx], fsize)
	}

	w := expandTRBL(widths)
	p := expandTRBL(pWidths)

	borders := style.editBorders()
	borders.BorderTop.Width, borders.BorderRight.Width = w[0], w[1]
	borders.BorderBottom.Width, borders.BorderLeft.Width = w[2], w[3]
	borders.BorderTop.PaintWidth, borders.BorderRight.PaintWidth = p[0], p[1]
	borders.BorderBottom.PaintWidth, borders.BorderLeft.PaintWidth = p[2], p[3]
}

func setFourBorderStyle(style *ResolvedStyle, value string) {
	var val [4]string

	count := splitSpaceTokens(value, val[:])
	if count == 0 || count > 4 {
		return
	}

	styles := make([]string, count)

	for idx := range count {
		s := strings.ToLower(strings.TrimSpace(val[idx]))
		if s != solidKeyword && s != borderStyleDashed && s != borderStyleDotted && s != borderStyleDouble {
			s = cssDisplayNone
		}

		styles[idx] = s
	}

	st := expandTRBL(styles)
	style.editBorders().BorderTop.Style = st[0]
	style.editBorders().BorderRight.Style = st[1]
	style.editBorders().BorderBottom.Style = st[2]
	style.editBorders().BorderLeft.Style = st[3]
}

func setFourBorderColor(style *ResolvedStyle, value string) {
	var val [4]string

	count := splitSpaceTokens(value, val[:])
	if count == 0 || count > 4 {
		return
	}

	colors := make([][3]float64, count)
	transparent := make([]bool, count)

	for idx := range count {
		c, alpha, ok := parseUsedColorAlpha(val[idx], style.Color)
		if !ok {
			return
		}

		colors[idx] = c
		transparent[idx] = alpha <= 0
	}

	col := expandTRBL(colors)
	style.editBorders().BorderTop.Color = col[0]
	style.editBorders().BorderRight.Color = col[1]
	style.editBorders().BorderBottom.Color = col[2]
	style.editBorders().BorderLeft.Color = col[3]

	tr := expandTRBL(transparent)
	style.editBorders().BorderTop.Transparent = tr[0]
	style.editBorders().BorderRight.Transparent = tr[1]
	style.editBorders().BorderBottom.Transparent = tr[2]
	style.editBorders().BorderLeft.Transparent = tr[3]
}

func applyBorderStyleColorProps(style *ResolvedStyle, prop, value string, parent *ResolvedStyle, hasParent bool) bool {
	switch prop {
	case borderStyleKeyword:
		setFourBorderStyle(style, value)
	case borderColorKeyword:
		setFourBorderColor(style, value)
	case propBorderTopColor:
		setBorderColorSide(&style.editBorders().BorderTop, value, style.Color, parent, hasParent, func(p *ResolvedStyle) border { return p.borders().BorderTop })
	case propBorderRightColor:
		setBorderColorSide(&style.editBorders().BorderRight, value, style.Color, parent, hasParent, func(p *ResolvedStyle) border { return p.borders().BorderRight })
	case propBorderBottomColor:
		setBorderColorSide(&style.editBorders().BorderBottom, value, style.Color, parent, hasParent, func(p *ResolvedStyle) border { return p.borders().BorderBottom })
	case propBorderLeftColor:
		setBorderColorSide(&style.editBorders().BorderLeft, value, style.Color, parent, hasParent, func(p *ResolvedStyle) border { return p.borders().BorderLeft })
	case propBorderTopStyle:
		setBorderStyleSide(&style.editBorders().BorderTop, value)
	case propBorderRightStyle:
		setBorderStyleSide(&style.editBorders().BorderRight, value)
	case propBorderBottomStyle:
		setBorderStyleSide(&style.editBorders().BorderBottom, value)
	case propBorderLeftStyle:
		setBorderStyleSide(&style.editBorders().BorderLeft, value)
	default:
		return false
	}

	return true
}

func setBorderStyleSide(side *border, value string) {
	s := strings.ToLower(strings.TrimSpace(value))
	if s != solidKeyword && s != borderStyleDashed && s != borderStyleDotted && s != borderStyleDouble {
		s = cssDisplayNone
	}

	side.Style = s
}

func setBorderColorSide(
	side *border, value string, current [3]float64,
	parent *ResolvedStyle, hasParent bool, fromParent func(*ResolvedStyle) border,
) {
	if strings.EqualFold(strings.TrimSpace(value), inheritKeyword) {
		if hasParent && parent != nil {
			pb := fromParent(parent)
			side.Color = pb.Color
			side.Transparent = pb.Transparent
		}

		return
	}

	setBorderColor(side, value, current)
}

func setBorderColor(side *border, value string, current [3]float64) {
	if c, alpha, ok := parseUsedColorAlpha(value, current); ok {
		side.Color = c
		side.Transparent = alpha <= 0
	}
}

// applyColorGroup handles foreground and background colors.
func applyColorGroup(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext, parent *ResolvedStyle, hasParent bool,
) bool {
	if applyColorForegroundProps(style, prop, value, parent, hasParent) {
		return true
	}

	return applyColorBackgroundProps(style, prop, value)
}

func applyColorForegroundProps(style *ResolvedStyle, prop, value string, parent *ResolvedStyle, hasParent bool) bool {
	switch prop {
	case "color":
		if value == inheritKeyword || isCurrentColor(value) {
			if hasParent && parent != nil {
				style.Color = parent.Color
			}
		} else if c, ok := parseUsedColor(value, style.Color); ok {
			style.Color = c
		}
	case "accent-color":
		if value == inheritKeyword || isCurrentColor(value) {
			if hasParent && parent != nil {
				style.editContent().AccentColor = parent.content().AccentColor
				style.editContent().AccentColorSet = true
			}

			return true
		}

		if r, g, b, _, ok := css.ParseColor(value); ok {
			style.editContent().AccentColor = [3]float64{float64(r) / 255, float64(g) / 255, float64(b) / 255}
			style.editContent().AccentColorSet = true
		}
	default:
		return false
	}

	return true
}

func applyColorBackgroundProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "background-color":
		if r, g, b, a, ok := css.ParseColor(value); ok {
			style.BGColor = [4]float64{float64(r) / 255, float64(g) / 255, float64(b) / 255, a}
		} else if wide, wideAlpha, wideOK := css.ParseColorWide(value); wideOK {
			// Wide-gamut author colors keep headroom in storage for
			// dynamic-range-limit; the paint clamp folds or preserves.
			style.BGColor = [4]float64{wide[0], wide[1], wide[2], wideAlpha}
		}
	case "background":
		applyBackgroundShorthand(style, value)
	case "background-image":
		applyBackgroundImageValue(style, value)
	case "background-position":
		if x, y, ok := ParseBackgroundPosition(value); ok {
			style.editBackground().BackgroundPosX = x
			style.editBackground().BackgroundPosY = y
		}
	case "background-position-x":
		style.editBackground().BackgroundPosX = strings.TrimSpace(value)
	case "background-position-inline":
		style.editBackground().BackgroundPosX = logicalBackgroundPosition(value, "left", "right")
	case "background-position-y":
		style.editBackground().BackgroundPosY = strings.TrimSpace(value)
	case "background-position-block":
		style.editBackground().BackgroundPosY = logicalBackgroundPosition(value, "top", "bottom")
	case "background-size":
		style.editBackground().BackgroundSize = strings.TrimSpace(value)
	case "background-repeat":
		setBackgroundRepeatShorthand(style, value)
	case "background-repeat-x":
		style.editBackground().BackgroundRepeatX = strings.TrimSpace(value)
	case "background-repeat-y":
		style.editBackground().BackgroundRepeatY = strings.TrimSpace(value)
	case "background-repeat-inline":
		style.editBackground().BackgroundRepeatInline = strings.TrimSpace(value)
	case "background-repeat-block":
		style.editBackground().BackgroundRepeatBlock = strings.TrimSpace(value)
	case "background-clip":
		style.editBackground().BackgroundClip = strings.ToLower(strings.TrimSpace(value))
	case "background-origin":
		style.editBackground().BackgroundOrigin = strings.ToLower(strings.TrimSpace(value))
	case "background-attachment":
		style.editBackground().BackgroundAttachment = strings.ToLower(strings.TrimSpace(value))
		// The host reads the normalized list from Box.Declared; this handler
		// runs before the declared group, so it stores the value too.
		applyDeclaredProps(style, prop, value, nil, false)
	default:
		return false
	}

	return true
}

// firstBackgroundColor returns the first parseable color field in a
// background shorthand.
func firstBackgroundColor(value string) (int, int, int, float64, bool) {
	tok, ok := firstBackgroundColorToken(value)
	if !ok {
		return 0, 0, 0, 0, false
	}

	return css.ParseColor(tok)
}

// firstBackgroundColorToken returns the first color field in a background
// shorthand as written. The whole value is tried first so a color carrying
// internal spaces, such as rgb(0, 0, 0), survives the field scan.
func firstBackgroundColorToken(value string) (string, bool) {
	if _, _, _, _, ok := css.ParseColor(value); ok {
		return strings.TrimSpace(value), true
	}

	for start := 0; start < len(value); {
		for start < len(value) {
			runeValue, size := utf8.DecodeRuneInString(value[start:])
			if !unicode.IsSpace(runeValue) {
				break
			}

			start += size
		}

		end := start
		for end < len(value) {
			runeValue, size := utf8.DecodeRuneInString(value[end:])
			if unicode.IsSpace(runeValue) {
				break
			}

			end += size
		}

		if start < end {
			if _, _, _, _, ok := css.ParseColor(value[start:end]); ok {
				return value[start:end], true
			}
		}

		start = end
	}

	return "", false
}

// applyTextGroup handles typography and list props.
func applyTextGroup(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext,
	parent *ResolvedStyle, hasParent bool,
) bool {
	switch prop {
	case "text-align-last", "text-align-all", tabSizeProperty, propTextWrap, "text-wrap-mode", propTextWrapStyle,
		"white-space-collapse", "white-space-trim", propHyphens, "hyphenate-character",
		"text-justify", "line-break", "text-decoration-line", propTextDecorationColor,
		"text-decoration-style", "text-decoration-thickness",
		"text-underline-offset", "text-underline-position", textShadowProperty,
		textEmphasisProperty, textEmphasisStyleProperty, textEmphasisColorProperty,
		textEmphasisPositionProperty, textEmphasisSkipProperty:
		return applyTextPropsWave3(style, prop, value, fsize, parent, hasParent)
	}

	if applyTextLayoutProps(style, prop, value) {
		return true
	}

	if applyTextWrapProps(style, prop, value) {
		return true
	}

	if applyTextDecorationProps(style, prop, value, parent, hasParent) {
		return true
	}

	if applyListProps(style, prop, value) {
		return true
	}

	if applyGeneratedContentProps(style, prop, value) {
		return true
	}

	return applyTextSpacingProps(style, prop, value, fsize, ctx)
}

func applyTextLayoutProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "line-height":
		style.LineHeightUnitless = 0
		if ratio, ok := css.ParseNumber(value); ok {
			style.LineHeightUnitless = ratio
		}

		style.LineHeight = lineHeight(value, style.FontSize)
	case "text-align":
		setTextAlignValue(style, value)
	case "text-transform":
		setTextTransformValue(style, value)
	case "vertical-align":
		setVerticalAlignValue(style, value)
	case "white-space":
		setWhiteSpaceValue(style, value)
	default:
		return false
	}

	return true
}

func setTextTransformValue(style *ResolvedStyle, value string) {
	switch value {
	case textTransformNone, textTransformUppercase, textTransformLowercase, textTransformCapitalize:
		style.editInlineText().TextTransform = value
	}
}

func setTextAlignValue(style *ResolvedStyle, value string) {
	switch value {
	case floatLeft, fxCenter, cssTextAlignJustify:
		style.TextAlign = value
	case floatRight, fxEnd:
		style.TextAlign = floatRight
	case fxStart:
		style.TextAlign = floatLeft
	}
}

func setVerticalAlignValue(style *ResolvedStyle, value string) {
	trimmed := strings.TrimSpace(value)
	low := strings.ToLower(trimmed)

	switch low {
	case baselineName, cssVerticalAlignTop, "middle", cssVerticalAlignBottom:
		style.editInlineText().VerticalAlign = low
		style.editInlineText().VerticalAlignShift = 0
	case "sub":
		style.editInlineText().VerticalAlign = "sub"
		style.editInlineText().VerticalAlignShift = style.FontSize * verticalAlignSubFactor
	case "super":
		style.editInlineText().VerticalAlign = "super"
		style.editInlineText().VerticalAlignShift = style.FontSize * -verticalAlignSuperFactor
	default:
		if strings.HasSuffix(low, "%") {
			numStr := strings.TrimSpace(strings.TrimSuffix(trimmed, "%"))
			if pct, err := strconv.ParseFloat(numStr, 64); err == nil {
				lineHeight := style.LineHeight
				if lineHeight <= 0 {
					lineHeight = verticalAlignLineHeightFactor * style.FontSize
				}

				style.editInlineText().VerticalAlign = trimmed
				style.editInlineText().VerticalAlignShift = lineHeight * pct / percentDivisor

				return
			}
		}

		if shift, ok := plainLength(value, style.FontSize, 0); ok {
			style.editInlineText().VerticalAlign = baselineName
			style.editInlineText().VerticalAlignShift = shift
		}
	}
}

func setWhiteSpaceValue(style *ResolvedStyle, value string) {
	switch value {
	case contentNormal, cssWhiteSpaceNowrap, cssWhiteSpacePre,
		cssWhiteSpacePreWrap, cssWhiteSpacePreLine:
		style.WhiteSpace = value
	}
}

func applyTextWrapProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "overflow-wrap", "word-wrap":
		setOverflowWrapValue(style, value)
	case "word-break":
		setWordBreakValue(style, value)
	default:
		return false
	}

	return true
}

func setOverflowWrapValue(style *ResolvedStyle, value string) {
	// word-wrap is the legacy alias of overflow-wrap.
	switch value {
	case contentNormal, "break-word", overflowWrapAnywhere:
		style.editInlineText().OverflowWrap = value
	case "break-spaces":
		// Treat like anywhere for line breaking (extra space preservation omitted).
		style.editInlineText().OverflowWrap = overflowWrapAnywhere
	}
}

func setWordBreakValue(style *ResolvedStyle, value string) {
	switch value {
	case contentNormal, "break-all", "keep-all":
		style.editInlineText().WordBreak = value
	case "break-word":
		// Legacy alias ≈ overflow-wrap:anywhere + word-break:normal.
		style.editInlineText().OverflowWrap = overflowWrapAnywhere
	}
}

func applyTextDecorationProps(style *ResolvedStyle, prop, value string, parent *ResolvedStyle, hasParent bool) bool {
	if prop != "text-decoration" {
		return false
	}

	if strings.EqualFold(strings.TrimSpace(value), inheritKeyword) {
		if hasParent && parent != nil {
			style.editInlineText().TextDecoration = parent.inlineText().TextDecoration
			style.editInlineText().TextDecorationLine = parent.inlineText().TextDecorationLine
		}

		return true
	}

	parts, ok := parseTextDecorationShorthandTokens(value, style.FontSize, style.Color)
	if !ok {
		return true
	}

	// The shorthand resets every longhand it does not carry.
	inline := style.editInlineText()
	inline.TextDecorationStyle = ""
	inline.TextDecorationColorSet = false
	inline.TextDecorationThickness = 0

	if len(parts.lines) > 0 {
		setTextDecorationLine(style, strings.Join(parts.lines, " "))
	} else {
		inline.TextDecorationLine = cssDisplayNone
		inline.TextDecoration = cssDisplayNone
	}

	if parts.style != "" {
		setTextDecorationStyle(style, parts.style)
	}

	if parts.hasColor {
		if color, parsed := parseUsedColor(parts.color, style.Color); parsed {
			style.editInlineText().TextDecorationColor = color
			style.editInlineText().TextDecorationColorSet = true
		}
	}

	if parts.thickness != "" {
		setTextDecorationThickness(style, parts.thickness, style.FontSize)
	}

	return true
}

func applyListProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "list-style-type":
		if t := parseListStyleType(value); t != "" {
			style.editContent().ListStyleType = t
		}
	case "list-style-position":
		if pos := parseListStylePosition(value); pos != "" {
			style.editContent().ListStylePosition = pos
		}
	case "list-style":
		applyListStyleImageValue(style, value)

		for _, tok := range strings.Fields(value) {
			if t := parseListStyleType(tok); t != "" {
				style.editContent().ListStyleType = t
			}

			if pos := parseListStylePosition(tok); pos != "" {
				style.editContent().ListStylePosition = pos
			}
		}
	default:
		return false
	}

	return true
}

func applyTextSpacingProps(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case "letter-spacing":
		style.editInlineText().LetterSpacing = marginLen(value, fsize, ctx.viewportW)
	case "word-spacing":
		if value == contentNormal {
			style.editInlineText().WordSpacing = 0
		} else {
			style.editInlineText().WordSpacing = marginLen(value, fsize, ctx.viewportW)
		}
	case "text-indent":
		style.editInlineText().TextIndent = marginLen(value, fsize, ctx.viewportW)
	default:
		return false
	}

	return true
}

// applyTableBreakGroup handles table layout, page-break, orphans/widows, and container queries.
func applyTableBreakGroup(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext,
	parent *ResolvedStyle, hasParent bool,
) bool {
	switch prop {
	case propBorderCollapse, propBorderSpacing, propTableLayout, "caption-side":
		return applyTableProps(style, prop, value, fsize, ctx.viewportW)
	case "page-break-before", "break-before", "page-break-after", "break-after",
		propPageBreakInside, propBreakInside, "margin-break":
		return applyPageBreakProps(style, prop, value)
	case pageKeyword:
		return applyPageNameProp(style, value, parent)
	case "orphans", "widows":
		return applyOrphansWidowsProps(style, prop, value)
	case "container-type", "container-name", containerKeyword:
		return applyContainerProps(style, prop, value, parent, hasParent)
	default:
		return false
	}
}

func applyTableProps(style *ResolvedStyle, prop, value string, fsize, viewportW float64) bool {
	switch prop {
	case propBorderCollapse:
		if value == borderCollapseValue || value == "separate" {
			style.editFragmentation().BorderCollapse = value
		}
	case propBorderSpacing:
		applyBorderSpacingValue(style, value, fsize, viewportW)
	case propTableLayout:
		if value == positionFixed || value == overflowAuto {
			style.editFragmentation().TableLayout = value
		}
	case "caption-side":
		applyCaptionSideValue(style, value)
	default:
		return false
	}

	return true
}

func applyBorderSpacingValue(style *ResolvedStyle, value string, fsize, _ float64) {
	fields := strings.Fields(strings.TrimSpace(value))
	if len(fields) == 0 || len(fields) > twoTokens {
		return
	}

	h, okH := plainLength(fields[0], fsize, 0)
	if !okH || h < 0 || strings.HasSuffix(fields[0], "%") {
		return
	}

	v := h
	if len(fields) == twoTokens {
		var okV bool
		v, okV = plainLength(fields[1], fsize, 0)
		if !okV || v < 0 || strings.HasSuffix(fields[1], "%") {
			return
		}
	}

	style.editFragmentation().BorderSpacing = h
	style.editFragmentation().BorderSpacingV = v
}

func applyCaptionSideValue(style *ResolvedStyle, value string) {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case cssVerticalAlignTop, cssVerticalAlignBottom, floatLeft, floatRight,
		"block-start", "block-end", "inline-start", "inline-end":
		style.editFragmentation().CaptionSide = value
	}
}

func applyPageBreakProps(style *ResolvedStyle, prop, value string) bool {
	const marginBreakDiscard = "discard"

	switch prop {
	case "page-break-before", "break-before":
		return applyBreakBeforeProps(style, value)
	case "page-break-after", "break-after":
		return applyBreakAfterProps(style, value)
	case "page-break-inside", "break-inside":
		return applyBreakInsideProps(style, value)
	case "margin-break":
		val := strings.ToLower(strings.TrimSpace(value))
		if val == marginBreakKeep || val == marginBreakDiscard || val == "auto" {
			style.editFragmentation().MarginBreak = val

			return true
		}

		return false
	case "page":
		return applyLeftoversProps(style, prop, value, 0)
	default:
		return false
	}
}

func applyBreakBeforeProps(style *ResolvedStyle, value string) bool {
	// column → page always is a multicol approximation.
	// avoid-column is column-only (CSS Break) — do NOT map to page avoid
	// (wiki .mw-references-columns li{break-inside:avoid-column} was
	// leaving huge gaps between reference list items).
	switch value {
	case pageBreakAlways, fxCol, pageKeyword, floatLeft, floatRight:
		style.editFragmentation().PageBreakBefore = pageBreakAlways
	case avoidKeyword, avoidPageValue:
		style.editFragmentation().PageBreakBefore = avoidKeyword
	default:
		return false
	}

	return true
}

func applyBreakAfterProps(style *ResolvedStyle, value string) bool {
	switch value {
	case pageBreakAlways, fxCol, pageKeyword, floatLeft, floatRight:
		style.editFragmentation().PageBreakAfter = pageBreakAlways
	case avoidKeyword, avoidPageValue:
		style.editFragmentation().PageBreakAfter = avoidKeyword
	default:
		return false
	}

	return true
}

func applyBreakInsideProps(style *ResolvedStyle, value string) bool {
	// avoid-column is column-only, so PageBreaks (which matches avoid) does
	// not turn it into a page keep. avoid-region and any other token return
	// false and leave an earlier value in place.
	switch strings.ToLower(strings.TrimSpace(value)) {
	case pageBreakAlways, pageKeyword:
		style.editFragmentation().PageBreakInside = pageBreakAlways
	case avoidKeyword, avoidPageValue:
		style.editFragmentation().PageBreakInside = avoidKeyword
	case avoidColumnValue:
		style.editFragmentation().PageBreakInside = avoidColumnValue
	case overflowAuto:
		style.editFragmentation().PageBreakInside = ""
	default:
		return false
	}

	return true
}

func applyPageNameProp(style *ResolvedStyle, value string, parent *ResolvedStyle) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return true
	}

	low := strings.ToLower(value)
	switch low {
	case "auto", inheritKeyword:
		if parent != nil {
			style.editFragmentation().PageName = parent.fragmentation().PageName
		}

		return true
	case "initial", "unset":
		style.editFragmentation().PageName = ""

		return true
	}

	if !css.IsIdentToken(value) {
		return false
	}

	style.editFragmentation().PageName = low

	return true
}

func applyOrphansWidowsProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "orphans":
		if n, ok := parseOrphansWidowsInt(value); ok {
			style.editFragmentation().Orphans = n
		}
	case "widows":
		if n, ok := parseOrphansWidowsInt(value); ok {
			style.editFragmentation().Widows = n
		}
	default:
		return false
	}

	return true
}

// applyTransformGroup handles transform and transform-origin.
func applyTransformGroup(
	style *ResolvedStyle, prop, value string, fsize float64, _ *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	switch prop {
	case webkitTransformTarget:
		applyTransformListValue(style, value, fsize)
	case "transform-origin":
		if spec, ok := parseTransformOrigin(value, fsize); ok {
			style.editEffects().TransformOrigin = spec
		}
	case "rotate":
		ApplyRotate(style, value)

		return true
	case "scale":
		ApplyScale(style, value)

		return true
	case "translate":
		ApplyTranslate(style, value, fsize)

		return true
	case "transform-box", "transform-style", "perspective", "perspective-origin",
		"backface-visibility":
		return applyLeftoversProps(style, prop, value, fsize)
	default:
		if applyAdvancedProps(style, prop, value, fsize) {
			return true
		}

		return false
	}

	return true
}

// applyTransformListValue stores a parsed transform list and its translate
// percents. Animations/transitions are ignored: cascaded static value only.
func applyTransformListValue(style *ResolvedStyle, value string, fsize float64) {
	matrix, xPercent, yPercent, has, ok, accum3D, has3D := parseTransformList3D(value, fsize)
	if !ok {
		return
	}

	style.editEffects().Transform = matrix
	style.editEffects().HasTransform = has
	style.editEffects().Transform3D = accum3D
	style.editEffects().HasTransform3D = has3D

	accumulateTranslateXPercent(style, xPercent)
	accumulateTranslateYPercent(style, yPercent)
}

func accumulateTranslateXPercent(style *ResolvedStyle, xPercent float64) {
	if math.IsNaN(xPercent) {
		return
	}

	if !style.effects().TranslateXPercentSet {
		style.editEffects().TranslateXPercent = xPercent
		style.editEffects().TranslateXPercentSet = true

		return
	}

	style.editEffects().TranslateXPercent += xPercent
}

func accumulateTranslateYPercent(style *ResolvedStyle, yPercent float64) {
	if math.IsNaN(yPercent) {
		return
	}

	if !style.effects().TranslateYPercentSet {
		style.editEffects().TranslateYPercent = yPercent
		style.editEffects().TranslateYPercentSet = true

		return
	}

	style.editEffects().TranslateYPercent += yPercent
}

// applyIgnoredGroup is the final no-op for properties without a style owner.
func applyIgnoredGroup(st *ResolvedStyle, prop, value string) {
	_ = st
	_ = prop
	_ = value
}

// parseOrphansWidowsInt accepts a CSS <integer ≥ 1>. Invalid values are
// ignored by the caller (declaration dropped).
func parseOrphansWidowsInt(value string) (int, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}

	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		return 0, false
	}

	return n, true
}

// parseColumnsShorthand parses CSS columns: [ <column-width> || <column-count> ].
// Both longhands reset to auto before applying tokens (CSS Cascading).

// logicalBackgroundPosition maps the start and end keywords of
// background-position-inline and background-position-block onto the physical
// edge names the background painter reads. The painter swaps the two axes in a
// vertical writing mode, so the mapping assumes horizontal left-to-right flow.
func logicalBackgroundPosition(value, start, end string) string {
	trimmed := strings.TrimSpace(value)

	switch strings.ToLower(trimmed) {
	case "start":
		return start
	case "end":
		return end
	}

	return trimmed
}
