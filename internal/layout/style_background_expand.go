package layout

import "strings"

// expandBackgroundDeclaration expands the background shorthand into the color
// and image longhands the painter reads, so the shorthand and a longhand
// compete per property with each declaration's own origin, specificity, and
// source order. Without this, the UA background-color on a button, select, or
// textarea coexists with an author background shorthand as a separate raw key,
// and the later-applied longhand wins regardless of origin.
func expandBackgroundDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop == declPropBackgroundTbd {
		return expandBackgroundTbd(value)
	}

	if prop != "background" {
		return nil, false
	}

	if decls, ok := ExpandBackgroundShorthand(value); ok {
		out := make([]logicalPropDecl, 0, len(decls))

		for _, decl := range decls {
			out = append(out, logicalPropDecl{prop: decl.Prop, val: decl.Val})
		}

		if len(out) > 0 {
			return out, true
		}
	}

	var out []logicalPropDecl

	if tok, ok := firstBackgroundColorToken(value); ok {
		out = append(out, logicalPropDecl{prop: "background-color", val: tok})
	}

	if image, pos, size, ok := splitBackgroundPositionSize(value); ok {
		out = append(out, logicalPropDecl{prop: "background-image", val: image},
			logicalPropDecl{prop: "background-position", val: pos},
			logicalPropDecl{prop: "background-size", val: size})
	} else if hasBackgroundImage(value) {
		out = append(out, logicalPropDecl{prop: "background-image", val: value})
	}

	if len(out) == 0 {
		return nil, false
	}

	return out, true
}

// backgroundTbdHasColor reports whether a background-tbd value names a color.
// The none keyword is an image value and never counts as one.
func backgroundTbdHasColor(value string) bool {
	if strings.EqualFold(strings.TrimSpace(value), cssDisplayNone) {
		return false
	}

	_, found := firstBackgroundColorToken(value)

	return found
}

// expandBackgroundTbd expands the background-tbd layer list of Backgrounds 4
// into the image, attachment, and repeat longhands. It is the background
// shorthand without a color, so a color token anywhere drops the whole
// declaration and an earlier background keeps both its image and its color.
func expandBackgroundTbd(value string) ([]logicalPropDecl, bool) {
	if backgroundTbdHasColor(value) || !hasBackgroundImage(value) {
		return nil, false
	}

	attach := make([]string, 0, len(splitCommaLayers(value)))
	repeat := ""

	for _, layer := range splitCommaLayers(value) {
		kind := "scroll"

		for _, token := range strings.Fields(strings.ToLower(layer)) {
			switch token {
			case backgroundAttachFixed, "local", "scroll":
				kind = token
			case maskRepeatKeywordValue, "no-repeat", "repeat-x", "repeat-y", "space", "round":
				if repeat == "" {
					repeat = token
				}
			}
		}

		attach = append(attach, kind)
	}

	out := []logicalPropDecl{
		{prop: "background-image", val: value},
		{prop: "background-attachment", val: strings.Join(attach, ", ")},
	}

	if repeat != "" {
		out = append(out, logicalPropDecl{prop: "background-repeat", val: repeat})
	}

	return out, true
}

// hasBackgroundImage reports whether a background shorthand carries an image
// the painter can resolve: a url(), a gradient, or none.
func hasBackgroundImage(value string) bool {
	if _, ok := firstCSSUrl(value); ok {
		return true
	}

	trimmed := strings.TrimSpace(value)

	return isGradientFunc(trimmed) || strings.EqualFold(trimmed, "none")
}

// splitBackgroundPositionSize reads a single-layer background shorthand that
// carries a "position / size" part after its image, such as
// "repeating-conic-gradient(...) 0 0/14px 14px". It returns the image token,
// the position and the size. Anything else (several layers, no slash, no
// image first or last) reports false and keeps the old whole-value handling.
func splitBackgroundPositionSize(value string) (image, pos, size string, ok bool) {
	fields := splitTopLevelFields(value)
	if len(fields) < 4 || len(splitCommaLayers(value)) != 1 {
		return "", "", "", false
	}

	slash := -1

	for i, field := range fields {
		if strings.Contains(field, "/") && !strings.ContainsAny(field, "()") {
			slash = i

			break
		}
	}

	if slash < 0 {
		return "", "", "", false
	}

	// "0 0/14px 14px" splits into fields "0", "0/14px", "14px"; "0 0 / 14px"
	// puts the slash in its own field. Normalize both to position and size.
	var before, after []string

	for i, field := range fields {
		switch {
		case i < slash:
			before = append(before, field)
		case i == slash:
			left, right, _ := strings.Cut(field, "/")
			if left != "" {
				before = append(before, left)
			}

			if right != "" {
				after = append(after, right)
			}
		default:
			after = append(after, field)
		}
	}

	if len(after) == 0 || len(after) > 2 {
		return "", "", "", false
	}

	for i, field := range before {
		if isGradientFunc(field) || strings.HasPrefix(strings.ToLower(field), "url(") {
			image = field
			before = append(before[:i:i], before[i+1:]...)

			break
		}
	}

	if image == "" || len(before) == 0 || len(before) > 2 {
		return "", "", "", false
	}

	return image, strings.Join(before, " "), strings.Join(after, " "), true
}

// splitTopLevelFields splits on white space outside parentheses and quotes.
func splitTopLevelFields(value string) []string {
	var fields []string

	depth, start := 0, -1
	quote := byte(0)

	for i := 0; i < len(value); i++ {
		ch := value[i]

		if quote != 0 {
			if ch == quote {
				quote = 0
			}

			continue
		}

		switch {
		case ch == '"' || ch == '\'':
			quote = ch
			if start < 0 {
				start = i
			}
		case ch == '(':
			depth++
			if start < 0 {
				start = i
			}
		case ch == ')':
			depth--
		case (ch == ' ' || ch == '\t' || ch == '\n') && depth == 0:
			if start >= 0 {
				fields = append(fields, value[start:i])
				start = -1
			}
		default:
			if start < 0 {
				start = i
			}
		}
	}

	if start >= 0 {
		fields = append(fields, value[start:])
	}

	return fields
}
