// Package prepare owns the shared load, parse, stylesheet, and font-resource
// phase that css.Apply drives before layout.
package prepare

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/errs"
	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
	"github.com/chinmay-sawant/blinkless/internal/html"
	"github.com/chinmay-sawant/blinkless/internal/line"
	"github.com/chinmay-sawant/blinkless/internal/load"
	"github.com/chinmay-sawant/blinkless/internal/settings"
)

var (
	errNoResourceLoader = errors.New("convert: resource context has no loader")
	errNilLoader        = load.ErrNilLoader
	errNilContext       = errs.ErrNilContext
	// Static validation errors: dynamic values wrap with %w at the return
	// site so messages keep their detail.
	errInvalidViewport  = errors.New("convert: viewport must be finite and non-negative")
	errInvalidMediaType = errors.New("convert: media type")
)

// ResourceContext is the preparation-side behaviour around one load
// ResourceContext. The load package owns the loader, resolved base URL, and
// cloned per-page policy; preparation must not reconstruct or mutate those
// values while fetching stylesheets, fonts, or images.
//
// Loader, Base, and Load remain as deprecated compatibility snapshots for
// callers that have not yet migrated to the load seam. They are deliberately
// not consulted by any method in this type. In particular, mutating one of
// these snapshots cannot change the policy used by Fetch, CollectSheets, or
// MergeFontFaces. New code should pass the load.ResourceContext directly to
// preparation helpers as those callers are migrated.
type ResourceContext struct {
	resource load.ResourceContext
	fetch    func(ctx context.Context, rawURL string) ([]byte, error)
	base     string
	ready    bool

	// Deprecated: compatibility snapshot; use the context's resource methods.
	Loader *load.Loader
	// Deprecated: compatibility snapshot; use the context's resource methods.
	Base string
	// Deprecated: compatibility snapshot; use the context's resource methods.
	Load settings.LoadPage
}

// NewResourceContext creates the resource seam used by document
// preparation.
//
// A nil loader produces a degraded context (ready=false): Bound returns the
// zero resource context, Fetch fails with errNoResourceLoader, and
// CollectSheets / MergeFontFaces no-op (nil sheets, unchanged registry).
// This matches the legacy warn-and-continue callers. Document rejects nil
// loaders before construction, so new code should go through Document and
// treat a degraded context as a construction mistake, not a feature.
func NewResourceContext(loader *load.Loader, base string, loadPage settings.LoadPage) ResourceContext {
	resources := ResourceContext{
		base:   base,
		Loader: loader,
		Base:   base,
		Load:   loadPage,
		ready:  loader != nil,
	}
	if loader != nil {
		resource := &load.Resource{Base: base}

		// ForResource clones loadPage. Keep this private value as the sole authority
		// for all subsequent subresource resolution and policy checks.
		resources.resource = loader.ForResource(resource, loadPage)
	}

	return resources
}

// WithFetch returns a copy of r whose subresource fetches are served by fetch
// instead of the underlying loader. A nil fetch leaves r unchanged.
func (r ResourceContext) WithFetch(fetch func(ctx context.Context, rawURL string) ([]byte, error)) ResourceContext {
	if fetch == nil {
		return r
	}

	r.fetch = fetch
	r.ready = true

	return r
}

func (r ResourceContext) baseURL() string {
	if r.base != "" {
		return r.base
	}

	return r.resource.Base()
}

func (r ResourceContext) withBase(base string) ResourceContext {
	if base == "" || base == r.baseURL() {
		return r
	}

	out := r
	out.base = base
	if loader := r.resource.Loader(); loader != nil {
		out.resource = loader.ForResource(&load.Resource{Base: base}, r.resource.PageLoad())
	}

	return out
}

// Bound is the authoritative load seam (not the deprecated snapshot fields).
func (r ResourceContext) Bound() load.ResourceContext {
	return r.resource
}

// Fetch resolves and loads a document-relative subresource.
func (r ResourceContext) Fetch(ctx context.Context, ref string) (*load.Resource, error) {
	if !r.ready {
		return nil, errNoResourceLoader
	}
	if ctx == nil {
		return nil, errNilContext
	}
	if r.fetch != nil {
		resolved := resolvedRef(r.baseURL(), ref)
		body, err := r.fetch(ctx, resolved)
		if err != nil {
			return nil, fmt.Errorf("fetch %q: %w", ref, err)
		}

		return &load.Resource{
			URL:  resolved,
			Base: resolved,
			Body: body,
		}, nil
	}

	res, err := r.resource.Fetch(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("fetch %q: %w", ref, err)
	}

	return res, nil
}

// CollectSheets gathers stylesheets through this document's resource policy.
func (r ResourceContext) CollectSheets(ctx context.Context, root *html.Node, opts SheetOptions, log io.Writer) []*css.Stylesheet {
	if !r.ready {
		return nil
	}
	if ctx == nil {
		if log != nil {
			line.Emit(log, line.Warn, "stylesheet collection: %v", errNilContext)
		}

		return nil
	}

	sheets, err := collectSheets(ctx, r, root, opts, log)
	if err != nil && log != nil {
		line.Emit(log, line.Warn, "stylesheet collection: %v", err)
	}

	return sheets
}

