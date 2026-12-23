package layout

// emptyExtra is the shared zero extra for ops that never set a rare payload.
// Writers must detach before mutating so the singleton stays zero.
var emptyExtra = &opExtra{}

// opExtra holds display-list payloads that are empty on the report fixture
// (no images, URIs, transforms, or structure tags on typical fill/text/grid
// ops). Embedding it keeps field names (op.URI, op.Image) while the hot Op
// record stays at 256 bytes.
type opExtra struct {
	// FootnoteCall and FootnoteRise mark a footnote call (footnote_flow.go).
	FootnoteCall int
	FootnoteRise float64
	URI          string
	Image        []byte
	ImgW, ImgH   int
	// imgDigest caches the FNV-1a 64-bit hash of Image so MixExtraStamp runs in
	// O(1) instead of rehashing megabytes of image payloads on every tick diff.
	imgDigest     uint64
	imgDigestLen  int
	imgDigestSet  bool
	Alt           string
	Xform         Matrix2D
	Projective    ProjectiveTransform
	HasProjective bool
	Path          DisplayPath
	HasPath       bool
	GlyphBasis    GlyphBasis
	HasGlyphBasis bool
	BlendMode     string
	PaintOpacity  float64
	TextTransform string
	TextLanguage  string
	TextAutospace string
	// ImageRendering is the image-rendering keyword of an image op. Empty
	// means auto.
	ImageRendering string
	// TextStrokeWidth and TextStrokeColor are the glyph outline of a text op.
	TextStrokeWidth float64
	TextStrokeColor [3]float64
	// TextStrokeAlpha is the alpha of the outline color. 0 means unset (opaque);
	// a fully transparent outline stores minTextAlpha.
	TextStrokeAlpha float64
	// TextFlatAlpha is the alpha of the run color under a TextFill. 0 means
	// unset (opaque).
	TextFlatAlpha float64
	// TextWordSpacing is extra advance after each space in points.
	TextWordSpacing float64
	// TextFill and TextStrokeFill are the gradient images that paint the
	// glyphs and the outline of a text op (text_fill.go). Nil for a flat run.
	TextFill       *TextFill
	TextStrokeFill *TextFill
	// TextFillTint is a host-set recolor of the gradient or image TextFill:
	// red, green and blue 0..1, and the mix 0..1 of the way toward that
	// color. A zero mix means no tint (text_fill.go, SetTextFillTint).
	TextFillTint [4]float64
	// TextShadow marks a text-shadow copy of a run. Layout reads it to let
	// shadows sit inside a gradient text group (text_fill.go); it is not a
	// paint input, so the op comparison and stamp ignore it.
	TextShadow bool
	// FontFeatures is the canonical OpenType feature list string built from
	// font-feature-settings / font-kerning / font-variant-* for the shaper.
	FontFeatures string
	NoFakeBold   bool
	// UprightText marks a vertical run whose glyphs stand upright
	// (inline_vertical_upright.go).
	UprightText bool
	// IsOutline marks CSS outline operations, which paint above descendant
	// content even though ordinary backgrounds and borders paint below it.
	IsOutline bool
	// BlendGroup is the owning CSS element group for masks, blending, or
	// isolation. GroupMark flags begin/end boundary markers that
	// carry the group without painting.
	BlendGroup *BlendGroup
	GroupMark  uint8
	// CornerPath holds the command list for an OpPath operation. Nil for
	// every other kind. It lives here, not on the hot Op record, so that
	// record stays at 256 bytes.
	CornerPath *CornerPath
	// BgFixed marks a background-attachment: fixed template op (see
	// background_fixed.go). Nil on every other op.
	BgFixed *BgFixedInfo
	// CanvasBackground marks the root canvas default fill: the opaque rect a
	// dark color-scheme root contributes. Read it with IsCanvasBackground.
	// It is the canvas background, not an element background (CSS
	// Backgrounds 3 §2.11.2 gives the root's background to the canvas, whose
	// painting area is the whole canvas), so a consumer that paginates the
	// display list paints it across every page while a consumer painting one
	// canvas paints it once. Regular element backgrounds never set it, so
	// the two stay distinguishable.
	CanvasBackground bool
	// CanvasLayer marks an author background that propagates to the canvas
	// (root, or body when the root has none). It only affects paint order
	// (below negative z-index descendants); geometry is untouched.
	CanvasLayer bool
	// CanvasFill marks the background color fill that propagates to the
	// canvas; a paginating host paints it over every page.
	CanvasFill bool
	// StackCtxID and StackCtxParentID stamp the innermost stacking context.
	StackCtxID       int32
	StackCtxParentID int32
	// Pristine is the operation as it stood before FinalizeDisplayOps baked
	// its 3D projection into final geometry. A restamp pass restores it and
	// stamps again, because a projective map cannot be recovered from the
	// flattened path it produced. Nil on every op that was never projected,
	// so the common op pays one pointer.
	Pristine *Op
	// OverflowClip is the nearest ancestor overflow padding box in canvas
	// points. Geometry clipping bakes the clip into the op bounds, which a
	// later transform moves away; a host painting the op through a matrix
	// must intersect the paint with this rect instead. Set only for ops the
	// motion driver stamps (see SetOverflowClip); the common op pays
	// nothing.
	ClipX, ClipY, ClipW, ClipH float64
	HasClip                    bool
}

