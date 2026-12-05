package layout

import (
	"strconv"
	"strings"
)

// Property names of the draft group: CSS Rhythm, Line Grid, Flexbox 2,
// Sizing 4, Values 5 and MathML Core. The engine stores and exports each one
// as computed text on Box.Declared. flex-line-count, math-depth, math-style
// and math-shift are also read by layout (see draft_layout.go).
const (
	declPropBlockStep         = "block-step"
	declPropBlockStepAlign    = "block-step-align"
	declPropBlockStepInsert   = "block-step-insert"
	declPropBlockStepRound    = "block-step-round"
	declPropBlockStepSize     = "block-step-size"
	declPropLineHeightStep    = "line-height-step"
	declPropBoxSnap           = "box-snap"
	declPropLineGrid          = "line-grid"
	declPropLineSnap          = "line-snap"
	declPropFlexLineCount     = "flex-line-count"
	declPropFrameSizing       = "frame-sizing"
	declPropMinIntrinsicSizes = "min-intrinsic-sizing"
	declPropInterpolateSize   = "interpolate-size"
	declPropMathDepth         = "math-depth"
	declPropMathShift         = "math-shift"
	declPropMathStyle         = "math-style"
)

const (
	mathKeywordNormal  = "normal"
	mathKeywordCompact = "compact"
	mathKeywordAutoAdd = "auto-add"
)

// declaredDraftNames lists the stored draft properties.
func declaredDraftNames() []string {
	return []string{
		declPropBlockStep,
		declPropBlockStepAlign,
		declPropBlockStepInsert,
		declPropBlockStepRound,
		declPropBlockStepSize,
		declPropLineHeightStep,
		declPropBoxSnap,
		declPropLineGrid,
		declPropLineSnap,
		declPropFlexLineCount,
		declPropFrameSizing,
		declPropMinIntrinsicSizes,
		declPropInterpolateSize,
		declPropMathDepth,
		declPropMathShift,
		declPropMathStyle,
	}
}

// declaredDraftInheritedNames lists the draft properties that inherit.
func declaredDraftInheritedNames() []string {
	return []string{
		declPropLineHeightStep,
		declPropLineGrid,
		declPropLineSnap,
		declPropInterpolateSize,
		declPropMathDepth,
		declPropMathShift,
		declPropMathStyle,
	}
}

// declaredDraftInherits reports whether a draft property inherits by default.
func declaredDraftInherits(prop string) bool {
	switch prop {
	case declPropLineHeightStep, declPropLineGrid, declPropLineSnap, declPropInterpolateSize,
		declPropMathDepth, declPropMathShift, declPropMathStyle:
		return true
	}

	return false
}

// declaredDraftProp reports whether prop belongs to the draft group.
func declaredDraftProp(prop string) bool {
	switch prop {
	case declPropBlockStep, declPropBlockStepAlign, declPropBlockStepInsert, declPropBlockStepRound,
		declPropBlockStepSize, declPropLineHeightStep, declPropBoxSnap, declPropLineGrid, declPropLineSnap,
		declPropFlexLineCount, declPropFrameSizing, declPropMinIntrinsicSizes, declPropInterpolateSize,
		declPropMathDepth, declPropMathShift, declPropMathStyle:
		return true
	}

	return false
}

// declaredDraftField returns the stored field of a draft property, or nil.
func declaredDraftField(store *declaredStyle, prop string) *string {
	if field := declaredDraftField1(store, prop); field != nil {
		return field
	}

	return declaredDraftField2(store, prop)
}

func declaredDraftField1(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropBlockStep:
		return &store.BlockStep
	case declPropBlockStepAlign:
		return &store.BlockStepAlign
	case declPropBlockStepInsert:
		return &store.BlockStepInsert
	case declPropBlockStepRound:
		return &store.BlockStepRound
	case declPropBlockStepSize:
		return &store.BlockStepSize
	case declPropLineHeightStep:
		return &store.LineHeightStep
	case declPropBoxSnap:
		return &store.BoxSnap
	case declPropLineGrid:
		return &store.LineGrid
	}

	return nil
}