// CollectTreeSheets collects stylesheets from an already parsed root.
// CollectSheets logs a collector error and drops it. This returns that error.
func CollectTreeSheets(
	ctx context.Context,
	resources ResourceContext,
	root *html.Node,
	opts SheetOptions,
	log io.Writer,
) ([]*css.Stylesheet, error) {
	return resources.collectSheets(ctx, root, opts, log)
}

// MergeFontFaces loads @font-face resources through this document's policy.
func (r ResourceContext) MergeFontFaces(ctx context.Context, registry *pdf.Registry, sheets []*css.Stylesheet, idx int, log io.Writer) *pdf.Registry {
	if !r.ready {
		return registry
	}
	if ctx == nil {
		if log != nil {
			line.Emit(log, line.Warn, "font-face merge: %v", errNilContext)
		}

		return registry
	}

	return mergeFontFaces(ctx, r, registry, sheets, idx, log)
}

// Options controls the shared document preparation phase.
type Options struct {
	ViewportW       float64
	ViewportH       float64
	MediaType       string
	ObjectIndex     int
	SimplifyDOM     bool
	SimplifyProfile string
	// PageBoxViewport, when set, replaces the stylesheet-gating viewport after
	// inline <style> sheets are parsed (see SheetOptions.PageBoxViewport).
	PageBoxViewport func(inline []*css.Stylesheet) (width, height float64)
}

// validate rejects viewport and media values that would silently mis-gate
// stylesheet collection. A zero viewport is allowed (callers may leave it
// to the engine default); negative or non-finite values and unknown media
// types are caller mistakes and fail fast instead of producing empty
// stylesheet gating.
func (o Options) validate() error {
	if !finiteNonNegative(o.ViewportW) || !finiteNonNegative(o.ViewportH) {
		return fmt.Errorf("%w, got %g x %g",
			errInvalidViewport, o.ViewportW, o.ViewportH)
	}

	switch strings.ToLower(strings.TrimSpace(o.MediaType)) {
	case "", "print", "screen":
		return nil
	default:
		return fmt.Errorf("%w %q is not print or screen", errInvalidMediaType, o.MediaType)
	}
}

func finiteNonNegative(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0
}

// Prepared is the output of the shared load/parse/resource phase.
type Prepared struct {
	Resource  *load.Resource
	Root      *html.Node
	Resources ResourceContext
	Sheets    []*css.Stylesheet
	Registry  *pdf.Registry
}

// Document loads and parses one document, gathers stylesheets, and
// merges its @font-face resources. A skipped resource returns a nil Root.
func Document(ctx context.Context, loader *load.Loader, page string, loadPage settings.LoadPage, registry *pdf.Registry, opts Options, log io.Writer) (*Prepared, error) {
	if loader == nil {
		return nil, errNilLoader
	}
	if ctx == nil {
		return nil, errNilContext
	}

	if err := opts.validate(); err != nil {
		return nil, err
	}

	res, err := loader.Load(ctx, page, loadPage)
	if err != nil {
		return nil, fmt.Errorf("load %q: %w", page, err)
	}

	prep := &Prepared{
		Resource:  res,
		Resources: NewResourceContext(loader, res.Base, loadPage),
		Registry:  registry,
	}
	if res.Skip {
		return prep, nil
	}

	root, err := html.ParseDocument(res.Body)
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}

	prep.Root = root
	prep.Sheets, err = prep.Resources.collectSheets(ctx, root, SheetOptions{
		ViewportW: opts.ViewportW, ViewportH: opts.ViewportH,
		MediaType: opts.MediaType, ObjectIndex: opts.ObjectIndex,
		PageBoxViewport: opts.PageBoxViewport,
	}, log)
	if err != nil {
		return nil, fmt.Errorf("collect stylesheets: %w", err)
	}

	prep.Sheets = AppendSimplifySheet(prep.Sheets, opts.SimplifyDOM, opts.SimplifyProfile)
	prep.Registry = prep.Resources.mergeFontFaces(ctx, registry, prep.Sheets, opts.ObjectIndex, log)

	return prep, nil
}

func (r ResourceContext) collectSheets(ctx context.Context, root *html.Node, opts SheetOptions, log io.Writer) ([]*css.Stylesheet, error) {
	if !r.ready {
		return nil, errNoResourceLoader
	}
	if ctx == nil {
		return nil, errNilContext
	}

	return collectSheets(ctx, r, root, opts, log)
}

func (r ResourceContext) mergeFontFaces(ctx context.Context, registry *pdf.Registry, sheets []*css.Stylesheet, idx int, log io.Writer) *pdf.Registry {
	if !r.ready {
		return registry
	}
	if ctx == nil {
		if log != nil {
			line.Emit(log, line.Warn, "font-face merge: %v", errNilContext)
		}

		return registry
	}

	return mergeFontFaces(ctx, r, registry, sheets, idx, log)
}