func (op *Op) detachExtra() *opExtra {
	if op.opExtra == nil || op.opExtra == emptyExtra {
		extra := new(opExtra)
		op.opExtra = extra

		return extra
	}

	return op.opExtra
}

// ownExtraCopy replaces a shared payload pointer with a private struct copy
// without deep-copying slice payloads. Copying an Op value shares *opExtra;
// callers that keep multiple mutable ops (background tiles) call this before
// writing so one op's payload update cannot touch siblings. Shared Image,
// Path, and CornerPath values stay read-only until replaced.
func (op *Op) ownExtraCopy() {
	if op.opExtra == nil || op.opExtra == emptyExtra {
		return
	}

	cp := *op.opExtra
	op.opExtra = &cp
}

func (op Op) detachedExtraCopy() *opExtra {
	if op.opExtra == nil || op.opExtra == emptyExtra {
		return new(opExtra)
	}

	cp := *op.opExtra
	cp.Image = append([]byte(nil), cp.Image...)
	cp.Path.Points = append([]DisplayPoint(nil), cp.Path.Points...)
	cp.CornerPath = cloneCornerPath(cp.CornerPath)

	return &cp
}

func (op Op) withWordSpacing(points float64) Op {
	if points == 0 {
		return op
	}

	extra := op.detachedExtraCopy()
	extra.TextWordSpacing = points
	op.opExtra = extra

	return op
}

// TextWordSpacing returns the op's word spacing in points, 0 when unset.
func (op Op) TextWordSpacing() float64 {
	if op.opExtra == nil {
		return 0
	}

	return op.opExtra.TextWordSpacing
}

func (op *Op) bindEmptyExtra() {
	if op.opExtra == nil {
		op.opExtra = emptyExtra
	}
}

func (op *Op) setOutline() {
	op.detachExtra().IsOutline = true
}

func (op *Op) isOutline() bool {
	return op != nil && op.opExtra != nil && op.opExtra.IsOutline
}

// setCanvasBackground marks the op as the root canvas default fill.
func (op *Op) setCanvasBackground() {
	op.detachExtra().CanvasBackground = true
}

// BindEmptyExtra points a nil extra at the shared zero extra so readers in
// other packages can load BlendMode, Xform, and Image without panicking.
func (op *Op) BindEmptyExtra() { op.bindEmptyExtra() }

func (op *Op) setURI(uri string) {
	if uri == "" {
		if op.opExtra == nil || op.opExtra == emptyExtra {
			return
		}

		op.detachExtra().URI = ""

		return
	}

	op.detachExtra().URI = uri
}

// SetURI writes the link target, allocating a unique extra if needed.
func (op *Op) SetURI(uri string) { op.setURI(uri) }

// SetBlendMode writes the CSS blend mode, allocating a unique extra if needed.
func (op *Op) SetBlendMode(mode string) { op.setBlendMode(mode) }

// SetXform writes the baked CSS transform and marks it set.
func (op *Op) SetXform(matrix Matrix2D) {
	op.setXform(matrix)
	op.XformSet = true
}