func declaredDraftField2(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropLineSnap:
		return &store.LineSnap
	case declPropFlexLineCount:
		return &store.FlexLineCount
	case declPropFrameSizing:
		return &store.FrameSizing
	case declPropMinIntrinsicSizes:
		return &store.MinIntrinsicSizing
	case declPropInterpolateSize:
		return &store.InterpolateSize
	case declPropMathDepth:
		return &store.MathDepth
	case declPropMathShift:
		return &store.MathShift
	case declPropMathStyle:
		return &store.MathStyle
	}

	return nil
}

// normalizeDraftDeclared checks and normalizes the value of one draft
// property. It returns the canonical text, or false for an invalid value.
func normalizeDraftDeclared(prop, value string) (string, bool) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "", false
	}

	switch prop {
	case declPropBlockStep:
		return draftBlockStep(text)
	case declPropBlockStepAlign:
		return navOneKeyword(text, []string{"auto", "center", "start", "end"})
	case declPropBlockStepInsert:
		return navOneKeyword(text, []string{"margin-box", "padding-box", "content-box"})
	case declPropBlockStepRound:
		return navOneKeyword(text, []string{"up", "down", "nearest"})
	case declPropBlockStepSize:
		return draftNoneOrLength(text)
	case declPropLineHeightStep:
		return draftLength(text)
	case declPropBoxSnap:
		return navOneKeyword(text, []string{"none", "block-start", "block-end", "center", "baseline", "last-baseline"})
	case declPropLineGrid:
		return navOneKeyword(text, []string{"match-parent", "create"})
	case declPropLineSnap:
		return navOneKeyword(text, []string{"none", "baseline", "contain"})
	case declPropFlexLineCount:
		return draftPositiveInteger(text)
	case declPropFrameSizing:
		return navOneKeyword(text, []string{
			"auto", "content-width", "content-height", "content-block-size", "content-inline-size",
		})
	case declPropMinIntrinsicSizes:
		return draftMinIntrinsicSizing(text)
	case declPropInterpolateSize:
		return navOneKeyword(text, []string{"numeric-only", "allow-keywords"})
	case declPropMathDepth:
		return draftMathDepth(text)
	case declPropMathShift, declPropMathStyle:
		return navOneKeyword(text, []string{mathKeywordNormal, mathKeywordCompact})
	}

	return "", false
}

// draftLength accepts one non-negative length. A percentage is not a length.
func draftLength(text string) (string, bool) {
	if strings.ContainsAny(text, " \t") {
		return "", false
	}

	number, unit, ok := shapesLength(text)
	if !ok || unit == "%" {
		return "", false
	}

	if unit == "" {
		return "0", number == 0
	}

	return strings.ToLower(text), true
}

// draftNoneOrLength accepts none or one non-negative length.
func draftNoneOrLength(text string) (string, bool) {
	if strings.EqualFold(text, "none") {
		return "none", true
	}

	return draftLength(text)
}

// draftPositiveInteger accepts an integer of 1 or more.
func draftPositiveInteger(text string) (string, bool) {
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 {
		return "", false
	}

	return strconv.Itoa(n), true
}

// parseBlockStepParts splits the block-step shorthand into its four longhand
// values (size, insert, align, round), returning empty strings for omitted
// parts.
func parseBlockStepParts(text string) (string, string, string, string, bool) {
	var size, insert, align, round string

	for _, token := range strings.Fields(text) {
		lower := strings.ToLower(token)

		switch {
		case isOneOf(lower, "margin-box", "padding-box", "content-box"):
			if insert != "" {
				return "", "", "", "", false
			}

			insert = lower
		case isOneOf(lower, "center", "start", "end"):
			if align != "" {
				return "", "", "", "", false
			}

			align = lower
		case isOneOf(lower, "up", "down", "nearest"):
			if round != "" {
				return "", "", "", "", false
			}

			round = lower
		case lower == "auto":
			if align != "" {
				return "", "", "", "", false
			}

			align = lower
		default:
			if size != "" {
				return "", "", "", "", false
			}

			part, ok := draftNoneOrLength(lower)
			if !ok {
				return "", "", "", "", false
			}

			size = part
		}
	}

	if size == "" && insert == "" && align == "" && round == "" {
		return "", "", "", "", false
	}

	return size, insert, align, round, true
}

