package prepare

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
	"github.com/chinmay-sawant/blinkless/internal/html"
	"github.com/chinmay-sawant/blinkless/internal/line"
	"github.com/chinmay-sawant/blinkless/internal/load"
)

const (
	maxStylesheetRules    = 1_000_000
	maxImportDepth        = 8
	maxRemoteAssetFetches = 64
)

var (
	errStylesheetLimit      = errors.New("convert: stylesheet rule limit exceeded")
	errStylesheetFetchLimit = errors.New("convert: stylesheet fetch limit exceeded")
)

// SheetOptions configures stylesheet viewport/media gating and warning labels.
type SheetOptions struct {
	ViewportW, ViewportH float64
	MediaType            string
	ObjectIndex          int
	// PageBoxViewport, when set, replaces the gating viewport after inline
	// <style> sheets are parsed. Callers use it to apply inline @page geometry
	// before linked and imported media queries are gated, so size features
	// see the final page box the cascade will use. nil keeps ViewportW/H.
	PageBoxViewport func(inline []*css.Stylesheet) (width, height float64)
	// Cache, when non-nil, reuses sheets parsed by an earlier collection of
	// the same tree. Nil parses and fetches everything again.
	Cache *SheetCache `exhaustruct:"optional"`
}

type sheetCollector struct {
	resources   ResourceContext
	opts        SheetOptions
	log         io.Writer
	sheets      []*css.Stylesheet
	seen        map[string]struct{}
	rules       int
	visits      uint32
	fetches     int
	fetchCapped bool
	err         error
	// inlineSheets / inlineByNode cache the <style> parses from the gating
	// pre-pass so the main walk does not parse inline styles twice.
	inlineSheets []*css.Stylesheet
	inlineByNode map[*html.Node]*css.Stylesheet
}

func collectSheets(ctx context.Context, resources ResourceContext, root *html.Node, opts SheetOptions, log io.Writer) ([]*css.Stylesheet, error) {
	collector := sheetCollector{
		resources: resources, opts: opts, log: log, seen: make(map[string]struct{}),
	}
	if root != nil {
		if collector.opts.PageBoxViewport != nil {
			collector.preparseInlineStyles(ctx, root)

			if collector.err == nil {
				collector.opts.ViewportW, collector.opts.ViewportH = collector.opts.PageBoxViewport(collector.inlineSheets)
			}
		}

		root.Walk(func(node *html.Node) { collector.visit(ctx, node) })
	}

	const softRuleWarn = 25_000

	if collector.rules >= softRuleWarn {
		collector.warn("large stylesheet volume (%d rules); print may be slow", collector.rules)
	}
	if collector.err != nil {
		return collector.sheets, collector.err
	}

	return collector.sheets, nil
}

func (collector *sheetCollector) visit(ctx context.Context, node *html.Node) {
	if collector.err != nil || node == nil || node.Type != html.ElementNode {
		return
	}

	collector.visits++
	if collector.visits&63 == 0 {
		if err := ctx.Err(); err != nil {
			collector.err = err

			return
		}
	}

	switch node.Name {
	case "style":
		collector.collectStyle(ctx, node)
	case "link":
		collector.collectLink(ctx, node)
	}
}

// preparseInlineStyles parses inline <style> sheets once so the caller can
// derive the stylesheet-gating viewport from inline @page geometry before any
// link or @import media query is evaluated. Invalid sheets are skipped here
// and reported once by the main walk.
func (collector *sheetCollector) preparseInlineStyles(ctx context.Context, root *html.Node) {
	if root == nil {
		return
	}

	collector.inlineByNode = make(map[*html.Node]*css.Stylesheet)

	var visits uint32

	root.Walk(func(node *html.Node) {
		if collector.err != nil || node == nil || node.Type != html.ElementNode || node.Name != "style" {
			return
		}

		visits++
		if visits&63 == 0 {
			if err := ctx.Err(); err != nil {
				collector.err = err

				return
			}
		}

		sheet := collector.opts.Cache.inlineSheet(node)
		if sheet == nil {
			parsed, err := parseInlineSheet(styleText(node))
			if err != nil {
				return
			}

			sheet = parsed
			collector.opts.Cache.noteInline(node, sheet)
		}

		collector.inlineByNode[node] = sheet
		collector.inlineSheets = append(collector.inlineSheets, sheet)
	})
}

