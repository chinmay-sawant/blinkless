package css

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/internal/convert/prepare"
	icss "github.com/chinmay-sawant/blinkless/internal/css"
	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
	ihtml "github.com/chinmay-sawant/blinkless/internal/html"
	"github.com/chinmay-sawant/blinkless/internal/load"
	"github.com/chinmay-sawant/blinkless/internal/pubstate"
	"github.com/chinmay-sawant/blinkless/internal/settings"
)

// cssPxToPt matches the layout conversion: 1 CSS pixel is 0.75 points at
// 96 dpi.
const cssPxToPt = 0.75

// The initializer runs before any caller can call Apply. Apply must not write
// package state, because layout can read pubstate.StyledOf from another
// goroutine.
var _ = pubstate.RegisterStyled(func(doc any) (pubstate.Styled, bool) {
	styled, ok := doc.(*Document)
	if !ok || styled == nil || styled.root == nil {
		return pubstate.Styled{}, false
	}

	return pubstate.Styled{
		Root:             styled.root,
		Mode:             styled.root.Mode,
		Sheets:           styled.sheets,
		Registry:         styled.registry,
		Media:            styled.media,
		WidthPx:          styled.widthPx,
		HeightPx:         styled.heightPx,
		ViewportWidthPt:  styled.viewportWidthPt,
		ViewportHeightPt: styled.viewportHeightPt,
		State:            styled.state,
	}, true
})

// Sheet is one parsed stylesheet.
type Sheet struct {
	sheet *icss.Stylesheet
}

// Document is one HTML tree plus the stylesheets that apply to it.
type Document struct {
	root     *ihtml.Node
	sheets   []*icss.Stylesheet
	registry *pdf.Registry
	media    string
	widthPx  int
	heightPx int
	// viewportWidthPt and viewportHeightPt carry Options.ViewportWidthPt and
	// Options.ViewportHeightPt.
	viewportWidthPt  float64
	viewportHeightPt float64
	state            icss.MatchState
	// extra keeps the caller's sheets so Relayout can re-append them without
	// re-parsing.
	extra []*Sheet
	// cache keeps the parsed <style>, <link>, and @import sheets so Relayout
	// can skip parsing and fetching.
	cache *prepare.SheetCache
	// version is the tree's MutationVersion when sheets were collected. A
	// state-only Relayout reuses sheets and registry while it still matches.
	version uint64
	// restrictNetwork carries Options.RestrictNetwork into Relayout.
	restrictNetwork bool
	// log carries Options.Log into Relayout.
	log io.Writer
	// baseURL, fetch, and fontPaths carry the caller's Options into Relayout.
	baseURL   string
	fetch     func(ctx context.Context, rawURL string) ([]byte, error)
	fontPaths []string
	// states memoizes UsesStatePseudo for sheets; documents that share the
	// same sheets share it.
	states *statePseudoMemo
}

