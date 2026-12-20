package layout

// declaredStyle holds the cascaded text of the properties the engine stores
// and exports for a host without acting on them in layout: caret, navigation,
// reading order, draft borders, motion path, bookmarks and the SVG leftovers.
// The empty string is the initial value. Each group has a normalizer in
// declared_<group>.go that decides which text a property accepts.
type declaredStyle struct {
	// caret (nav).
	Caret string
	// caret-animation (nav).
	CaretAnimation string
	// caret-shape (nav).
	CaretShape string
	// field-sizing (nav).
	FieldSizing string
	// input-security (nav).
	InputSecurity string
	// nav-up (nav).
	NavUp string
	// nav-down (nav).
	NavDown string
	// nav-left (nav).
	NavLeft string
	// nav-right (nav).
	NavRight string
	// slider-orientation (nav).
	SliderOrientation string
	// spatial-navigation-action (nav).
	SpatialNavigationAction string
	// spatial-navigation-contain (nav).
	SpatialNavigationContain string
	// spatial-navigation-function (nav).
	SpatialNavigationFunction string
	// window-drag (nav).
	WindowDrag string
	// will-change (nav).
	WillChange string
	// -webkit-appearance (nav).
	WebkitAppearance string
	// -webkit-user-select (nav).
	WebkitUserSelect string
	// -webkit-text-size-adjust (nav).
	WebkitTextSizeAdjust string
	// text-size-adjust (nav).
	TextSizeAdjust string
	// image-animation (nav).
	ImageAnimation string
	// appearance (nav).
	Appearance string
	// caret-color (nav).
	CaretColor string
	// cursor (nav).
	Cursor string
	// pointer-events (nav).
	PointerEvents string
	// resize (nav).
	Resize string
	// touch-action (nav).
	TouchAction string
	// user-select (nav).
	UserSelect string
	// reading-flow (read).
	ReadingFlow string
	// reading-order (read).
	ReadingOrder string
	// overlay (read).
	Overlay string
	// background-attachment (read).
	BackgroundAttachment string
	// background-tbd (read).
	BackgroundTbd string
	// border-clip (shapes).
	BorderClip string
	// border-top-clip (shapes).
	BorderTopClip string
	// border-right-clip (shapes).
	BorderRightClip string
	// border-bottom-clip (shapes).
	BorderBottomClip string
	// border-left-clip (shapes).
	BorderLeftClip string
	// border-block-clip (shapes).
	BorderBlockClip string
	// border-block-start-clip (shapes).
	BorderBlockStartClip string
	// border-block-end-clip (shapes).
	BorderBlockEndClip string
	// border-inline-clip (shapes).
	BorderInlineClip string
	// border-inline-start-clip (shapes).
	BorderInlineStartClip string
	// border-inline-end-clip (shapes).
	BorderInlineEndClip string
	// border-boundary (shapes).
	BorderBoundary string
	// border-limit (shapes).
	BorderLimit string
	// border-shape (shapes).
	BorderShape string
	// text-fit (shapes).
	TextFit string
	// float-defer (shapes).
	FloatDefer string
	// shape-image-threshold (shapes).
	ShapeImageThreshold string
	// column-rule-visibility-items (shapes).
	ColumnRuleVisibilityItems string
	// text-rendering (svg).
	TextRendering string
	// lighting-color (svg).
	LightingColor string
	// glyph-orientation-vertical (svg).
	GlyphOrientationVertical string
	// baseline-shift (svg).
	BaselineShift string
	// marker-side (svg).
	MarkerSide string
	// text-anchor (svg).
	TextAnchor string
	// offset (motion).
	Offset string
	// offset-anchor (motion).
	OffsetAnchor string
	// offset-distance (motion).
	OffsetDistance string
	// offset-path (motion).
	OffsetPath string
	// offset-position (motion).
	OffsetPosition string
	// offset-rotate (motion).
	OffsetRotate string
	// bookmark-label (frag).
	BookmarkLabel string
	// bookmark-level (frag).
	BookmarkLevel string
	// bookmark-state (frag).
	BookmarkState string
	// footnote-display (frag).
	FootnoteDisplay string
	// footnote-policy (frag).
	FootnotePolicy string
	// copy-into (frag).
	CopyInto string
	// block-ellipsis (frag).
	BlockEllipsis string
	// block-step (draft).
	BlockStep string
	// block-step-align (draft).
	BlockStepAlign string
	// block-step-insert (draft).
	BlockStepInsert string
	// block-step-round (draft).
	BlockStepRound string
	// block-step-size (draft).
	BlockStepSize string
	// line-height-step (draft).
	LineHeightStep string
	// box-snap (draft).
	BoxSnap string
	// line-grid (draft).
	LineGrid string
	// line-snap (draft).
	LineSnap string
	// flex-line-count (draft).
	FlexLineCount string
	// frame-sizing (draft).
	FrameSizing string
	// min-intrinsic-sizing (draft).
	MinIntrinsicSizing string
	// interpolate-size (draft).
	InterpolateSize string
	// math-depth (draft).
	MathDepth string
	// math-shift (draft).
	MathShift string
	// math-style (draft).
	MathStyle string
	// fill-break (svgpaint).
	FillBreak string
	// fill-color (svgpaint).
	FillColor string
	// fill-image (svgpaint).
	FillImage string
	// fill-origin (svgpaint).
	FillOrigin string
	// fill-position (svgpaint).
	FillPosition string
	// fill-repeat (svgpaint).
	FillRepeat string
	// fill-size (svgpaint).
	FillSize string
	// stroke-align (svgpaint).
	StrokeAlign string
	// stroke-alignment (svgpaint).
	StrokeAlignment string
	// stroke-break (svgpaint).
	StrokeBreak string
	// stroke-color (svgpaint).
	StrokeColor string
	// stroke-dash-corner (svgpaint).
	StrokeDashCorner string
	// stroke-dash-justify (svgpaint).
	StrokeDashJustify string
	// stroke-dashadjust (svgpaint).
	StrokeDashAdjust string
	// stroke-dashcorner (svgpaint).
	StrokeDashCorner2 string
	// stroke-image (svgpaint).
	StrokeImage string
	// stroke-origin (svgpaint).
	StrokeOrigin string
	// stroke-position (svgpaint).
	StrokePosition string
	// stroke-repeat (svgpaint).
	StrokeRepeat string
	// stroke-size (svgpaint).
	StrokeSize string
	// cue (speech).
	Cue string
	// cue-before (speech).
	CueBefore string
	// cue-after (speech).
	CueAfter string
	// pause (speech).
	Pause string
	// pause-before (speech).
	PauseBefore string
	// pause-after (speech).
	PauseAfter string
	// rest (speech).
	Rest string
	// rest-before (speech).
	RestBefore string
	// rest-after (speech).
	RestAfter string
	// speak (speech).
	Speak string
	// speak-as (speech).
	SpeakAs string
	// voice-balance (speech).
	VoiceBalance string
	// voice-duration (speech).
	VoiceDuration string
	// voice-family (speech).
	VoiceFamily string
	// voice-pitch (speech).
	VoicePitch string
	// voice-range (speech).
	VoiceRange string
	// voice-rate (speech).
	VoiceRate string
	// voice-stress (speech).
	VoiceStress string
	// voice-volume (speech).
	VoiceVolume string
	// overflow-anchor (scroll).
	OverflowAnchor string
	// overscroll-behavior (scroll).
	OverscrollBehavior string
	// overscroll-behavior-block (scroll).
	OverscrollBehaviorBlock string
	// overscroll-behavior-inline (scroll).
	OverscrollBehaviorInline string
	// overscroll-behavior-x (scroll).
	OverscrollBehaviorX string
	// overscroll-behavior-y (scroll).
	OverscrollBehaviorY string
	// scroll-axis-lock (scroll).
	ScrollAxisLock string
	// scroll-behavior (scroll).
	ScrollBehavior string
	// scroll-initial-target (scroll).
	ScrollInitialTarget string
	// scroll-marker-group (scroll).
	ScrollMarkerGroup string
	// scroll-margin-block (scroll).
	ScrollMarginBlock string
	// scroll-margin-block-end (scroll).
	ScrollMarginBlockEnd string
	// scroll-margin-block-start (scroll).
	ScrollMarginBlockStart string
	// scroll-margin-inline (scroll).
	ScrollMarginInline string
	// scroll-margin-inline-end (scroll).
	ScrollMarginInlineEnd string
	// scroll-margin-inline-start (scroll).
	ScrollMarginInlineStart string
	// scroll-padding (scroll).
	ScrollPadding string
	// scroll-padding-block (scroll).
	ScrollPaddingBlock string
	// scroll-padding-block-end (scroll).
	ScrollPaddingBlockEnd string
	// scroll-padding-block-start (scroll).
	ScrollPaddingBlockStart string
	// scroll-padding-bottom (scroll).
	ScrollPaddingBottom string
	// scroll-padding-inline (scroll).
	ScrollPaddingInline string
	// scroll-padding-inline-end (scroll).
	ScrollPaddingInlineEnd string
	// scroll-padding-inline-start (scroll).
	ScrollPaddingInlineStart string
	// scroll-padding-left (scroll).
	ScrollPaddingLeft string
	// scroll-padding-right (scroll).
	ScrollPaddingRight string
	// scroll-padding-top (scroll).
	ScrollPaddingTop string
	// scroll-snap-align (scroll).
	ScrollSnapAlign string
	// scroll-snap-stop (scroll).
	ScrollSnapStop string
	// scroll-snap-type (scroll).
	ScrollSnapType string
	// scroll-target-group (scroll).
	ScrollTargetGroup string
	// scrollbar-color (scroll).
	ScrollbarColor string
	// scrollbar-gutter (scroll).
	ScrollbarGutter string
	// scrollbar-width (scroll).
	ScrollbarWidth string
}