func (collector *sheetCollector) collectStyle(ctx context.Context, node *html.Node) {
	if collector.err != nil {
		return
	}

	sheet := collector.inlineByNode[node]
	if sheet == nil {
		sheet = collector.opts.Cache.inlineSheet(node)
	}

	if sheet == nil {
		parsed, err := parseInlineSheet(styleText(node))
		if err != nil {
			collector.warn("skipping <style>: %v", err)
			return
		}

		sheet = parsed
		collector.opts.Cache.noteInline(node, sheet)
	}

	base := collector.resources.baseURL()
	collector.addWithImports(ctx, sheet, base, 0, importLayer{}, networkBase(base))
}

func (collector *sheetCollector) collectLink(ctx context.Context, node *html.Node) {
	if collector.err != nil {
		return
	}
	if err := ctx.Err(); err != nil {
		collector.err = err

		return
	}

	if node.Name == "link" && node.Attribute("href") != "" &&
		strings.Contains(strings.ToLower(node.Attribute("rel")), "stylesheet") &&
		node.Attribute("media") != "" {
		collector.opts.Cache.noteViewportGating()
	}

	if !linkStylesheet(node, collector.opts.ViewportW, collector.opts.ViewportH, collector.opts.MediaType) {
		return
	}

	if cached := collector.opts.Cache.linkSheet(node); cached.sheet != nil {
		collector.noteSeen(cached.seen)
		collector.addWithImports(ctx, cached.sheet, cached.base, 0, importLayer{}, collector.remoteLink(cached.base))

		return
	}

	// Fetch is bounded per request by the loader's timeout policy
	// (LoadPage.Timeout, or load.DefaultResponseTimeout when unset); ctx
	// carries the caller's overall deadline and cancellation.
	// The shared fetch cap stops a wide set of link and import URLs.
	if !collector.allowStylesheetFetch() {
		return
	}

	resource, err := collector.resources.Fetch(ctx, node.Attribute("href"))
	if err != nil {
		collector.warn("skipping <link href=%q>: %v", node.Attribute("href"), err)
		return
	}

	sheet, err := css.ParseBytes(resource.Body)
	if err != nil {
		collector.warn("skipping <link href=%q>: %v", node.Attribute("href"), err)
		return
	}
	base := resourceBase(resource)
	remote := collector.remoteLink(base)
	rebaseSheetURLs(sheet, collector.resources.baseURL(), base, remote)
	collector.noteSeen(resource.URL)
	collector.opts.Cache.noteLink(node, cachedSheet{
		sheet: sheet,
		base:  base,
		seen:  resource.URL,
	})
	collector.addWithImports(ctx, sheet, base, 0, importLayer{}, remote)
}

// remoteLink reports whether a linked sheet is remote: it came from the
// network, or a network document supplied it (a data: href).
func (collector *sheetCollector) remoteLink(base string) bool {
	return networkBase(base) || networkBase(collector.resources.baseURL())
}

type importLayer struct {
	active bool
	name   string
}

func combineImportLayer(outer importLayer, rule css.ImportRule) importLayer {
	if !rule.HasLayer {
		return outer
	}
	if !outer.active {
		return importLayer{active: true, name: rule.Layer}
	}
	if outer.name == "" || rule.Layer == "" {
		return importLayer{active: true, name: ""}
	}
	return importLayer{active: true, name: outer.name + "." + rule.Layer}
}

// addWithImports appends imported sheets (recursively) before sheet so @import
// rules precede the importer, matching CSS cascade order.
func (collector *sheetCollector) addWithImports(
	ctx context.Context, sheet *css.Stylesheet, base string, depth int, layer importLayer, remote bool,
) {
	if sheet == nil || collector.err != nil {
		return
	}
	collector.fetchImports(ctx, sheet, base, depth, layer, remote)
	if collector.err != nil {
		return
	}
	collector.add(sheet)
}