// Options selects the viewport and any stylesheets beyond the document.
// WidthPx and HeightPx are CSS pixels. Media is "screen" or "print".
// An empty Media means screen. Extra sheets are applied after the
// document's own style elements.
type Options struct {
	WidthPx  int
	HeightPx int
	// ViewportWidthPt and ViewportHeightPt, when positive, are the exact
	// viewport in points. They override the point size WidthPx and HeightPx
	// imply (px * 0.75), so a paper size such as A4 (595.28pt) is not
	// rounded to whole CSS pixels. WidthPx and HeightPx stay the integer
	// pixel size used elsewhere.
	ViewportWidthPt  float64
	ViewportHeightPt float64
	Media            string
	Extra            []*Sheet
	// Focus, Hover, and Active carry the ids of the focused, hovered, and
	// pressed elements for the stateful pseudo-classes. Empty means none.
	// :hover also matches every ancestor of the hovered element.
	Focus  string
	Hover  string
	Active string
	// RestrictNetwork limits the network fetches Apply makes for linked and
	// imported stylesheets and for @font-face sources. When true, hosts that
	// resolve to loopback, private, link-local, or metadata addresses are
	// refused, and a redirect may not leave the original host. The default
	// (false) keeps the permissive behavior: any http or https host is allowed.
	// Set it when the document comes from an untrusted source.
	RestrictNetwork bool
	// BaseURL resolves relative <link>, @import, and @font-face references.
	// Empty keeps the default "inline" base. A url() in a linked or imported
	// sheet resolves against that sheet.
	BaseURL string
	// Fetch, when non-nil, serves subresource fetches (<link>, @import, and
	// @font-face) in place of the built-in loader so a host can enforce its
	// own ACL or network transport.
	Fetch func(ctx context.Context, rawURL string) ([]byte, error)
	// FontPaths names directories or .ttf/.otf/.woff2 files to index into the base
	// font registry before @font-face rules are merged.
	FontPaths []string
	// PageBoxViewport, when non-nil, resolves inline @page rules into the
	// printable content box (in points) before evaluating <link media> and
	// @import media queries.
	PageBoxViewport func(rules []PageRule) (widthPt, heightPt float64)
	// Log, when non-nil, receives one warning line for each stylesheet or
	// @font-face source that was refused or failed to load or decode. Apply
	// writes to it before returning; Relayout writes to it again when it has
	// to collect the sheets again, so a writer shared by concurrent calls must
	// be safe for concurrent use. Nil discards the warnings.
	Log io.Writer
}

// Parse parses one stylesheet.
func Parse(source string) (*Sheet, error) {
	sheet, err := icss.Parse(source)
	if err != nil {
		return nil, fmt.Errorf("css: parse: %w", err)
	}

	if sheet == nil {
		return nil, errEmptySheet
	}

	return &Sheet{sheet: sheet}, nil
}

// Apply collects the document's style elements and the extra sheets.
// The returned document is what layout.DisplayList places. The HTML tree is the
// one html.Parse produced.
func Apply(ctx context.Context, doc *html.Document, opts Options) (*Document, error) {
	if ctx == nil {
		return nil, ErrNilContext
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("css: context: %w", err)
	}

	if doc == nil {
		return nil, ErrNilDocument
	}

	if opts.WidthPx <= 0 || opts.HeightPx <= 0 {
		return nil, ErrBadSize
	}

	media, kind, err := mediaType(opts.Media)
	if err != nil {
		return nil, err
	}

	root := pubstate.Root(doc)
	if root == nil {
		return nil, errUnreadable
	}

	// The Document outlives the call and Relayout re-appends Extra and reuses
	// FontPaths, so it must not alias the caller's slices: a later append or
	// element edit by the caller would change every future relayout.
	opts.Extra = slices.Clone(opts.Extra)
	opts.FontPaths = slices.Clone(opts.FontPaths)

	cache := prepare.NewSheetCache()

	sheets, registry, err := collect(ctx, root, opts, kind, media, cache, nil)
	if err != nil {
		return nil, err
	}

	return &Document{
		root:             root,
		sheets:           sheets,
		registry:         registry,
		media:            kind,
		widthPx:          opts.WidthPx,
		heightPx:         opts.HeightPx,
		viewportWidthPt:  opts.ViewportWidthPt,
		viewportHeightPt: opts.ViewportHeightPt,
		state:            icss.NewMatchState(root, opts.Focus, opts.Hover, opts.Active),
		extra:            opts.Extra,
		cache:            cache,
		version:          root.SheetVersion(),
		states:           new(statePseudoMemo),

		restrictNetwork: opts.RestrictNetwork,
		log:             opts.Log,
		baseURL:         opts.BaseURL,
		fetch:           opts.Fetch,
		fontPaths:       opts.FontPaths,
	}, nil
}

func mediaType(media string) (settings.MediaType, string, error) {
	switch strings.ToLower(strings.TrimSpace(media)) {
	case "", "screen":
		return settings.MediaScreen, "screen", nil
	case "print":
		return settings.MediaPrint, "print", nil
	default:
		return 0, "", fmt.Errorf("%w: %q", ErrBadMedia, media)
	}
}

// maxFetchBodyBytes caps each stylesheet or font body this package fetches.
// It matches the 32 MiB stylesheet limit instead of the loader's 100 MiB
// default. Apply loads no images, so this does not touch the image limit.
const maxFetchBodyBytes = 32 << 20