// Declared property groups. A group owns one normalizer file.
const (
	declaredGroupNav    = "nav"
	declaredGroupRead   = "read"
	declaredGroupShapes = "shapes"
	declaredGroupSvg    = "svg"
	declaredGroupMotion = "motion"
	declaredGroupFrag   = "frag"
	declaredGroupDraft  = "draft"
)

// Property names the declared store owns. The five bookmark and footnote
// names reuse the constants their own files define.
const (
	declPropCaret                     = "caret"
	declPropCaretAnimation            = "caret-animation"
	declPropCaretShape                = "caret-shape"
	declPropFieldSizing               = "field-sizing"
	declPropInputSecurity             = "input-security"
	declPropNavUp                     = "nav-up"
	declPropNavDown                   = "nav-down"
	declPropNavLeft                   = "nav-left"
	declPropNavRight                  = "nav-right"
	declPropSliderOrientation         = "slider-orientation"
	declPropSpatialNavigationAction   = "spatial-navigation-action"
	declPropSpatialNavigationContain  = "spatial-navigation-contain"
	declPropSpatialNavigationFunction = "spatial-navigation-function"
	declPropWindowDrag                = "window-drag"
	declPropWillChange                = "will-change"
	declPropWebkitAppearance          = "-webkit-appearance"       //nolint:gosec // CSS property name, not a credential
	declPropWebkitUserSelect          = "-webkit-user-select"      //nolint:gosec // CSS property name, not a credential
	declPropWebkitTextSizeAdjust      = "-webkit-text-size-adjust" //nolint:gosec // CSS property name, not a credential
	declPropTextSizeAdjust            = "text-size-adjust"
	declPropImageAnimation            = "image-animation"
	declPropAppearance                = "appearance"
	declPropCaretColor                = "caret-color"
	declPropCursor                    = "cursor"
	declPropPointerEvents             = "pointer-events"
	declPropResize                    = "resize"
	declPropTouchAction               = "touch-action"
	declPropUserSelect                = "user-select"
	declPropReadingFlow               = "reading-flow"
	declPropReadingOrder              = "reading-order"
	declPropOverlay                   = "overlay"
	declPropBackgroundAttachment      = "background-attachment"
	declPropBackgroundTbd             = "background-tbd"
	declPropBorderClip                = "border-clip"
	declPropBorderTopClip             = "border-top-clip"
	declPropBorderRightClip           = "border-right-clip"
	declPropBorderBottomClip          = "border-bottom-clip"
	declPropBorderLeftClip            = "border-left-clip"
	declPropBorderBlockClip           = "border-block-clip"
	declPropBorderBlockStartClip      = "border-block-start-clip"
	declPropBorderBlockEndClip        = "border-block-end-clip"
	declPropBorderInlineClip          = "border-inline-clip"
	declPropBorderInlineStartClip     = "border-inline-start-clip"
	declPropBorderInlineEndClip       = "border-inline-end-clip"
	declPropBorderBoundary            = "border-boundary"
	declPropBorderLimit               = "border-limit"
	declPropBorderShape               = "border-shape"
	declPropTextFit                   = "text-fit"
	declPropFloatDefer                = "float-defer"
	declPropShapeImageThreshold       = "shape-image-threshold"
	declPropColumnRuleVisibilityItems = "column-rule-visibility-items"
	declPropTextRendering             = "text-rendering"
	declPropLightingColor             = "lighting-color"
	declPropGlyphOrientationVertical  = "glyph-orientation-vertical"
	declPropBaselineShift             = "baseline-shift"
	declPropMarkerSide                = "marker-side"
	declPropTextAnchor                = "text-anchor"
	declPropOffset                    = "offset"
	declPropOffsetAnchor              = "offset-anchor"
	declPropOffsetDistance            = "offset-distance"
	declPropOffsetPath                = "offset-path"
	declPropOffsetPosition            = "offset-position"
	declPropOffsetRotate              = "offset-rotate"
	declPropCopyInto                  = "copy-into"
	declPropBlockEllipsis             = "block-ellipsis"
)