func (collector *sheetCollector) fetchImports(
	ctx context.Context, sheet *css.Stylesheet, base string, depth int, layer importLayer, remote bool,
) {
	if collector.err != nil || sheet == nil || len(sheet.Imports) == 0 {
		return
	}
	if depth >= maxImportDepth {
		collector.warn("skipping nested @import: depth exceeds %d", maxImportDepth)
		return
	}
	for index := range sheet.Imports {
		collector.fetchOneImport(ctx, sheet, index, base, depth, layer, remote)
	}
}

func (collector *sheetCollector) fetchOneImport(
	ctx context.Context, sheet *css.Stylesheet, index int, base string, depth int, layer importLayer, remote bool,
) {
	if collector.err != nil {
		return
	}

	if err := ctx.Err(); err != nil {
		collector.err = err

		return
	}

	ref := collector.prepareImportRef(sheet.Imports[index], base)
	if ref == "" {
		return
	}

	// A remote sheet, or anything it imports, stays on the network.
	if remote && !remoteImportAllowed(base, ref) {
		collector.warn("skipping @import %q: a remote stylesheet may not load local files", ref)

		return
	}

	nextLayer := combineImportLayer(layer, sheet.Imports[index])

	key := importKey{sheet: sheet, index: index}
	if cached := collector.opts.Cache.importSheet(key); cached.sheet != nil {
		collector.noteSeen(cached.seen)
		collector.addWithImports(ctx, cached.sheet, cached.base, depth+1, nextLayer, remote || networkBase(cached.base))

		return
	}

	imported, sheetBase, seen := collector.loadImportedSheet(ctx, base, ref)
	if imported == nil {
		return
	}

	remote = remote || networkBase(sheetBase)
	rebaseSheetURLs(imported, collector.resources.baseURL(), sheetBase, remote)

	if nextLayer.active {
		imported.WrapInLayer(nextLayer.name)
	}

	collector.opts.Cache.noteImport(key, cachedSheet{
		sheet: imported,
		base:  sheetBase,
		seen:  seen,
	})
	collector.addWithImports(ctx, imported, sheetBase, depth+1, nextLayer, remote)
}

func (collector *sheetCollector) prepareImportRef(rule css.ImportRule, base string) string {
	ref := importRef(rule.URL)
	if ref == "" {
		return ""
	}

	if rule.Media != "" {
		collector.opts.Cache.noteViewportGating()
		if !css.MediaMatches(
			rule.Media,
			collector.opts.MediaType,
			collector.opts.ViewportW,
			collector.opts.ViewportH,
		) {
			return ""
		}
	}

	resolved := resolvedRef(base, ref)
	if collector.seenURL(resolved) {
		return ""
	}

	collector.noteSeen(resolved)

	return ref
}

func (collector *sheetCollector) loadImportedSheet(
	ctx context.Context, base, ref string,
) (*css.Stylesheet, string, string) {
	resource, err := collector.fetchRef(ctx, base, ref)
	if err != nil {
		if !errors.Is(err, errStylesheetFetchLimit) {
			collector.warn("skipping @import %q: %v", ref, err)
		}

		return nil, "", ""
	}

	if resource == nil || resource.Skip {
		collector.warn("skipping @import %q: resource skipped", ref)

		return nil, "", ""
	}

	// A redirect or alias can land on an already-seen stylesheet even when the
	// original ref did not match; treat a different final URL as the cycle
	// key. The resolved ref itself was just marked seen above, so only a
	// different final URL counts here.
	if resolved := resolvedRef(base, ref); resource.URL != resolved && collector.seenURL(resource.URL) {
		collector.warn("skipping @import %q: stylesheet cycle detected via %q", ref, resource.URL)

		return nil, "", ""
	}

	collector.noteSeen(resource.URL)

	sheet, err := css.ParseBytes(resource.Body)
	if err != nil {
		collector.warn("skipping @import %q: %v", ref, err)

		return nil, "", ""
	}

	return sheet, resourceBase(resource), resource.URL
}

// remoteImportAllowed reports whether a remote sheet may import ref.
func remoteImportAllowed(base, ref string) bool {
	if isDataURL(ref) {
		return true
	}

	parsed, err := url.Parse(resolvedRef(base, ref))

	return err == nil && (networkScheme(parsed.Scheme) || parsed.Scheme == "" && parsed.Host != "")
}

