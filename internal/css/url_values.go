package css

import (
	"net/url"
	"strings"
)

const urlFunctionOpen = "url("

// URLRef is one url() in a declaration value.
type URLRef struct {
	Start, End int // the 'u' and the closing parenthesis, or len(value)
	Ref        string
}

// URLRefs lists the url() functions of value. Text inside a quoted string is
// not a url().
func URLRefs(value string) []URLRef {
	if IndexASCIIFold(value, urlFunctionOpen) < 0 {
		return nil
	}

	var refs []URLRef

	for i := 0; i < len(value); i++ {
		switch {
		case value[i] == '"' || value[i] == '\'':
			i = closingQuote(value, i)
		case hasFoldPrefix(value[i:], urlFunctionOpen):
			ref, end := readURL(value, i+len(urlFunctionOpen))
			refs = append(refs, URLRef{Start: i, End: end, Ref: ref})
			i = end
		}
	}

	return refs
}

// closingQuote returns the index of the quote that closes the one at open, or
// len(value).
func closingQuote(value string, open int) int {
	for i := open + 1; i < len(value); i++ {
		switch value[i] {
		case '\\':
			i++
		case value[open]:
			return i
		}
	}

	return len(value)
}

// readURL reads the address of a url() whose argument starts at start and
// returns it with the index of the closing parenthesis.
func readURL(value string, start int) (string, int) {
	i := start
	for i < len(value) && strings.IndexByte(" \t\r\n\f", value[i]) >= 0 {
		i++
	}

	if i < len(value) && (value[i] == '"' || value[i] == '\'') {
		closing := min(closingQuote(value, i), len(value))
		ref := value[i+1 : closing]

		end := strings.IndexByte(value[closing:], ')')
		if end < 0 {
			return ref, len(value)
		}

		return ref, closing + end
	}

	end := strings.IndexByte(value[i:], ')')
	if end < 0 {
		return strings.TrimSpace(value[i:]), len(value)
	}

	return strings.TrimSpace(value[i : i+end]), i + end
}

// ReplaceURLs rewrites each url() for which replace reports a change.
func ReplaceURLs(value string, replace func(ref string) (string, bool)) string {
	var out strings.Builder

	done := 0

	for _, found := range URLRefs(value) {
		next, changed := replace(found.Ref)
		if !changed {
			continue
		}

		out.WriteString(value[done:found.Start])
		out.WriteString(`url("` + EscapeURL(next) + `")`)
		done = min(found.End+1, len(value))
	}

	if done == 0 {
		return value
	}

	out.WriteString(value[done:])

	return out.String()
}

// urlEscaper keeps a rewritten address inside a quoted url() and inside the
// base a var() carries.
var urlEscaper = strings.NewReplacer(
	`"`, "%22", "'", "%27", "(", "%28", ")", "%29", `\`, "%5C", ",", "%2C", " ", "%20",
)

// EscapeURL percent-encodes the characters that would end an address early.
// A data: URL is returned unchanged.
func EscapeURL(address string) string {
	if hasFoldPrefix(address, "data:") {
		return address
	}

	return urlEscaper.Replace(address)
}

// varBaseMark separates a var() name from the base URL of the stylesheet that
// wrote the var().
const varBaseMark = "\x01"

// StripVarBase removes bases from a value read from a stylesheet, so that only
// WithVarBase can set one.
func StripVarBase(value string) string {
	return strings.ReplaceAll(value, varBaseMark, "")
}

// WithVarBase records on every var() of value the base URL that relative url()
// addresses substituted there resolve against (CSSWG issue 757).
func WithVarBase(value, base string) string {
	var out strings.Builder

	done := 0

	for idx := indexVarFunction(value, 0); idx >= 0; idx = indexVarFunction(value, idx+len("var(")) {
		name := idx + len("var(")

		end := strings.IndexAny(value[name:], ",)")
		if end < 0 {
			break
		}

		at := name + len(strings.TrimRight(value[name:name+end], " \t\r\n\f"))
		out.WriteString(value[done:at])
		out.WriteString(varBaseMark + EscapeURL(base))
		done = at
	}

	out.WriteString(value[done:])

	return out.String()
}

// rebaseURLs resolves the relative addresses of value against base.
func rebaseURLs(value, base string) string {
	parsedBase, err := url.Parse(base)
	if err != nil || base == "" {
		return value
	}

	return ReplaceURLs(value, func(ref string) (string, bool) {
		parsed, err := url.Parse(strings.TrimSpace(ref))
		if err != nil || ref == "" || strings.HasPrefix(ref, "#") || parsed.IsAbs() {
			return "", false
		}

		return parsedBase.ResolveReference(parsed).String(), true
	})
}

// wholeValue reports whether quotes and parentheses close inside value. A
// var() that expands to anything else is invalid: its pieces could join into
// a url() that no stylesheet wrote.
func wholeValue(value string) bool {
	depth := 0

	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '"', '\'':
			i = closingQuote(value, i)
			if i >= len(value) {
				return false
			}
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return false
			}
		}
	}

	return depth == 0
}

// insideURL reports whether value ends inside an unclosed url(.
func insideURL(value string) bool {
	refs := URLRefs(value)

	return len(refs) > 0 && refs[len(refs)-1].End >= len(value)
}
