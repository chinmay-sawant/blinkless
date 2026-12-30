package css

import (
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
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

	for end := i; end < len(value); end++ {
		switch value[end] {
		case '\\':
			end++
		case ')':
			return strings.TrimSpace(value[i:end]), end
		}
	}

	return strings.TrimSpace(value[i:]), len(value)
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

// plainURLs percent-encodes the characters that the url() addresses of value
// write as CSS escapes, such as \" in an inline SVG. What reads an address
// later then needs to know nothing of escapes, and no quote ends it early.
func plainURLs(value string) string {
	if strings.IndexByte(value, '\\') < 0 {
		return value
	}

	var out strings.Builder

	done := 0

	for _, found := range URLRefs(value) {
		if strings.IndexByte(found.Ref, '\\') < 0 || found.End >= len(value) {
			continue
		}

		out.WriteString(value[done:found.Start])
		out.WriteString(`url("` + urlQuoteEscaper.Replace(decodeEscapes(found.Ref)) + `")`)
		done = found.End + 1
	}

	out.WriteString(value[done:])

	return out.String()
}

// urlQuoteEscaper encodes what cannot stand in a quoted url(), in data: URLs too.
var urlQuoteEscaper = strings.NewReplacer(
	`"`, "%22", "'", "%27", `\`, "%5C", "\n", "%0A", "\r", "%0D", "\f", "%0C",
)

// decodeEscapes decodes the CSS escapes of a string or an address: a backslash
// before up to six hex digits and one space, before a line break, which goes,
// or before any other character, which stays.
func decodeEscapes(src string) string {
	const (
		maxHexDigits = 6
		goHexDigits  = 8 // of a \U escape in Go
	)

	var out strings.Builder

	for i := 0; i < len(src); i++ {
		if src[i] != '\\' || i+1 == len(src) {
			out.WriteByte(src[i])

			continue
		}

		i++

		end := i
		for end < len(src) && end < i+maxHexDigits && strings.IndexByte("0123456789abcdefABCDEF", src[end]) >= 0 {
			end++
		}

		if end == i {
			if strings.IndexByte("\n\r\f", src[i]) < 0 {
				out.WriteByte(src[i])
			} else if strings.HasPrefix(src[i:], "\r\n") {
				i++
			}

			continue
		}

		digits := strings.Repeat("0", goHexDigits-(end-i)) + src[i:end]

		code, _, _, err := strconv.UnquoteChar(`\U`+digits, 0)
		if err != nil || code == 0 {
			code = utf8.RuneError
		}

		out.WriteRune(code)

		if end < len(src) && strings.IndexByte(" \t\n\r\f", src[end]) >= 0 {
			end++
		}

		i = end - 1
	}

	return out.String()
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