// fetchRef loads ref with the same ACL as <link rel=stylesheet>. Relative
// imports resolve against the current sheet base, not the document base.
func (collector *sheetCollector) fetchRef(ctx context.Context, base, ref string) (*load.Resource, error) {
	if !collector.allowStylesheetFetch() {
		return nil, errStylesheetFetchLimit
	}

	resources := collector.resources.withBase(base)

	resource, err := resources.Fetch(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("fetch imported stylesheet %q: %w", ref, err)
	}

	return resource, nil
}

// allowStylesheetFetch counts one link or import fetch against the cap.
// Further fetches are skipped after the cap, with a single warning.
func (collector *sheetCollector) allowStylesheetFetch() bool {
	if collector.fetches >= maxRemoteAssetFetches {
		if !collector.fetchCapped {
			collector.warn("skipping further stylesheet fetches: limit %d", maxRemoteAssetFetches)
			collector.fetchCapped = true
		}

		return false
	}

	collector.fetches++

	return true
}

func (collector *sheetCollector) seenURL(raw string) bool {
	if raw == "" || collector.seen == nil {
		return false
	}

	_, ok := collector.seen[raw]

	return ok
}

func (collector *sheetCollector) noteSeen(raw string) {
	if raw == "" {
		return
	}

	if collector.seen == nil {
		collector.seen = make(map[string]struct{})
	}

	collector.seen[raw] = struct{}{}
}

func resourceBase(resource *load.Resource) string {
	if resource == nil {
		return ""
	}

	if resource.Base != "" {
		return resource.Base
	}

	return resource.URL
}

// hasFontExtension reports whether uri's path ends with ext, ignoring any
// query string or fragment so a cache-busting suffix cannot hide the type.
func hasFontExtension(uri, ext string) bool {
	path := uri
	if parsed, err := url.Parse(uri); err == nil && parsed.Path != "" {
		path = parsed.Path
	}

	return strings.HasSuffix(strings.ToLower(path), ext)
}

func importRef(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) >= 4 && strings.EqualFold(raw[:4], "url(") && strings.HasSuffix(raw, ")") {
		raw = strings.TrimSpace(raw[4 : len(raw)-1])
	}

	return strings.Trim(raw, `"' `)
}

func resolvedRef(base, ref string) string {
	parsed, err := url.Parse(strings.TrimSpace(ref))
	if err != nil {
		return strings.TrimSpace(ref)
	}

	if parsed.IsAbs() || strings.TrimSpace(base) == "" {
		return parsed.String()
	}

	baseURL, err := url.Parse(base)
	if err != nil {
		return parsed.String()
	}

	return baseURL.ResolveReference(parsed).String()
}

func (collector *sheetCollector) add(sheet *css.Stylesheet) {
	if sheet == nil {
		return
	}

	collector.rules += len(sheet.Rules)
	if collector.rules > maxStylesheetRules {
		collector.err = fmt.Errorf("%w: got %d, limit %d", errStylesheetLimit, collector.rules, maxStylesheetRules)
		return
	}
	collector.sheets = append(collector.sheets, sheet)
}

func (collector *sheetCollector) warn(format string, args ...any) {
	if collector.log == nil {
		return
	}
	warnObject(collector.log, collector.opts.ObjectIndex, format, args...)
}

// warnObject writes one warning, naming the object only when idx counts one.
// css.Apply loads a single document and passes 0.
func warnObject(log io.Writer, idx int, format string, args ...any) {
	if idx > 0 {
		format, args = "object %d: "+format, append([]any{idx}, args...)
	}

	line.Emit(log, line.Warn, format, args...)
}

func styleText(node *html.Node) string {
	var out strings.Builder
	for _, child := range node.Children {
		if child.Type == html.TextNode {
			out.WriteString(child.Text)
		}
	}
	return out.String()
}

