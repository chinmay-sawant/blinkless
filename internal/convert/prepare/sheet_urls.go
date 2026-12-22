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
//
// A relative url() in a custom property resolves against the sheet that uses
// var(), as browsers do, so it stays as written here and the var() of a moved
// sheet carries that sheet's base. A remote sheet's own custom properties are
// resolved at once, so a local document cannot read them as local paths.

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

	// A sheet elsewhere than the document hands its base to its var() uses.
	varBase := ""
	if !strings.EqualFold(base.Scheme, "data") && (remote || rebase.moved()) {
		varBase = sheetBase
	}

	for i := range sheet.Rules {
		rebase.declarations(sheet.Rules[i].Decls, varBase)
	}

	// Keyframes reach the host as written text, so their var() carries no base.
	for _, frames := range sheet.Keyframes {
		for i := range frames.Keyframes {
			rebase.declarations(frames.Keyframes[i].Declarations, "")
		}
	}

	for i := range sheet.Properties {
		sheet.Properties[i].Initial = rebase.value(sheet.Properties[i].Initial)
	}

	for i := range sheet.FontFaces {
		sheet.FontFaces[i].Src = rebase.value(sheet.FontFaces[i].Src)
	}
}

// moved reports whether the sheet's relative addresses differ from the
// document's.
func (r sheetURLs) moved() bool {
	here := &url.URL{Path: "_"}

	return r.sheet.ResolveReference(here).String() != r.doc.ResolveReference(here).String()
}

func (r sheetURLs) declarations(decls []css.Declaration, varBase string) {
	for i := range decls {
		value := css.StripVarBase(decls[i].Value)

		switch {
		case !strings.HasPrefix(decls[i].Prop, "--"):
			value = r.value(value)
			if varBase != "" {
				value = css.WithVarBase(value, varBase)
			}
		case r.remote:
			value = r.value(value)
		}

		decls[i].Value = value
	}
}

// value rewrites every url() outside a quoted string.
func (r sheetURLs) value(value string) string {
	return css.ReplaceURLs(css.StripVarBase(value), r.resolve)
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
	if parsed.IsAbs() || strings.EqualFold(r.sheet.Scheme, "data") || !r.moved() {
		return "", false
	}

	return full.String(), true
}
