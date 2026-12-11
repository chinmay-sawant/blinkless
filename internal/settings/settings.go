// Package settings holds the typed load, media and font settings the engine
// reads. css.Apply maps its media option onto MediaType; load reads LoadGlobal
// and LoadPage; convert.prepare reads Web; fonts reads PdfGlobal for font
// discovery; bindings/wasm reads the load policy for inline data: URLs.
//
// Only options with a live engine consumer get typed fields. Inert
// wkhtmltopdf keys (dpi, javascript, plugins, log-level, js-delay,
// user-style-sheet, produce-forms, ...) must not reappear as typed stubs
// without a live consumer.
package settings

const (
	sAbort   = "abort"
	sIgnore  = "ignore"
	sScreen  = "screen"
	sPrint   = "print"
	sUnknown = "unknown"
)

// LoadErrorHandling mirrors wkhtmltopdf --load-error-handling.
type LoadErrorHandling int

const (
	LoadErrorAbort LoadErrorHandling = iota
	LoadErrorSkip
	LoadErrorIgnore
)

func (h LoadErrorHandling) String() string {
	switch h {
	case LoadErrorAbort:
		return sAbort
	case LoadErrorSkip:
		return "skip"
	case LoadErrorIgnore:
		return sIgnore
	}

	return sUnknown
}

// MediaType mirrors wkhtmltopdf --print-media-type (screen|print) and the
// --media-type override. The web and load key setters read and write it, and
// css.Apply maps its Options.Media onto it.
type MediaType int

const (
	// MediaUnset is the zero value: the field was never set, so callers fall
	// back to their own default media. It differs from screen and print.
	MediaUnset MediaType = iota
	MediaScreen
	MediaPrint
)

func (m MediaType) String() string {
	switch m {
	case MediaUnset:
		// wkhtmltopdf compatibility: "--media-type ignore" is accepted and
		// stores MediaUnset, so its getter still reports "ignore".
		return sIgnore
	case MediaScreen:
		return sScreen
	case MediaPrint:
		return sPrint
	}

	return sUnknown
}

// Web holds web-behaviour settings that the engine actually consults.
// Body paint background is PdfGlobal.Background only (not a Web field).
// Inert wkhtml keys (javascript, plugins, user-style-sheet, …) are not typed
// fields (Policy A).
type Web struct {
	Images bool
	// PrintMediaType / MediaType: CSS media selection inputs.
	PrintMediaType bool
	MediaType      MediaType
	// SimplifyDOM opts into chrome-strip heuristics for URL/print mode
	// (--simplify-dom). Default false so invoice/report HTML is unchanged.
	SimplifyDOM bool
	// SimplifyDOMProfile selects extra chrome-strip selectors when SimplifyDOM
	// is on. Empty = landmarks only; "mediawiki" adds #mw-navigation / .mw-jump-link.
	SimplifyDOMProfile string
	// PrintLinkUnderline opts into underlining a[href] after cascade
	// (--print-link-underline). Default false — author text-decoration wins.
	PrintLinkUnderline bool
}

// LoadGlobal holds load settings shared by all page loads. NewLoaderWithError applies
// the full policy (proxy, allow prefixes, local-access flag) in one place.
type LoadGlobal struct {
	Proxy                 string
	Allow                 []string // local ACL prefixes (--allow)
	EnableLocalFileAccess bool
	// NetworkPolicySet distinguishes the explicit network policy from the
	// compatibility default used by existing CLI and library callers.
	NetworkPolicySet      bool
	NetworkAllowedSchemes []string
	NetworkAllowedHosts   []string
	NetworkBlockPrivate   bool
	NetworkBlockCrossHost bool
}

// LoadPage holds per-page load settings with engine consumers in load/convert.
// JS/plugin/encoding stubs are not typed.
type LoadPage struct {
	ZoomFactor           float64
	BlockLocalFileAccess bool
	LoadErrorHandling    LoadErrorHandling
	Username             string
	Password             string
	CustomHeaders        map[string]string
	MediaType            MediaType
	PrintMediaType       bool
	Timeout              int // seconds; 0 = default
	// InlineHTML is an in-memory HTML document source (SetBody); when set it
	// replaces Page as the input and skips URL guessing entirely. InlineBase
	// resolves relative subresources (load.Load).
	InlineHTML []byte
	InlineBase string
}

// PdfGlobal holds the font discovery settings the engine reads.
type PdfGlobal struct {
	FontPaths      []string // --font-path directories (opt-in TTF discovery)
	UseSystemFonts bool     // --use-system-fonts
}

// DefaultPdfGlobal returns the defaults: no extra font paths, no system fonts.
func DefaultPdfGlobal() PdfGlobal {
	return PdfGlobal{}
}

// DefaultLoadPage matches loadsettings.cc defaults for engine-consumed fields:
// blockLocalFileAccess true, load error abort. JS-delay and similar stubs are
// not typed (Policy A).
func DefaultLoadPage() LoadPage {
	return LoadPage{
		BlockLocalFileAccess: true,
		LoadErrorHandling:    LoadErrorAbort,
	}
}