func linkStylesheet(node *html.Node, viewportW, viewportH float64, mediaType string) bool {
	if node.Name != "link" || node.Attribute("href") == "" {
		return false
	}
	if !strings.Contains(strings.ToLower(node.Attribute("rel")), "stylesheet") {
		return false
	}
	media := node.Attribute("media")
	return media == "" || css.MediaMatches(media, mediaType, viewportW, viewportH)
}

func mergeFontFaces(
	ctx context.Context,
	resources ResourceContext,
	registry *pdf.Registry,
	sheets []*css.Stylesheet,
	idx int,
	log io.Writer,
) *pdf.Registry {
	fetches := 0
	fetchCapped := false
	budget := maxDocumentFontBytes

	for _, sheet := range sheets {
		if ctx != nil && ctx.Err() != nil {
			return registry
		}
		if sheet == nil {
			continue
		}
		for _, face := range sheet.FontFaces {
			if ctx != nil && ctx.Err() != nil {
				return registry
			}
			registry = mergeFontFace(ctx, resources, registry, face, idx, log, &fetches, &fetchCapped, &budget)
		}
	}
	return registry
}

func mergeFontFace(
	ctx context.Context,
	resources ResourceContext,
	registry *pdf.Registry,
	face css.FontFace,
	idx int,
	log io.Writer,
	fetches *int,
	fetchCapped *bool,
	budget *int,
) *pdf.Registry {
	for _, uri := range css.FontFaceURLs(face.Src) {
		if fontSourceFetched(resources, uri) && !allowFontFetch(fetches, fetchCapped, idx, log) {
			continue
		}
		font, ok := fetchFontFace(ctx, resources, uri, idx, log, budget)
		if !ok {
			continue
		}
		if face.Family != "" {
			font.PostScriptName = strings.ReplaceAll(face.Family, " ", "")
		}
		if registry == nil {
			registry = pdf.NewRegistry()
		}
		registry.AddFont(font)
		if face.Family != "" {
			registry.AddFamilyAlias(face.Family, font)
		}
	}
	return registry
}

// fontByteCap is the largest font payload accepted before decoding. It mirrors
// internal/fonts.maxFontBytes, tightened by the loader's body limit when one is
// configured.
func fontByteCap(resources ResourceContext) int64 {
	const maxFontSrcBytes = int64(32 << 20)

	if loader := resources.resource.Loader(); loader != nil && loader.MaxBodySize > 0 {
		return min(loader.MaxBodySize, maxFontSrcBytes)
	}

	return maxFontSrcBytes
}

// fontBodyWithinCap applies the font size cap before Decode so a hostile
// payload cannot force decompression or table parsing before the size is
// checked.
func fontBodyWithinCap(resources ResourceContext, body []byte) bool {
	return int64(len(body)) <= fontByteCap(resources)
}

func isDataURL(uri string) bool {
	uri = strings.TrimSpace(uri)

	return len(uri) >= len("data:") && strings.EqualFold(uri[:len("data:")], "data:")
}

// localFontRef reports whether an already resolved reference names a local
// file. Every other scheme, and every remote host, counts as network.
func localFontRef(resolved string) bool {
	parsed, err := url.Parse(resolved)
	if err != nil {
		return false
	}

	if parsed.Scheme != "" && !strings.EqualFold(parsed.Scheme, "file") {
		return false
	}

	return parsed.Host == "" || strings.EqualFold(parsed.Host, "localhost")
}

// fontSourceFetched reports whether uri is loaded with resources.Fetch. data:
// sources are decoded in process; EOT and network WOFF2 are refused before any
// request. None of those count against the fetch cap.
func fontSourceFetched(resources ResourceContext, uri string) bool {
	if isDataURL(uri) || hasFontExtension(uri, ".eot") {
		return false
	}

	return !hasFontExtension(uri, ".woff2") ||
		localFontRef(resolvedRef(resources.baseURL(), strings.TrimSpace(uri)))
}

// clipFontRef keeps a data: URL from flooding the log.
func clipFontRef(uri string) string {
	const limit = 96

	if len(uri) <= limit {
		return uri
	}

	return uri[:limit] + "..."
}