// declaredPropCount is the number of stored properties.
const declaredPropCount = 157

var cachedDeclaredPropNames = buildDeclaredPropNames()

// declaredPropNames lists every stored property.
func declaredPropNames() []string {
	return cachedDeclaredPropNames
}

func buildDeclaredPropNames() []string {
	out := make([]string, 0, declaredPropCount)
	out = append(out, declaredNavNames()...)
	out = append(out, declaredReadNames()...)
	out = append(out, declaredShapesNames()...)
	out = append(out, declaredSvgNames()...)
	out = append(out, declaredMotionNames()...)
	out = append(out, declaredFragNames()...)
	out = append(out, declaredDraftNames()...)
	out = append(out, declaredSvgPaintNames()...)
	out = append(out, declaredSpeechNames()...)
	out = append(out, declaredScrollNames()...)

	return out
}

// declaredNavNames lists the stored nav properties.
func declaredNavNames() []string {
	return []string{
		declPropCaret,
		declPropCaretAnimation,
		declPropCaretShape,
		declPropFieldSizing,
		declPropInputSecurity,
		declPropNavUp,
		declPropNavDown,
		declPropNavLeft,
		declPropNavRight,
		declPropSliderOrientation,
		declPropSpatialNavigationAction,
		declPropSpatialNavigationContain,
		declPropSpatialNavigationFunction,
		declPropWindowDrag,
		declPropWillChange,
		declPropWebkitAppearance,
		declPropWebkitUserSelect,
		declPropWebkitTextSizeAdjust,
		declPropTextSizeAdjust,
		declPropImageAnimation,
		declPropAppearance,
		declPropCaretColor,
		declPropCursor,
		declPropPointerEvents,
		declPropResize,
		declPropTouchAction,
		declPropUserSelect,
	}
}

