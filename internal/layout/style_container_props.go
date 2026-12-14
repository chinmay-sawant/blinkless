package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// applyContainerProps owns container-type, container-name, and the container
// shorthand. The three properties are not inherited, so an explicit CSS-wide
// keyword must resolve here: the cascade drops unhandled declarations silently
// and no generic inheritance pass covers non-inherited properties. inherit
// copies the parent's used value; initial, unset, and revert use the property
// initial ("normal" / none).
func applyContainerProps(
	style *ResolvedStyle, prop, value string, parent *ResolvedStyle, hasParent bool,
) bool {
	parentType, parentName := containerParentValues(parent)

	switch prop {
	case "container-type":
		if v, ok := containerWideValue(value, parentType, contentNormal, hasParent); ok {
			style.editContainment().ContainerType = v
		} else if v, ok := normalizeContainerType(value); ok {
			style.editContainment().ContainerType = v
		}
	case "container-name":
		if v, ok := containerWideValue(value, parentName, "", hasParent); ok {
			style.editContainment().ContainerName = v
		} else if v, ok := validateContainerNameValue(value); ok {
			style.editContainment().ContainerName = v
		}
	case containerKeyword:
		applyContainerShorthand(style, value, parentType, parentName, hasParent)
	default:
		return false
	}

	return true
}

// containerParentValues returns the parent's used container type and name,
// mapping the unmaterialized initial type (empty string) to "normal" so
// `inherit` copies a meaningful value.
func containerParentValues(parent *ResolvedStyle) (string, string) {
	if parent == nil {
		return contentNormal, ""
	}

	parentType := parent.containment().ContainerType
	if parentType == "" {
		parentType = contentNormal
	}

	return parentType, parent.containment().ContainerName
}

// normalizeContainerType validates a container-type value against the
// keywords the engine can use for size queries.
func normalizeContainerType(value string) (string, bool) {
	low := strings.ToLower(strings.TrimSpace(value))
	if low == contentNormal || low == containerSize || low == containerInlineSize {
		return low, true
	}

	return "", false
}

// applyContainerShorthand resolves container as one declaration because every
// CSS-wide keyword applies to both longhands at once.
func applyContainerShorthand(style *ResolvedStyle, value, parentType, parentName string, hasParent bool) {
	containment := style.editContainment()
	switch strings.ToLower(strings.TrimSpace(value)) {
	case inheritKeyword:
		if hasParent {
			containment.ContainerType, containment.ContainerName = parentType, parentName

			return
		}

		containment.ContainerType, containment.ContainerName = contentNormal, ""
	case cssKeywordInitial, cssKeywordUnset, cssKeywordRevert:
		containment.ContainerType, containment.ContainerName = contentNormal, ""
	default:
		name, ctype := css.ParseContainerShorthand(value)
		containment.ContainerName = name

		if ctype != "" {
			containment.ContainerType = ctype
		}
	}
}

// validateContainerNameValue validates container-name: none | <custom-ident>+.
// Reserved keywords (and, or, not, default) and non-ident tokens reject the
// whole declaration so an earlier valid container-name stays in force.
func validateContainerNameValue(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", false
	}

	low := strings.ToLower(trimmed)
	if low == cssDisplayNone {
		return "", true
	}

	fields := strings.Fields(trimmed)
	names := make([]string, 0, len(fields))
	for _, tok := range fields {
		tlow := strings.ToLower(tok)
		if tlow == cssDisplayNone || tlow == "and" || tlow == "or" || tlow == "not" || tlow == "default" {
			return "", false
		}
		if !css.IsIdentToken(tok) {
			return "", false
		}
		names = append(names, tlow)
	}

	return strings.Join(names, " "), len(names) > 0
}

// containerWideValue resolves one CSS-wide keyword for a non-inherited
// container longhand. inherit copies the parent's used value; initial, unset,
// and revert fall back to the property initial because these properties do
// not inherit. Ordinary values return ("", false) so the caller validates.
func containerWideValue(value, parentValue, initial string, hasParent bool) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case inheritKeyword:
		if hasParent {
			return parentValue, true
		}

		return initial, true
	case cssKeywordInitial, cssKeywordUnset, cssKeywordRevert:
		return initial, true
	default:
		return "", false
	}
}