// allowFontFetch counts one remote font fetch. Nil fetches means a direct
// single-URL call with no collection cap.
func allowFontFetch(fetches *int, capped *bool, idx int, log io.Writer) bool {
	if fetches == nil {
		return true
	}

	if *fetches >= maxRemoteAssetFetches {
		if capped != nil && !*capped {
			warnObject(log, idx, "skipping further font fetches after %d", maxRemoteAssetFetches)

			*capped = true
		}

		return false
	}

	*fetches++

	return true
}

// maxDocumentFontBytes caps the decoded @font-face bytes of one document.
const maxDocumentFontBytes = 128 << 20

var (
	errFontSourceRefused = errors.New(
		"skipped (accepted: local or http(s) TTF, OTF and WOFF1; WOFF2 from local files and data: URLs)")
	errFontDataNotWOFF2 = errors.New("skipped (data: font sources must be WOFF2)")
	errFontNetworkWOFF2 = errors.New("skipped (WOFF2 is not accepted from the network)")
	errFontBodyTooLarge = errors.New("exceeds the font byte limit")
	errFontBudget       = errors.New("exceeds the per-document font byte limit")
)

// fetchFontFace loads and parses one @font-face source. budget holds the
// decoded bytes this document may still use.
func fetchFontFace(
	ctx context.Context,
	resources ResourceContext,
	uri string,
	idx int,
	log io.Writer,
	budget *int,
) (*pdf.Font, bool) {
	font, err := loadFontFace(ctx, resources, uri, budget)
	if err != nil {
		warnObject(log, idx, "@font-face src %q: %v", clipFontRef(uri), err)

		return nil, false
	}

	return font, true
}

func loadFontFace(ctx context.Context, resources ResourceContext, uri string, budget *int) (*pdf.Font, error) {
	body, err := fontSourceBytes(ctx, resources, uri)
	if err != nil {
		return nil, err
	}

	sfnt, err := decodeFontBody(body, budget)
	if err != nil {
		return nil, err
	}

	return pdf.ParseFontBytes(sfnt)
}

// fontSourceBytes returns the raw font payload after applying the source
// policy: WOFF2 only from local files and data: URLs, and nothing but WOFF2
// from data: URLs.
func fontSourceBytes(ctx context.Context, resources ResourceContext, uri string) ([]byte, error) {
	if isDataURL(uri) {
		body, err := load.DecodeDataURL(strings.TrimSpace(uri), fontByteCap(resources))
		if err != nil {
			return nil, fmt.Errorf("data URL: %w", err)
		}

		if !isWOFF2(body) {
			return nil, errFontDataNotWOFF2
		}

		return body, nil
	}

	if !fontSourceFetched(resources, uri) {
		return nil, errFontSourceRefused
	}

	resource, err := resources.Fetch(ctx, uri)
	if err != nil {
		return nil, err
	}

	if !fontBodyWithinCap(resources, resource.Body) {
		return nil, fmt.Errorf("%d bytes %w", len(resource.Body), errFontBodyTooLarge)
	}

	// Check the requested reference and the final URL: a redirect or a host
	// fetch must not turn a network response into a local one.
	if isWOFF2(resource.Body) && (!localFontRef(resolvedRef(resources.baseURL(), uri)) ||
		resource.URL != "" && resource.Kind != load.KindFile && !localFontRef(resource.URL)) {
		return nil, errFontNetworkWOFF2
	}

	return resource.Body, nil
}

func isWOFF2(body []byte) bool {
	return len(body) >= 4 && string(body[:4]) == "wOF2"
}

// decodeFontBody turns a payload into SFNT bytes and charges them to budget.
// A WOFF2 file that fails after decompression is charged too.
func decodeFontBody(body []byte, budget *int) ([]byte, error) {
	var (
		sfnt = body
		used int
		err  error
	)

	switch {
	case isWOFF2(body):
		sfnt, used, err = pdf.DecodeWOFF2Budget(body, *budget)
		*budget -= min(used, *budget)

		return sfnt, err
	case len(body) >= 4 && string(body[:4]) == "wOFF":
		sfnt, err = pdf.DecodeWOFF(body)
		if err != nil {
			return nil, err
		}
	}

	if len(sfnt) > *budget {
		return nil, errFontBudget
	}

	*budget -= len(sfnt)

	return sfnt, nil
}