// declaredReadNames lists the stored read properties.
func declaredReadNames() []string {
	return []string{
		declPropReadingFlow,
		declPropReadingOrder,
		declPropOverlay,
		declPropBackgroundAttachment,
		declPropBackgroundTbd,
	}
}

// declaredShapesNames lists the stored shapes properties.
func declaredShapesNames() []string {
	return []string{
		declPropBorderClip,
		declPropBorderTopClip,
		declPropBorderRightClip,
		declPropBorderBottomClip,
		declPropBorderLeftClip,
		declPropBorderBlockClip,
		declPropBorderBlockStartClip,
		declPropBorderBlockEndClip,
		declPropBorderInlineClip,
		declPropBorderInlineStartClip,
		declPropBorderInlineEndClip,
		declPropBorderBoundary,
		declPropBorderLimit,
		declPropBorderShape,
		declPropTextFit,
		declPropFloatDefer,
		declPropShapeImageThreshold,
		declPropColumnRuleVisibilityItems,
	}
}

// declaredSvgNames lists the stored svg properties.
func declaredSvgNames() []string {
	return []string{
		declPropTextRendering,
		declPropLightingColor,
		declPropGlyphOrientationVertical,
		declPropBaselineShift,
		declPropMarkerSide,
		declPropTextAnchor,
	}
}