// SetOverflowClip records the ancestor overflow padding box in canvas points.
// A host painting the op through a transform intersects the paint with this
// rect; geometry baking alone cannot hold the clip still while the matrix
// moves the op. Nil-safe on read; writing allocates a unique extra.
func (op *Op) SetOverflowClip(x, y, w, h float64) {
	extra := op.detachExtra()
	extra.ClipX, extra.ClipY, extra.ClipW, extra.ClipH = x, y, w, h
	extra.HasClip = true
}

// OverflowClip reads the clip SetOverflowClip recorded. It reports false
// when no clip was recorded or the op carries no extra.
func (op *Op) OverflowClip() (float64, float64, float64, float64, bool) {
	if op == nil || op.opExtra == nil || !op.opExtra.HasClip {
		return 0, 0, 0, 0, false
	}

	return op.opExtra.ClipX, op.opExtra.ClipY, op.opExtra.ClipW, op.opExtra.ClipH, true
}

// setProjectiveTransform keeps the plane projection inside Blinkless until
// FinalizeDisplayOps turns it into drawing geometry.
func (op *Op) setProjectiveTransform(matrix ProjectiveTransform) {
	extra := op.detachExtra()
	extra.Projective = matrix
	extra.HasProjective = true
}

func (op *Op) setDisplayPath(points []DisplayPoint, closed bool) {
	extra := op.detachExtra()
	extra.Path = DisplayPath{Points: points, Closed: closed}
	extra.HasPath = len(points) > 0
}

func (op *Op) setGlyphBasis(matrix Matrix2D) {
	extra := op.detachExtra()
	extra.GlyphBasis = GlyphBasis{A: matrix.A, B: matrix.B, C: matrix.C, D: matrix.D}
	extra.HasGlyphBasis = true
}

func (op *Op) clearProjectiveTransform() {
	if op == nil || op.opExtra == nil || !op.opExtra.HasProjective {
		return
	}

	op.detachExtra().HasProjective = false
}

// SetTextTransform writes the CSS text-transform, allocating a unique extra if needed.
func (op *Op) SetTextTransform(value string) { op.setTextTransform(value) }

// SetTextLanguage writes the CSS font-language-override tag, allocating a
// unique extra if needed. Empty and "normal" mean no shaping override.
func (op *Op) SetTextLanguage(value string) { op.setTextLanguage(value) }

// TextLanguage returns the op's OpenType language override, or "" when the op
// carries none. Ops that never bound an extra read as no override.
func (op Op) TextLanguage() string {
	if op.opExtra == nil {
		return ""
	}

	return op.opExtra.TextLanguage
}

// SetFontFeatures writes the OpenType feature list string for shaping.
func (op *Op) SetFontFeatures(value string) { op.setFontFeatures(value) }

// FontFeatures returns the op's OpenType feature settings string, or "" when
// the op carries none.
func (op Op) FontFeatures() string {
	if op.opExtra == nil {
		return ""
	}

	return op.opExtra.FontFeatures
}

// TextAutospace returns the text-autospace value carried by a text op.
func (op Op) TextAutospace() string {
	if op.opExtra == nil {
		return ""
	}

	return op.opExtra.TextAutospace
}

// SetPaintOpacity writes element opacity, allocating a unique extra if needed.
func (op *Op) SetPaintOpacity(value float64) { op.setPaintOpacity(value) }

// Clone returns a copy whose extra payload does not alias op.
func (op Op) Clone() Op {
	op.opExtra = op.detachedExtraCopy()

	return op
}

func (op *Op) setImage(data []byte, width, height int, alt string) {
	extra := op.detachExtra()
	extra.Image = data
	extra.ImgW = width
	extra.ImgH = height
	extra.imgDigest = imageBytesDigest(data)
	extra.imgDigestLen = len(data)
	extra.imgDigestSet = true
	extra.Alt = alt
}

func (op *Op) setBlendMode(mode string) {
	if mode == "" || mode == blendNormal {
		if op.opExtra == nil || op.opExtra == emptyExtra {
			return
		}

		op.detachExtra().BlendMode = mode

		return
	}

	op.detachExtra().BlendMode = mode
}

