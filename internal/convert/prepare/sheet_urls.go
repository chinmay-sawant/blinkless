package prepare

import (
	"net/url"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// A url() in a fetched stylesheet is relative to that stylesheet, but layout
// and font loading only know the document base. rebaseSheetURLs rewrites the
// addresses once, right after parsing, so both see the right one.
//
// A sheet is remote when it came from the network or was imported by a sheet
// that did. A remote sheet keeps only http, https, data: and #fragment
// addresses, so it cannot name a local file, either to the font loader or to
// the host's image callback.

const cssURLOpen = "url("

type sheetURLs struct {
	doc, sheet *url.URL
	remote     bool
}

// networkBase reports whether base names a network location.
func networkBase(base string) bool {
	parsed, err := url.Parse(strings.TrimSpace(base))
	if err != nil {
		return false
	}

	return networkScheme(parsed.Scheme) || parsed.Scheme == "" && parsed.Host != ""
}

func networkScheme(scheme string) bool {
	return strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https")
}

func rebaseSheetURLs(sheet *css.Stylesheet, docBase, sheetBase string, remote bool) {
	doc, docErr := url.Parse(docBase)
	base, baseErr := url.Parse(sheetBase)

	if docErr != nil {
		doc = &url.URL{}
	}

	if baseErr != nil {
		base = &url.URL{}
	}

	rebase := sheetURLs{doc: doc, sheet: base, remote: remote}

	for i := range sheet.Rules {
		rebase.declarations(sheet.Rules[i].Decls)
	}

	for _, frames := range sheet.Keyframes {
		for i := range frames.Keyframes {
			rebase.declarations(frames.Keyframes[i].Declarations)
		}
	}

	for i := range sheet.FontFaces {
		sheet.FontFaces[i].Src = rebase.value(sheet.FontFaces[i].Src)
	}
}

func (r sheetURLs) declarations(decls []css.Declaration) {
	for i := range decls {
		decls[i].Value = r.value(decls[i].Value)

		if r.remote && strings.EqualFold(decls[i].Prop, "background-image") {
			decls[i].Value = dropBarePaths(decls[i].Value)
		}
	}
}

// dropBarePaths replaces background-image layers written as a bare path, which
// layout accepts as an address, with none.
func dropBarePaths(value string) string {
	var (
		out          strings.Builder
		depth, start int
	)

	for i := 0; i <= len(value); i++ {
		switch {
		case i == len(value) || value[i] == ',' && depth == 0:
			if start > 0 {
				out.WriteByte(',')
			}

			out.WriteString(dropBarePath(value[start:min(i, len(value))]))
			start = i + 1
		case value[i] == '"' || value[i] == '\'':
			i = min(closingQuote(value, i), len(value)-1)
		case value[i] == '(':
			depth++
		case value[i] == ')':
			depth--
		}
	}

	return out.String()
}

func dropBarePath(layer string) string {
	switch strings.ToLower(strings.TrimSpace(layer)) {
	case "", "none", "inherit", "initial", "unset", "revert", "revert-layer":
		return layer
	}

	if strings.Contains(layer, "(") {
		return layer
	}

	return "none"
}

// value rewrites every url() outside a quoted string.
func (r sheetURLs) value(value string) string {
	if css.IndexASCIIFold(value, cssURLOpen) < 0 {
		return value
	}

	var out strings.Builder

	done := 0

	for i := 0; i < len(value); i++ {
		switch {
		case value[i] == '"' || value[i] == '\'':
			i = closingQuote(value, i)
		case len(value)-i >= len(cssURLOpen) && strings.EqualFold(value[i:i+len(cssURLOpen)], cssURLOpen):
			ref, end := readCSSURL(value, i+len(cssURLOpen))

			if next, changed := r.resolve(ref); changed {
				out.WriteString(value[done:i])
				out.WriteString(`url("` + next + `")`)
				done = end + 1
			}

			i = end
		}
	}

	out.WriteString(value[min(done, len(value)):])

	return out.String()
}

// closingQuote returns the index of the quote that closes the one at open, or
// the end of value.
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

// readCSSURL reads the address of a url() whose argument starts at start and
// returns it with the index of the closing parenthesis.
func readCSSURL(value string, start int) (string, int) {
	i := start
	for i < len(value) && strings.IndexByte(" \t\r\n\f", value[i]) >= 0 {
		i++
	}

	if i < len(value) && (value[i] == '"' || value[i] == '\'') {
		closing := closingQuote(value, i)
		ref := value[i+1 : min(closing, len(value))]

		end := strings.IndexByte(value[min(closing, len(value)):], ')')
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

// resolve returns the address to use instead of ref, and whether it differs.
// A refused address becomes empty, which loads nothing.
func (r sheetURLs) resolve(ref string) (string, bool) {
	trimmed := strings.TrimSpace(ref)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") || isDataURL(trimmed) {
		return "", false
	}

	// url(var(--x)) is left for the cascade, except in a remote sheet.
	if css.IndexASCIIFold(trimmed, "var(") >= 0 {
		return "", r.remote
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", r.remote
	}

	// A data: sheet has no directory to resolve against.
	full := parsed
	if !parsed.IsAbs() && !strings.EqualFold(r.sheet.Scheme, "data") {
		full = r.sheet.ResolveReference(parsed)
	}

	if r.remote && !networkScheme(full.Scheme) && (full.Scheme != "" || full.Host == "") {
		return "", true
	}

	// The same directory resolves the same way from the document, so keep the
	// address as written.
	here := &url.URL{Path: "_"}
	if parsed.IsAbs() || strings.EqualFold(r.sheet.Scheme, "data") ||
		r.sheet.ResolveReference(here).String() == r.doc.ResolveReference(here).String() {
		return "", false
	}

	return cssURLEscaper.Replace(full.String()), true
}

// cssURLEscaper keeps a rewritten address inside its quoted url().
var cssURLEscaper = strings.NewReplacer(`"`, "%22", "'", "%27", "(", "%28", ")", "%29", `\`, "%5C")