// declaredMotionNames lists the stored motion properties.
func declaredMotionNames() []string {
	return []string{
		declPropOffset,
		declPropOffsetAnchor,
		declPropOffsetDistance,
		declPropOffsetPath,
		declPropOffsetPosition,
		declPropOffsetRotate,
	}
}

// declaredFragNames lists the stored frag properties.
func declaredFragNames() []string {
	return []string{
		bookmarkLabelProp,
		bookmarkLevelProp,
		bookmarkStateProp,
		footnotePropDisplay,
		footnotePropPolicy,
		declPropCopyInto,
		declPropBlockEllipsis,
	}
}

var cachedDeclaredInheritedNames = append([]string{
	declPropCaretAnimation,
	declPropCaretShape,
	declPropCaretColor,
	declPropCursor,
	declPropPointerEvents,
	declPropWebkitTextSizeAdjust,
	declPropTextSizeAdjust,
	declPropImageAnimation,
	declPropTextRendering,
	declPropGlyphOrientationVertical,
	declPropMarkerSide,
	declPropTextAnchor,
	declPropBlockEllipsis,
}, append(append(append(declaredDraftInheritedNames(), declaredSvgPaintNames()...), declaredSpeechInheritedNames()...), declaredScrollInheritedNames()...)...)

// declaredInheritedNames lists the properties that inherit by default.
func declaredInheritedNames() []string {
	return cachedDeclaredInheritedNames
}

// declaredInheritsByDefault reports whether prop inherits when unset.
func declaredInheritsByDefault(prop string) bool {
	switch prop {
	case declPropCaretAnimation, declPropCaretShape, declPropCaretColor, declPropCursor, declPropPointerEvents,
		declPropWebkitTextSizeAdjust, declPropTextSizeAdjust,
		declPropImageAnimation, declPropTextRendering, declPropGlyphOrientationVertical,
		declPropMarkerSide, declPropTextAnchor, declPropBlockEllipsis:
		return true
	}

	return declaredDraftInherits(prop) || declaredSvgPaintProp(prop) || declaredSpeechInherits(prop) || declaredScrollInherits(prop)
}

// declaredGroupOf returns the group of a stored property, or "".
func declaredGroupOf(prop string) string {
	switch prop {
	case declPropCaret, declPropCaretAnimation, declPropCaretShape, declPropFieldSizing,
		declPropInputSecurity, declPropNavUp, declPropNavDown, declPropNavLeft, declPropNavRight,
		declPropSliderOrientation, declPropSpatialNavigationAction, declPropSpatialNavigationContain,
		declPropSpatialNavigationFunction, declPropWindowDrag, declPropWillChange,
		declPropWebkitAppearance, declPropWebkitUserSelect, declPropWebkitTextSizeAdjust,
		declPropTextSizeAdjust, declPropImageAnimation, declPropAppearance, declPropCaretColor, declPropCursor,
		declPropPointerEvents, declPropResize, declPropTouchAction, declPropUserSelect:
		return declaredGroupNav
	case declPropReadingFlow, declPropReadingOrder, declPropOverlay, declPropBackgroundAttachment,
		declPropBackgroundTbd:
		return declaredGroupRead
	case declPropBorderClip, declPropBorderTopClip, declPropBorderRightClip, declPropBorderBottomClip,
		declPropBorderLeftClip, declPropBorderBlockClip, declPropBorderBlockStartClip,
		declPropBorderBlockEndClip, declPropBorderInlineClip, declPropBorderInlineStartClip,
		declPropBorderInlineEndClip, declPropBorderBoundary, declPropBorderLimit, declPropBorderShape,
		declPropTextFit, declPropFloatDefer, declPropShapeImageThreshold,
		declPropColumnRuleVisibilityItems:
		return declaredGroupShapes
	case declPropTextRendering, declPropLightingColor, declPropGlyphOrientationVertical,
		declPropBaselineShift, declPropMarkerSide, declPropTextAnchor:
		return declaredGroupSvg
	case declPropOffset, declPropOffsetAnchor, declPropOffsetDistance, declPropOffsetPath,
		declPropOffsetPosition, declPropOffsetRotate:
		return declaredGroupMotion
	case bookmarkLabelProp, bookmarkLevelProp, bookmarkStateProp, footnotePropDisplay,
		footnotePropPolicy, declPropCopyInto, declPropBlockEllipsis:
		return declaredGroupFrag
	}

	if declaredDraftProp(prop) {
		return declaredGroupDraft
	}

	if declaredSvgPaintProp(prop) {
		return declaredGroupSvgPaint
	}

	if declaredSpeechProp(prop) {
		return declaredGroupSpeech
	}

	if declaredScrollProp(prop) {
		return declaredGroupScroll
	}

	return ""
}

