package html

import (
	"bytes"
	"errors"
	"strings"
	"unicode/utf8"
)

// normalizeBytes strips a leading UTF-8 BOM (mirroring load.IsHTML) and
// applies the input stream preprocessing rules (CRLF and CR become LF, and
// invalid UTF-8 bytes become U+FFFD) in one pass over the document bytes, so
// the document path reaches the tokenizer with a single allocation instead of
// a string conversion plus a second preprocessing copy. Clean input costs one
// scan and one conversion; the string-based Parse path keeps the matching
// preprocessInput fast path. NUL bytes stay in the stream; the tokenizer
// handles them per state.
func normalizeBytes(body []byte) string {
	body = bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	if bytes.IndexByte(body, '\r') < 0 && utf8.Valid(body) {
		return string(body)
	}

	var b strings.Builder

	b.Grow(len(body))

	for i := 0; i < len(body); {
		c := body[i]

		switch {
		case c == '\r':
			b.WriteByte('\n')

			i++
			if i < len(body) && body[i] == '\n' {
				i++
			}
		case c < utf8.RuneSelf:
			b.WriteByte(c)

			i++
		default:
			r, size := utf8.DecodeRune(body[i:])
			if r == utf8.RuneError && size == 1 {
				b.WriteRune(utf8.RuneError)

				i++

				continue
			}

			b.Write(body[i : i+size])

			i += size
		}
	}

	return b.String()
}

// ParseDocument turns raw document bytes into a tree with a synthetic root,
// stripping a leading UTF-8 BOM (mirroring load.IsHTML). Only UTF-8/ASCII
// sources are supported; the charset rule is enforced at the load seam. Size
// enforcement follows the caller; see ParseWithLimit.
func ParseDocument(body []byte) (*Node, error) {
	return parsePreprocessed(normalizeBytes(body))
}

// ParseDocumentWithLimit turns raw document bytes into a tree with an explicit
// byte bound on the source after BOM stripping.
func ParseDocumentWithLimit(body []byte, maxBytes int) (*Node, error) {
	body = bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	if maxBytes <= 0 {
		maxBytes = maxParseInputBytes
	}

	if len(body) > maxBytes {
		return nil, errors.New("html: source exceeds byte limit")
	}

	return parsePreprocessed(normalizeBytes(body))
}
