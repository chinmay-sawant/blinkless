package layout

import "strings"

// expandTextBoxDeclaration expands the text-box shorthand into its two
// longhands before the cascade picks winners, so the shorthand and a
// longhand compete in source order. The shorthand resets trim to none and
// edge to auto before setting the tokens it carries. An unreadable value
// expands to nothing, leaving earlier declarations intact.
func expandTextBoxDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != "text-box" {
		return nil, false
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" || containsVarFunc(val) || tableWideKeyword(val) {
		return nil, false
	}

	if val == contentNormal {
		return []logicalPropDecl{
			{prop: "text-box-trim", val: cssDisplayNone},
			{prop: "text-box-edge", val: overflowAuto},
		}, true
	}

	parts := strings.Fields(val)
	trim := cssDisplayNone
	rest := parts

	if parsed, ok := parseTextBoxTrim(parts[0]); ok {
		trim, rest = parsed, parts[1:]
	}

	edge := overflowAuto

	if len(rest) > 0 {
		if _, _, ok := parseTextBoxEdge(strings.Join(rest, " ")); !ok {
			return nil, true
		}

		edge = strings.Join(rest, " ")
	}

	return []logicalPropDecl{
		{prop: "text-box-trim", val: trim},
		{prop: "text-box-edge", val: edge},
	}, true
}
