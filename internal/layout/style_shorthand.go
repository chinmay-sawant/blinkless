package layout

import "strings"

// expandShorthandDeclaration decodes the winning side of one shorthand into
// the longhand declarations that carry its origin and specificity. Each
// expansion returns false for a prop it does not own or a value it cannot
// read, so the raw key keeps the post-cascade fallback path.
func expandShorthandDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if expanded, ok := expandAnimationDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandScrollTimelineDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandViewTimelineDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandTriggerDeclaration(prop, value, triggerNominalFontSize); ok {
		return expanded, true
	}

	if prop == "transition" {
		if expanded, ok := expandTransitionShorthand(value); ok {
			return expanded, true
		}
	}

	if expanded, ok := expandPositionTryDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandFontDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandTextBoxDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandMaskShorthandDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandMaskBorderShorthandDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandListStyleDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandBackgroundDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandSizeDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandMinSizeDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandMaxSizeDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandTextStrokeDeclaration(prop, value); ok {
		return expanded, true
	}

	if prop == "color-adjust" {
		return []logicalPropDecl{{prop: "print-color-adjust", val: value}}, true
	}

	if expanded, ok := expandContainerDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandContainIntrinsicSizeDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandColumnRuleDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandColumnsDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandGapDeclaration(prop, value); ok {
		return expanded, true
	}

	return expandRowAndGapRules(prop, value)
}

// expandSizeDeclaration turns size into width and height declarations so
// source order and specificity compete with explicit width/height longhands.
func expandSizeDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != containKeywordSize {
		return nil, false
	}

	widthTok, heightTok, ok := sizeShorthandTokens(value)
	if !ok || !widthValueAccepted(widthTok) || !heightValueAccepted(heightTok) {
		return nil, false
	}

	return []logicalPropDecl{{prop: "width", val: widthTok}, {prop: "height", val: heightTok}}, true
}

// expandMinSizeDeclaration turns min-size into min-width and min-height.
func expandMinSizeDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != "min-size" {
		return nil, false
	}

	widthValue, heightValue, ok := minSizeLonghands(value)
	if !ok {
		return nil, false
	}

	return []logicalPropDecl{{prop: "min-width", val: widthValue}, {prop: "min-height", val: heightValue}}, true
}

// expandContainerDeclaration turns the container shorthand into container-name
// and container-type so source order and specificity compete with longhands.
func expandContainerDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != containerKeyword {
		return nil, false
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, false
	}

	lower := strings.ToLower(trimmed)
	if tableWideKeyword(lower) {
		return []logicalPropDecl{
			{prop: "container-name", val: lower},
			{prop: "container-type", val: lower},
		}, true
	}

	namePart, typePart, hasSlash := strings.Cut(trimmed, "/")
	if hasSlash && strings.Contains(typePart, "/") {
		return nil, false
	}

	nameVal := strings.TrimSpace(namePart)
	if _, ok := validateContainerNameValue(nameVal); !ok {
		return nil, false
	}

	typeVal := contentNormal
	if hasSlash {
		normType, ok := normalizeContainerType(typePart)
		if !ok {
			return nil, false
		}
		typeVal = normType
	}

	return []logicalPropDecl{
		{prop: "container-name", val: nameVal},
		{prop: "container-type", val: typeVal},
	}, true
}

// expandContainIntrinsicSizeDeclaration expands contain-intrinsic-size into
// contain-intrinsic-width and contain-intrinsic-height.
func expandContainIntrinsicSizeDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != "contain-intrinsic-size" {
		return nil, false
	}

	lower := strings.ToLower(strings.TrimSpace(value))
	if lower == "" {
		return nil, false
	}
	if tableWideKeyword(lower) {
		return []logicalPropDecl{
			{prop: "contain-intrinsic-width", val: lower},
			{prop: "contain-intrinsic-height", val: lower},
		}, true
	}

	parts := splitContainIntrinsicParts(lower)
	if len(parts) == 0 || len(parts) > 2 {
		return nil, false
	}
	if _, _, ok := parseContainIntrinsicSizes(lower, 12, 2); !ok {
		return nil, false
	}

	wVal := parts[0]
	hVal := parts[0]
	if len(parts) == 2 {
		hVal = parts[1]
	}

	return []logicalPropDecl{
		{prop: "contain-intrinsic-width", val: wVal},
		{prop: "contain-intrinsic-height", val: hVal},
	}, true
}

// splitContainIntrinsicParts splits a contain-intrinsic-size value into 1 or 2
// axis specs, keeping "auto <len>" paired as one axis.
func splitContainIntrinsicParts(lower string) []string {
	fields := strings.Fields(lower)
	var parts []string
	for i := 0; i < len(fields); i++ {
		if fields[i] == overflowAuto && i+1 < len(fields) {
			parts = append(parts, fields[i]+" "+fields[i+1])
			i++
		} else {
			parts = append(parts, fields[i])
		}
	}
	return parts
}

// expandColumnsDeclaration turns the columns shorthand into column-count,
// column-width, and column-height so later longhands compete in source order.
func expandColumnsDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != "columns" {
		return nil, false
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, false
	}

	lower := strings.ToLower(trimmed)
	if tableWideKeyword(lower) {
		return []logicalPropDecl{
			{prop: "column-count", val: lower},
			{prop: "column-width", val: lower},
			{prop: "column-height", val: lower},
		}, true
	}

	if !columnsShorthandValueAccepted(trimmed) {
		return nil, false
	}

	mainPart, heightPart, hasSlash := strings.Cut(trimmed, "/")
	countVal, widthVal, heightVal := overflowAuto, overflowAuto, overflowAuto
	for _, tok := range strings.Fields(mainPart) {
		lowTok := strings.ToLower(tok)
		if lowTok == overflowAuto {
			continue
		}
		if isPositiveInt(lowTok) {
			countVal = tok
		} else {
			widthVal = tok
		}
	}
	if hasSlash {
		heightVal = strings.TrimSpace(heightPart)
	}

	return []logicalPropDecl{
		{prop: "column-count", val: countVal},
		{prop: "column-width", val: widthVal},
		{prop: "column-height", val: heightVal},
	}, true
}

// expandGapDeclaration turns gap / grid-gap into row-gap and column-gap so
// source order competes with explicit row-gap and column-gap longhands.
func expandGapDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != "gap" && prop != "grid-gap" {
		return nil, false
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, false
	}

	lower := strings.ToLower(trimmed)
	if tableWideKeyword(lower) {
		return []logicalPropDecl{
			{prop: "row-gap", val: lower},
			{prop: "column-gap", val: lower},
		}, true
	}

	fields := strings.Fields(trimmed)
	if len(fields) == 0 || len(fields) > 2 {
		return nil, false
	}

	rowVal := fields[0]
	colVal := fields[0]
	if len(fields) == 2 {
		colVal = fields[1]
	}

	return []logicalPropDecl{
		{prop: "row-gap", val: rowVal},
		{prop: "column-gap", val: colVal},
	}, true
}

// expandMaxSizeDeclaration turns max-size into max-width and max-height
// declarations, so a later max-width or max-height competes with it by source
// order and specificity instead of always winning.
func expandMaxSizeDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != "max-size" {
		return nil, false
	}

	widthValue, heightValue, ok := maxSizeLonghands(value)
	if !ok {
		return nil, false
	}

	return []logicalPropDecl{{prop: "max-width", val: widthValue}, {prop: "max-height", val: heightValue}}, true
}