// draftBlockStep reads the block-step shorthand: each of size, insert, align
// and round at most once, in any order. The stored text lists them in the
// order size, insert, align, round. A part left out keeps its initial value
// and is not written.
func draftBlockStep(text string) (string, bool) {
	size, insert, align, round, ok := parseBlockStepParts(text)
	if !ok {
		return "", false
	}

	parts := make([]string, 0, 4)

	for _, part := range []string{size, insert, align, round} {
		if part != "" {
			parts = append(parts, part)
		}
	}

	return strings.Join(parts, " "), len(parts) > 0
}

// applyDraftShorthand expands block-step into block-step-size,
// block-step-insert, block-step-align, and block-step-round. Omitted parts
// reset to their CSS Rhythm Level 1 initial values (none, margin-box, auto,
// up), and CSS-wide keywords propagate to all four longhands.
func applyDraftShorthand(style *ResolvedStyle, prop, value string, parent *ResolvedStyle, hasParent bool) {
	if prop != declPropBlockStep {
		return
	}

	keyword := strings.ToLower(strings.TrimSpace(value))
	if cssWideKeyword(keyword) {
		for _, lp := range []string{
			declPropBlockStepSize, declPropBlockStepInsert,
			declPropBlockStepAlign, declPropBlockStepRound,
		} {
			applyDeclaredProps(style, lp, keyword, parent, hasParent)
		}

		return
	}

	size, insert, align, round, ok := parseBlockStepParts(strings.TrimSpace(value))
	if !ok {
		return
	}

	if size == "" {
		size = "none"
	}

	if insert == "" {
		insert = "margin-box"
	}

	if align == "" {
		align = "auto"
	}

	if round == "" {
		round = "up"
	}

	store := style.ensureDeclared()
	store.BlockStepSize = size
	store.BlockStepInsert = insert
	store.BlockStepAlign = align
	store.BlockStepRound = round
}

// draftMinIntrinsicSizing accepts legacy, or zero-if-scroll and
// zero-if-extrinsic in either order, each at most once.
func draftMinIntrinsicSizing(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 1 && fields[0] == "legacy" {
		return "legacy", true
	}

	var scroll, extrinsic bool

	for _, token := range fields {
		switch {
		case token == "zero-if-scroll" && !scroll:
			scroll = true
		case token == "zero-if-extrinsic" && !extrinsic: //nolint:gosec // CSS keyword, not a credential
			extrinsic = true
		default:
			return "", false
		}
	}

	switch {
	case scroll && extrinsic:
		return "zero-if-scroll zero-if-extrinsic", true
	case scroll:
		return "zero-if-scroll", true
	case extrinsic:
		return "zero-if-extrinsic", true
	}

	return "", false
}

// draftMathDepth accepts auto-add, add(<integer>) or a bare integer. The
// stored text keeps the keyword form; applyDeclaredProps turns it into the
// computed integer when it has a parent to count from.
func draftMathDepth(text string) (string, bool) {
	lower := strings.ToLower(text)
	if lower == mathKeywordAutoAdd {
		return lower, true
	}

	if inner, ok := strings.CutPrefix(lower, "add("); ok {
		inner, ok = strings.CutSuffix(inner, ")")
		if !ok {
			return "", false
		}

		n, err := strconv.Atoi(strings.TrimSpace(inner))
		if err != nil {
			return "", false
		}

		return "add(" + strconv.Itoa(n) + ")", true
	}

	n, err := strconv.Atoi(lower)
	if err != nil {
		return "", false
	}

	return strconv.Itoa(n), true
}

// isOneOf reports whether word equals one of the options.
func isOneOf(word string, options ...string) bool {
	for _, option := range options {
		if word == option {
			return true
		}
	}

	return false
}