func (op *Op) setTextTransform(value string) {
	if value == "" || value == textTransformNone {
		if op.opExtra == nil || op.opExtra == emptyExtra {
			return
		}

		op.detachExtra().TextTransform = value

		return
	}

	op.detachExtra().TextTransform = value
}

func (op *Op) setTextLanguage(value string) {
	if value == fontVariantNormal {
		value = ""
	}

	if value == "" {
		if op.opExtra == nil || op.opExtra == emptyExtra {
			return
		}

		op.detachExtra().TextLanguage = ""

		return
	}

	op.detachExtra().TextLanguage = value
}

func (op *Op) setFontFeatures(value string) {
	if value == "" {
		if op.opExtra == nil || op.opExtra == emptyExtra {
			return
		}

		op.detachExtra().FontFeatures = ""

		return
	}

	op.detachExtra().FontFeatures = value
}

func (op *Op) setPaintOpacity(value float64) {
	if value <= 0 || value >= 1 {
		if op.opExtra == nil || op.opExtra == emptyExtra {
			return
		}

		op.detachExtra().PaintOpacity = 0

		return
	}

	op.detachExtra().PaintOpacity = value
}

func (op *Op) setXform(matrix Matrix2D) {
	op.detachExtra().Xform = matrix
}

func (op Op) withImage(data []byte, width, height int, alt string) Op {
	extra := op.detachedExtraCopy()
	extra.Image = data
	extra.ImgW = width
	extra.ImgH = height
	extra.imgDigest = imageBytesDigest(data)
	extra.imgDigestLen = len(data)
	extra.imgDigestSet = true
	extra.Alt = alt
	op.opExtra = extra

	return op
}

func (op Op) withURI(uri string) Op {
	if uri == "" {
		return op
	}

	extra := op.detachedExtraCopy()
	extra.URI = uri
	op.opExtra = extra

	return op
}

func (op Op) withBlendMode(mode string) Op {
	if mode == "" || mode == blendNormal {
		return op
	}

	extra := op.detachedExtraCopy()
	extra.BlendMode = mode
	op.opExtra = extra

	return op
}

func (op Op) withTextTransform(value string) Op {
	if value == "" || value == textTransformNone {
		return op
	}

	extra := op.detachedExtraCopy()
	extra.TextTransform = value
	op.opExtra = extra

	return op
}

func (op Op) withTextLanguage(value string) Op {
	if value == "" || value == fontVariantNormal {
		return op
	}

	extra := op.detachedExtraCopy()
	extra.TextLanguage = value
	op.opExtra = extra

	return op
}

func (op Op) withFontFeatures(value string) Op {
	if value == "" {
		return op
	}

	extra := op.detachedExtraCopy()
	extra.FontFeatures = value
	op.opExtra = extra

	return op
}

func (op Op) withTextAutospace(value string) Op {
	if value == "" || value == textAutospaceNone {
		return op
	}

	extra := op.detachedExtraCopy()
	extra.TextAutospace = value
	op.opExtra = extra

	return op
}

// styleHasShapingFeatures reports whether sty can produce a non-empty
// OpenType feature list (fontShapingFeatureSettings) or language override
// (fontShapingLanguage). The common element sets none of the shaping fields,
// and building those strings costs a map, a slice, a closure, and several
// small splits per text run, so decorateTextOp checks this first and skips
// both computations when the answer is empty by construction. A true result
// only means "compute it"; every shaping keyword still decides the output.
func styleHasShapingFeatures(sty *ResolvedStyle) bool {
	if sty == nil {
		return false
	}

	if sty.font().FontKerning == fontKerningNone || sty.font().FontKerning == fontKerningNormal {
		return true
	}

	if sty.font().FontFeatureSettings != "" && sty.font().FontFeatureSettings != fontVariantNormal {
		return true
	}

	if sty.font().FontLanguageOverride != "" && sty.font().FontLanguageOverride != fontVariantNormal {
		return true
	}

	return fontVariantShapingSet(sty) || textRenderingHasShapingRequest(sty)
}