func newLoader(restrict bool) (*load.Loader, error) {
	var (
		loader *load.Loader
		err    error
	)

	if restrict {
		loader, err = load.NewLoaderWithNetworkPolicy(settings.LoadGlobal{}, load.RestrictedNetworkPolicy())
	} else {
		loader, err = load.NewLoaderWithError(settings.LoadGlobal{})
	}

	if err != nil {
		return nil, err
	}

	if err := loader.SetMaxBodySize(maxFetchBodyBytes); err != nil {
		return nil, err
	}

	return loader, nil
}

func collect(
	ctx context.Context,
	root *ihtml.Node,
	opts Options,
	kind string,
	media settings.MediaType,
	cache *prepare.SheetCache,
	prev *Document,
) ([]*icss.Stylesheet, *pdf.Registry, error) {
	base := opts.BaseURL
	if base == "" {
		base = "inline"
	}

	page := settings.LoadPage{MediaType: media}

	var resources prepare.ResourceContext
	if opts.Fetch != nil {
		resources = prepare.NewResourceContext(nil, base, page).WithFetch(opts.Fetch)
	} else {
		// Style sheets, fonts, and images load with the loader's default limits:
		// no cookies, POST data, proxy, or custom headers. Only the media type
		// below reaches the load page.
		loader, err := newLoader(opts.RestrictNetwork)
		if err != nil {
			return nil, nil, fmt.Errorf("css: loader: %w", err)
		}

		// The loader lives for this call only. Drop pooled connections on return.
		defer loader.CloseIdleConnections()

		resources = prepare.NewResourceContext(loader, base, page)
	}
	var pageBoxVP func([]*icss.Stylesheet) (float64, float64)
	// The closure captures only the callback. Capturing opts itself would
	// move the whole options struct to the heap on every call, including the
	// common one where no callback is set.
	if resolveBox := opts.PageBoxViewport; resolveBox != nil {
		pageBoxVP = func(inline []*icss.Stylesheet) (float64, float64) {
			return resolveBox(pageRulesFromSheets(inline))
		}
	}

	log := opts.Log
	if log == nil {
		log = io.Discard
	}

	sheetOpts := prepare.SheetOptions{
		ViewportW:       viewportPt(opts.ViewportWidthPt, opts.WidthPx),
		ViewportH:       viewportPt(opts.ViewportHeightPt, opts.HeightPx),
		MediaType:       kind,
		ObjectIndex:     0,
		PageBoxViewport: pageBoxVP,
		Cache:           cache,
	}

	sheets, err := prepare.CollectTreeSheets(ctx, resources, root, sheetOpts, log)
	if err != nil {
		return nil, nil, fmt.Errorf("css: sheets: %w", err)
	}

	sheets, err = appendExtra(sheets, opts.Extra)
	if err != nil {
		return nil, nil, err
	}

	if prev != nil && sameSheets(sheets, prev.sheets) {
		return sheets, prev.registry, nil
	}

	var baseRegistry *pdf.Registry
	if len(opts.FontPaths) > 0 {
		baseRegistry = pdf.RegistryFromPaths(opts.FontPaths, false)
	}

	registry := resources.MergeFontFaces(ctx, baseRegistry, sheets, 0, log)

	return sheets, registry, nil
}

func appendExtra(sheets []*icss.Stylesheet, extra []*Sheet) ([]*icss.Stylesheet, error) {
	if len(extra) == 0 {
		return sheets, nil
	}

	out := make([]*icss.Stylesheet, 0, len(sheets)+len(extra))
	out = append(out, sheets...)

	for _, sheet := range extra {
		if sheet == nil || sheet.sheet == nil {
			return nil, errNilSheet
		}

		out = append(out, sheet.sheet)
	}

	return out, nil
}

// viewportPt returns the exact point size when set, else px converted to points.
func viewportPt(exactPt float64, px int) float64 {
	if exactPt > 0 {
		return exactPt
	}

	return float64(px) * cssPxToPt
}
