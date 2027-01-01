package html

// scanPlainAttributes reads name="value" pairs whose bytes stand for
// themselves, which is nearly every attribute a template writes. It stops in
// front of the first thing that is not one and returns the pairs, the index it
// stopped at, and their byte total for appendCappedAttr. done reports that the
// tag ended, and the index is then the one after its '>'.
func scanPlainAttributes(src string, pos int, attrs []string) (pairs []string, next, total int, done bool) {
	for {
		for pos < len(src) && isWhitespace(src[pos]) {
			pos++
		}

		if pos < len(src) && src[pos] == '>' {
			return attrs, pos + 1, total, true
		}

		end := pos
		for end < len(src) && isPlainAttrNameByte(src[end]) {
			end++
		}

		if end == pos || end-pos > maxAttributeNameBytes || end+1 >= len(src) || src[end] != '=' || src[end+1] != '"' {
			return attrs, pos, total, false
		}

		start := end + len(`="`)
		stop := start

		for stop < len(src) && src[stop] != '"' && src[stop] != '&' && src[stop] != 0 {
			stop++
		}

		if stop+1 >= len(src) || src[stop] != '"' || stop-start > maxAttributeValueBytes {
			return attrs, pos, total, false
		}

		// An attribute right behind the quote is a parse error the full scanner
		// handles.
		if after := src[stop+1]; !isWhitespace(after) && after != '>' && after != '/' {
			return attrs, pos, total, false
		}

		attrs, total = appendCappedAttr(attrs, total, internLowerAttrName(src[pos:end]), src[start:stop])
		pos = stop + 1
	}
}

func isPlainAttrNameByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b == '-' || b >= '0' && b <= '9'
}