// fontVariantShapingSet reports whether any font-variant longhand carries a
// value beyond the initial one. Split from styleHasShapingFeatures so the
// per-run fast path stays a flat sequence of early returns.
func fontVariantShapingSet(sty *ResolvedStyle) bool {
	return isSetFontVariantValue(sty.font().FontVariantCaps) ||
		isSetFontVariantValue(sty.font().FontVariantLigatures) ||
		isSetFontVariantValue(sty.font().FontVariantNumeric) ||
		isSetFontVariantValue(sty.font().FontVariantPosition) ||
		isSetFontVariantValue(sty.font().FontVariantAlternates) ||
		isSetFontVariantValue(sty.font().FontVariantEastAsian)
}

// isSetFontVariantValue reports whether a font-variant longhand carries a
// value beyond the initial one. "" and "normal" never produce feature tags,
// so they skip shaping; anything else falls through to the full computation
// (which may still find nothing to emit).
func isSetFontVariantValue(value string) bool {
	return value != "" && value != fontVariantNormal
}

// decorateTextOp attaches language, OpenType features, and synthesis gates
// shared by every OpText emit site.
func decorateTextOp(paintOp Op, sty *ResolvedStyle) Op {
	if sty == nil {
		return paintOp
	}

	// The shaping strings are empty unless the element sets a shaping field
	// (see styleHasShapingFeatures); computing them unconditionally pays the
	// map/slice/split garbage on every default text run. The with* setters
	// are identity on "" so skipping the computation changes nothing.
	language, features := "", ""
	if styleHasShapingFeatures(sty) {
		language = fontShapingLanguage(sty)
		features = fontShapingFeatureSettings(sty)
	}

	paintOp = paintOp.withTextTransform(sty.inlineText().TextTransform).
		withTextLanguage(language).
		withFontFeatures(features).
		withTextAutospace(sty.inlineText().TextAutospace).
		withTextStroke(sty)

	if textOpDisablesFakeBold(sty) {
		paintOp.detachExtra().NoFakeBold = true
	}

	if needsFakeOblique(sty, paintOp.Font) {
		paintOp.FakeOblique = true
	}

	if r, g, b, ok := fontPaletteFill(sty, paintOp.Font); ok {
		paintOp.R, paintOp.G, paintOp.B = r, g, b
	} else if r, g, b, ok := fontVariantEmojiFill(sty, paintOp.Text); ok {
		paintOp.R, paintOp.G, paintOp.B = r, g, b
	}

	return paintOp
}

// cloneOpExtraInto copies src into dst the way detachedExtraCopy does: the
// image bytes, display path points, and corner path are owned by the copy,
// every other field is copied by value. cloneOps points dst at a slab slot
// instead of a fresh allocation.
func cloneOpExtraInto(dst, src *opExtra) {
	*dst = *src
	dst.Image = append([]byte(nil), src.Image...)
	dst.Path.Points = append([]DisplayPoint(nil), src.Path.Points...)
	dst.CornerPath = cloneCornerPath(src.CornerPath)
}

// cloneOpExtraIntoSharedImage copies src into dst while sharing the read-only
// Image backing array (capped at cap == len so caller appends never alias src).
// Used by batch relayout clones so hover patches do not re-copy megabytes of
// immutable encoded images on every pointer move.
func cloneOpExtraIntoSharedImage(dst, src *opExtra) {
	*dst = *src
	if len(src.Image) > 0 {
		dst.Image = src.Image[:len(src.Image):len(src.Image)]
	} else {
		dst.Image = nil
	}
	dst.Path.Points = append([]DisplayPoint(nil), src.Path.Points...)
	dst.CornerPath = cloneCornerPath(src.CornerPath)
}

// IsCanvasFill reports whether the op is the background color that propagates
// to the canvas. A paginating host paints that color over every page in place
// of the op's own rectangle.
func (op Op) IsCanvasFill() bool {
	return op.opExtra != nil && op.opExtra.CanvasFill
}

// setCanvasLayer marks the op as a propagated canvas background for paint
// order. Unlike setCanvasBackground it never changes geometry.
func (op *Op) setCanvasLayer() {
	op.detachExtra().CanvasLayer = true
}

// IsCanvasLayer reports whether the op paints in the canvas background layer.
func (op Op) IsCanvasLayer() bool {
	return op.opExtra != nil && op.opExtra.CanvasLayer
}
