package css

import (
	"strings"
	"unicode/utf8"
)

// maxHexEscapeDigits is the most hex digits one CSS escape takes.
const maxHexEscapeDigits = 6

// escapeEnd returns the index just past the CSS escape whose backslash sits at
// idx: up to six hex digits with one optional white space after them, or any
// one other character. A backslash that ends the text is an escape of nothing.
func escapeEnd(src string, idx int) int {
	idx++
	if idx >= len(src) {
		return len(src)
	}

	if !isHexDigit(src[idx]) {
		_, size := utf8.DecodeRuneInString(src[idx:])

		return idx + size
	}

	for digits := 0; idx < len(src) && digits < maxHexEscapeDigits && isHexDigit(src[idx]); digits++ {
		idx++
	}

	if strings.HasPrefix(src[idx:], "\r\n") {
		return idx + len("\r\n")
	}

	if idx < len(src) && (isWhitespace(src[idx]) || src[idx] == '\f') {
		idx++
	}

	return idx
}

// unescape decodes the CSS escapes in src. Text without a backslash comes back
// as it is.
func unescape(src string) string {
	idx := strings.IndexByte(src, '\\')
	if idx < 0 {
		return src
	}

	var out strings.Builder

	for idx >= 0 {
		out.WriteString(src[:idx])

		end := escapeEnd(src, idx)
		writeEscape(&out, src[idx+1:end])

		src = src[end:]
		idx = strings.IndexByte(src, '\\')
	}

	out.WriteString(src)

	return out.String()
}

// writeEscape writes the character that body, an escape without its backslash,
// stands for. A backslash before a line break inside a string joins the lines
// and stands for nothing.
func writeEscape(out *strings.Builder, body string) {
	if body == "" || body == "\n" || body == "\r" || body == "\f" {
		return
	}

	if !isHexDigit(body[0]) {
		out.WriteString(body)

		return
	}

	var code rune

	for i := 0; i < len(body) && isHexDigit(body[i]); i++ {
		code = code<<4 | rune(hexValue(body[i]))
	}

	if code == 0 || !utf8.ValidRune(code) {
		code = utf8.RuneError
	}

	out.WriteRune(code)
}

// scanIdent returns the index of the first unescaped byte at or after idx for
// which stop reports true, or len(src).
func scanIdent(src string, idx int, stop func(byte) bool) int {
	for idx < len(src) && !stop(src[idx]) {
		if src[idx] == '\\' {
			idx = escapeEnd(src, idx)
		} else {
			idx++
		}
	}

	return idx
}

// parseIdent checks that raw is one CSS identifier and returns it with its
// escapes decoded. An escaped character is always part of the identifier, so
// "md\:flex" and "\32 xl" are valid where "md:flex" and "2xl" are not.
func parseIdent(raw string) (string, bool) {
	if strings.IndexByte(raw, '\\') < 0 {
		return raw, validIdent(raw)
	}

	if raw[0] >= '0' && raw[0] <= '9' {
		return "", false
	}

	for idx := 0; idx < len(raw); {
		switch {
		case raw[idx] == '\\':
			// An escape needs a character, and a line break is not one.
			if idx+1 >= len(raw) || raw[idx+1] == '\n' || raw[idx+1] == '\r' || raw[idx+1] == '\f' {
				return "", false
			}

			idx = escapeEnd(raw, idx)
		case isIdentChar(raw[idx]):
			idx++
		default:
			return "", false
		}
	}

	return unescape(raw), true
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// hexValue returns the value of a hex digit.
func hexValue(c byte) byte {
	if c <= '9' {
		return c - '0'
	}

	return c&^0x20 - 'A' + 10
}