// declaredField returns the stored field a property owns, or nil. Each group
// has its own switch, split into parts small enough to read.
func declaredField(store *declaredStyle, prop string) *string {
	switch declaredGroupOf(prop) {
	case declaredGroupNav:
		return declaredNavField(store, prop)
	case declaredGroupRead:
		return declaredReadField(store, prop)
	case declaredGroupShapes:
		return declaredShapesField(store, prop)
	case declaredGroupSvg:
		return declaredSvgField(store, prop)
	case declaredGroupMotion:
		return declaredMotionField(store, prop)
	case declaredGroupFrag:
		return declaredFragField(store, prop)
	case declaredGroupDraft:
		return declaredDraftField(store, prop)
	case declaredGroupSvgPaint:
		return declaredSvgPaintField(store, prop)
	case declaredGroupSpeech:
		return declaredSpeechField(store, prop)
	case declaredGroupScroll:
		return declaredScrollField(store, prop)
	}

	return nil
}

// declaredNavField returns the stored field of a nav property, or nil.
func declaredNavField(store *declaredStyle, prop string) *string {
	if field := declaredNavField1(store, prop); field != nil {
		return field
	}

	if field := declaredNavField2(store, prop); field != nil {
		return field
	}

	if field := declaredNavField3(store, prop); field != nil {
		return field
	}

	return nil
}

// declaredNavField1 returns the stored field of one slice of the nav properties, or nil.
func declaredNavField1(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropCaret:
		return &store.Caret
	case declPropCaretAnimation:
		return &store.CaretAnimation
	case declPropCaretShape:
		return &store.CaretShape
	case declPropFieldSizing:
		return &store.FieldSizing
	case declPropInputSecurity:
		return &store.InputSecurity
	case declPropNavUp:
		return &store.NavUp
	case declPropNavDown:
		return &store.NavDown
	case declPropNavLeft:
		return &store.NavLeft
	}

	return nil
}

// declaredNavField2 returns the stored field of one slice of the nav properties, or nil.
func declaredNavField2(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropNavRight:
		return &store.NavRight
	case declPropSliderOrientation:
		return &store.SliderOrientation
	case declPropSpatialNavigationAction:
		return &store.SpatialNavigationAction
	case declPropSpatialNavigationContain:
		return &store.SpatialNavigationContain
	case declPropSpatialNavigationFunction:
		return &store.SpatialNavigationFunction
	case declPropWindowDrag:
		return &store.WindowDrag
	case declPropWillChange:
		return &store.WillChange
	case declPropWebkitAppearance:
		return &store.WebkitAppearance
	}

	return nil
}

// declaredNavField3 returns the stored field of one slice of the nav properties, or nil.
func declaredNavField3(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropWebkitUserSelect:
		return &store.WebkitUserSelect
	case declPropWebkitTextSizeAdjust:
		return &store.WebkitTextSizeAdjust
	case declPropTextSizeAdjust:
		return &store.TextSizeAdjust
	case declPropImageAnimation:
		return &store.ImageAnimation
	}

	return declaredUIField(store, prop)
}

// declaredUIField returns the stored field of one user-interface property, or nil.
func declaredUIField(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropAppearance:
		return &store.Appearance
	case declPropCaretColor:
		return &store.CaretColor
	case declPropCursor:
		return &store.Cursor
	case declPropPointerEvents:
		return &store.PointerEvents
	case declPropResize:
		return &store.Resize
	case declPropTouchAction:
		return &store.TouchAction
	case declPropUserSelect:
		return &store.UserSelect
	}

	return nil
}

// declaredReadField returns the stored field of a read property, or nil.
func declaredReadField(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropReadingFlow:
		return &store.ReadingFlow
	case declPropReadingOrder:
		return &store.ReadingOrder
	case declPropOverlay:
		return &store.Overlay
	case declPropBackgroundAttachment:
		return &store.BackgroundAttachment
	case declPropBackgroundTbd:
		return &store.BackgroundTbd
	}

	return nil
}

// declaredShapesField returns the stored field of a shapes property, or nil.
func declaredShapesField(store *declaredStyle, prop string) *string {
	if field := declaredShapesField1(store, prop); field != nil {
		return field
	}

	if field := declaredShapesField2(store, prop); field != nil {
		return field
	}

	if field := declaredShapesField3(store, prop); field != nil {
		return field
	}

	return nil
}

// declaredShapesField1 returns the stored field of one slice of the shapes properties, or nil.
func declaredShapesField1(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropBorderClip:
		return &store.BorderClip
	case declPropBorderTopClip:
		return &store.BorderTopClip
	case declPropBorderRightClip:
		return &store.BorderRightClip
	case declPropBorderBottomClip:
		return &store.BorderBottomClip
	case declPropBorderLeftClip:
		return &store.BorderLeftClip
	case declPropBorderBlockClip:
		return &store.BorderBlockClip
	case declPropBorderBlockStartClip:
		return &store.BorderBlockStartClip
	case declPropBorderBlockEndClip:
		return &store.BorderBlockEndClip
	}

	return nil
}

// declaredShapesField2 returns the stored field of one slice of the shapes properties, or nil.
func declaredShapesField2(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropBorderInlineClip:
		return &store.BorderInlineClip
	case declPropBorderInlineStartClip:
		return &store.BorderInlineStartClip
	case declPropBorderInlineEndClip:
		return &store.BorderInlineEndClip
	case declPropBorderBoundary:
		return &store.BorderBoundary
	case declPropBorderLimit:
		return &store.BorderLimit
	case declPropBorderShape:
		return &store.BorderShape
	case declPropTextFit:
		return &store.TextFit
	case declPropFloatDefer:
		return &store.FloatDefer
	}

	return nil
}

// declaredShapesField3 returns the stored field of one slice of the shapes properties, or nil.
func declaredShapesField3(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropShapeImageThreshold:
		return &store.ShapeImageThreshold
	case declPropColumnRuleVisibilityItems:
		return &store.ColumnRuleVisibilityItems
	}

	return nil
}

// declaredSvgField returns the stored field of a svg property, or nil.
func declaredSvgField(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropTextRendering:
		return &store.TextRendering
	case declPropLightingColor:
		return &store.LightingColor
	case declPropGlyphOrientationVertical:
		return &store.GlyphOrientationVertical
	case declPropBaselineShift:
		return &store.BaselineShift
	case declPropMarkerSide:
		return &store.MarkerSide
	case declPropTextAnchor:
		return &store.TextAnchor
	}

	return nil
}

// declaredMotionField returns the stored field of a motion property, or nil.
func declaredMotionField(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropOffset:
		return &store.Offset
	case declPropOffsetAnchor:
		return &store.OffsetAnchor
	case declPropOffsetDistance:
		return &store.OffsetDistance
	case declPropOffsetPath:
		return &store.OffsetPath
	case declPropOffsetPosition:
		return &store.OffsetPosition
	case declPropOffsetRotate:
		return &store.OffsetRotate
	}

	return nil
}

// declaredFragField returns the stored field of a frag property, or nil.
func declaredFragField(store *declaredStyle, prop string) *string {
	switch prop {
	case bookmarkLabelProp:
		return &store.BookmarkLabel
	case bookmarkLevelProp:
		return &store.BookmarkLevel
	case bookmarkStateProp:
		return &store.BookmarkState
	case footnotePropDisplay:
		return &store.FootnoteDisplay
	case footnotePropPolicy:
		return &store.FootnotePolicy
	case declPropCopyInto:
		return &store.CopyInto
	case declPropBlockEllipsis:
		return &store.BlockEllipsis
	}

	return nil
}
