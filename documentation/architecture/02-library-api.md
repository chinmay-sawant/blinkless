# Library API

Module path: `github.com/chinmay-sawant/blinkless`. The root package is the
module anchor: it declares the package clause and a one-line pipeline summary,
and nothing else (`doc.go:1-9`). The calls live in `html`, `css`, and
`layout`.

The pipeline is load, HTML parse, CSS cascade, then layout as a drawing list.
`layout.DisplayList` returns that list (`layout/doc.go:1-3`). The list is the
output. There is no PDF writer and no page bitmap encoder: the root package
says the engine does not encode a page bitmap (`doc.go:4`), and the CSS and
layout packages say they do not write a PDF (`css/doc.go:8`,
`layout/doc.go:2-3`).

## Parser: `html`

`html.Parse(source []byte) (*html.Document, error)` parses UTF-8 HTML into a
tree the CSS package can style (`html/parse.go:34-49`). A nil source parses as
an empty document (`html/parse.go:34-35`). The public wrapper calls the
internal parser `internal/html.ParseDocument`, which strips a leading UTF-8
BOM (`html/parse.go:39`, `internal/html/html.go:174-181`).

`html.Document` is opaque. It holds the engine's own tree and exposes no
fields (`html/parse.go:21-25`). `css.Apply` reads that tree through the
internal pubstate handoff (`css/css.go:122`, `internal/pubstate/state.go:44`),
and `layout.DisplayList` reads the styled form (`layout/displaylist.go:148`,
`internal/pubstate/state.go:59`). `Document.Find(id)` returns the element with that id and its descendant text
(`html/parse.go:75-101`). `Document.Title()` returns the text content of the
first `<title>` element (`html/parse.go:104-113`), and `Document.Lang()`
returns the `lang` or `xml:lang` attribute on the root or `<html>` element
(`html/parse.go:117-148`). `html.ParseWithLimit` parses with an explicit byte
cap instead of the 64 MiB default `MaxParseBytes` (`html/parse.go:40-63`).

Two parser details are deliberate:

- `markup.Parse` returns a detached copy for inspection; it is not the tree
  the CSS and layout packages accept (`markup/markup.go:114-123`,
  `html/doc.go:3-5`).
- `html.Document` has no doctype or document-mode accessor; `markup.Node.Mode`
  covers detached inspection (`html/doc.go:7-11`).

## CSS: `css`

`css.Parse(source string) (*css.Sheet, error)` parses one stylesheet
(`css/css.go:81-93`). `css.Apply(ctx, doc, opts) (*css.Document, error)`
collects the document's style elements and the extra sheets in `Options.Extra`
(`css/css.go:95-97`, `css/css.go:206-222`).

`Options` carries the viewport in CSS pixels (`WidthPx`, `HeightPx`) or exact
points (`ViewportWidthPt`, `ViewportHeightPt`), the media type (`Media`:
`"screen"` or `"print"`, empty means screen), extra sheets, the focused,
hovered, and pressed element ids, and host controls (`BaseURL`, `Fetch`,
`FontPaths`, `RestrictNetwork`, `Log`, and `PageBoxViewport`;
`css/css.go:89-138`). `css.DecodeWOFF2` decodes WOFF2 bytes into TrueType SFNT
bytes (`css/woff2.go:9`).
`Apply` rejects a nil context, a nil document, a non-positive size, and an
unknown media type (`css/css.go:146-166`); the errors are `css.ErrNilContext`,
`css.ErrNilDocument`, `css.ErrBadSize`, and `css.ErrBadMedia`
(`css/errors.go:5-16`). `Document.PageRules()` returns collected `@page` blocks
(`PageRule`, `PageStyle`, `PageMarginBoxes`) in cascade order
(`css/page.go:5-24`).

`Apply` does not stop at inline `<style>` blocks. It routes linked and
`@import` sheets through the shared loader (`css/css.go:158-204`,
`internal/convert/prepare/styles.go:175-285`). Images are not fetched here;
layout resolves them through its own option (see below). The returned
`*css.Document` is what `layout.DisplayList` places (`css/css.go:95-97`).

`css.Relayout` restyles the same tree for a new viewport and pointer state
without reparsing the HTML or the stylesheet text. It shares the tree and
reuses the parsed sheets and font registry, so the tree must not change
between `Apply` and `Relayout`; a source or theme change needs a fresh
`Apply` (`css/relayout.go:10-24`).

## Rendering: `layout`

`layout.DisplayList(ctx, doc) (*layout.Display, error)` lays the styled
document out and returns the display list (`layout/displaylist.go`).
`layout.DisplayListOptions(ctx, doc, options)` adds `Images`, `RetainState`,
`CullWindow`, `Zoom`, `NormalLineHeightRatio`, `NoBackground`,
`IncludePagination`, `SkipBoxes`, `PaginationVisitor`, `HostFilters`,
`InsideBorders`, and `KeepProjection` (`layout/layout.go:178-255`).
`layout.Options.RetainState` keeps the placement an element patch needs; it is
off by default. `layout.Options.Previous` takes the display of the last layout
of the same page and copies every subtree that did not change, moved or
recolored where needed; `(*Display).ReuseCounts` reports how much was copied
(`layout/display_reuse.go`, `internal/layout/layout_reuse.go`).
`layout.UprightGlyphs`, `layout.UprightCells`, and
`(*Display).ExpandUprightText` place or expand upright vertical text runs
(`layout/upright.go:16-37`).

A print layout is fitted to the canvas width: when the laid-out content draws
past it, the document is re-laid out at `width/contentWidth`, the print
renderers' smart shrink (Chrome print fit, wkhtmltopdf smart shrinking;
`layout/displaylist.go:406-430`). Screen media keeps
overflowing content at its authored scale, so the browser binding is
unaffected.

`layout.Options.Images` is `func(src string) ([]byte, error)`. It returns
encoded image bytes (PNG, JPEG, or SVG) for one source, such as an `<img src>`
value or a CSS `background-image` target. Nil means no source resolves, so
image paint is skipped (`layout/layout.go:23-33`).

`layout.RelayoutElement(ctx, doc, prev, elementID, options)` re-places one
element of a styled document inside a display list the host already holds. It
returns the element's new operations, its new boxes, its old and new bounds,
and the whole patched page as `ElementPatch.Display`
(`layout/relayout_element.go:83`). The host adopts that display, because the
operation count, paint order, and owners can all move. The host edits the tree
first with
`html.Document.SetAttribute` or `html.Document.SetText`
(`html/attribute.go:18`, `html/attribute.go:44`), and the element is found by
id in the styled document's tree. The patch needs the layout state the
placement produced, so the host asks for it when it lays the page out, with
`layout.Options.RetainState`; a display without that state cannot be patched
and the call returns `layout.ErrNoRetainedState`. The host-facing walkthrough,
including the checks a host makes before it adopts the patch display, is in
[../library-api.md](../library-api.md).

`layout.RelayoutElements` batches several ids over one retained placement and
returns one display. It is all-or-nothing: a missing or refused id leaves
`prev` untouched. `layout.RelayoutElementsWithOverrides` applies layout
property overrides for multiple elements in one pass per containing block; a
build-time failure after an earlier block was patched returns the patched
display with an error wrapping `layout.ErrPartialRelayout`
(`layout/relayout_element.go:57,296`). `html.Document.DirtyIDs`,
`DirtyStructural`, and `ClearDirty` record the edits made by `SetAttribute` and
`SetText`. No layout path consumes them yet.

The `Display` shape (`layout/displaylist.go:158-221`):

| Field | Meaning |
|-------|---------|
| `Ops []DisplayOp` | Operations in source order |
| `OpOwners []int` | Index into `Boxes` of the nearest element box that owns each operation; -1 when no element owns it |
| `Order []int` | Indexes into `Ops` in paint order, ready to iterate |
| `Boxes []Box` | Element border boxes in document order, CSS pixels |
| `Keyframes []KeyframesRule` | Parsed `@keyframes` rules in source order; the last rule with a repeated name wins |
| `Width`, `Height int` | Canvas size in CSS pixels |
| `PointsPerPixel`, `PixelPerPoint float64` | Reciprocals converting op coordinates (points) to canvas pixels and back (72/96 and 96/72) |
| `ForcedBreaks []float64` | Canvas-point Y positions where a page must start, sorted with near duplicates merged |
| `KeepTogether [][2]float64` | Canvas-point `[start, end]` ranges a paginator should keep on one page |
| `Pagination *PaginationMeta` | Opt-in print-pagination box tree (`PrintBox`) and root print properties when `Options.IncludePagination` is true |
| `AnchorVisible []AnchorVisiblePair` | Absolute `position-visibility: anchor-visible` targets and their anchors, populated with `Pagination` |

`Display.Release()` is nil-safe and idempotent. It drops the retained
placement and returns pooled chunks. Release only when no reader will use the
display; released slices are not zeroed.

`Box` is `ID`, `Tag`, `Action`, `Text`, `ParentIndex`, `OperationIDs`, `Margin`,
`Padding`, `X`, `Y`, `W`, `H`, with geometry and spacing in CSS pixels
(`layout/layout.go:12-75`). `Margin` and `Padding` are `[4]float64` ordered
top, right, bottom, left (`auto` margins read as 0). `ParentIndex` points at
the nearest element ancestor in `Display.Boxes`, or -1 at the top. `OperationIDs` names the ops the element's subtree emitted, so
a host can capture an element without inferring ownership from rectangles.
The same record carries `Animations`, `Transitions`, `TriggerScope`, and the
`ViewTransition*` fields for hosts that sample motion metadata. Use boxes for
hit testing and operations for painting.

`DisplayOp` is the internal operation type under an exported alias
(`layout/displaylist.go:64`). Coordinates are canvas points, y down. For
text and bullet operations, Y is the baseline (`layout/displaylist.go:30-44`).
The kinds cover rectangles, lines, text, images, link targets, bullets, and
table grid runs (`layout/displaylist.go:122-150`). `DisplayOpNoop` (deactivated
by clipping) and `DisplayOpUnknown` (blend or isolation boundary marker)
paint nothing and must be skipped (`layout/displaylist.go:122-130`). Rare payloads sit behind accessors such as
`LinkURI`, `ImageBytes`, `ImageAlt`, `Transform`, `Opacity`, `TextFillImage`,
and `TextFillTint` (`SetTextFillTint` tints gradient/image text fills without
copying shared bytes); the plain fields (`ZIndex` is `int32` as of `v0.2.0`)
are safe to read (`layout/displaylist.go:46-95`).

An image operation keeps its encoded bytes. When orientation or a clip cannot
stay in those bytes, that one operation is re-encoded as a PNG. That is the
bitmap fallback, and it is not a picture of the page (`layout/doc.go:6-9`,
`layout/displaylist.go:223-228`).

`DisplayList` and `DisplayListOptions` reject a nil context and a document
that `css.Apply` did not produce: `layout.ErrNilContext` and
`layout.ErrNilDocument` (`layout/errors.go:5-11`,
`layout/displaylist.go:255-268`).

## Browser binding: `bindings/wasm`

`bindings/wasm` wraps the same three calls and serializes the `Display` to one
versioned JSON document. `Convert` parses the inline HTML, applies screen
media, lays the document out, and marshals the drawing list; it does not
encode a PNG or JPEG (`bindings/wasm/contract.go:123-188`).

The browser build exports `blinklessWASM(requestJSON, progressFn)`
(`bindings/wasm/main_js_wasm.go:13-17`). The native build of the same package
runs `Convert` on a fixture and prints the same JSON, which is how the
contract tests compare the two (`bindings/wasm/main_native.go:12-17`,
`bindings/wasm/main_native.go:31-53`).

The request is `{ "html": ..., "mode": ..., "width": ..., "height": ... }`
(`bindings/wasm/contract.go:41-51`):

- `html` is required, inline, and at most 4 MiB
  (`bindings/wasm/contract.go:16-26`, `bindings/wasm/contract.go:99-105`).
- `mode` defaults to `display`, the only accepted value
  (`bindings/wasm/contract.go:16-26`, `bindings/wasm/contract.go:107-114`).
- `width` and `height` are viewport CSS pixels from 0 to 4096. A zero width
  falls back to 1024; a zero height follows the width
  (`bindings/wasm/contract.go:116-121`, `bindings/wasm/contract.go:141-149`).

Unknown JSON fields are rejected, as are the removed writer fields
`pageSize`, `orientation`, `padding`, and `quality`
(`bindings/wasm/contract.go:41-45`, `bindings/wasm/contract.go:68-92`).

The browser result envelope is `{ ok, mode, mime, schema, version, width,
height, bytes }`; `bytes` holds the UTF-8 JSON document
(`bindings/wasm/main_js_wasm.go:62-77`). A failure returns
`{ ok: false, error: { code, message } }` with a stable code:
`invalid_request`, `resource_limit`, `timeout`, `render_error`, or
`internal_error` (`bindings/wasm/contract.go:190-208`,
`bindings/wasm/main_js_wasm.go:79-88`).

The JSON document (`bindings/wasm/drawing_list.go:46-77`):

| Field | Meaning |
|-------|---------|
| `schema`, `version` | `blinkless.drawinglist/1` and `1` (`bindings/wasm/drawing_list.go:19-26`) |
| `units` | `points` for every operation coordinate (`bindings/wasm/drawing_list.go:24-25`) |
| `width`, `height` | Canvas size in CSS pixels (`bindings/wasm/drawing_list.go:53-55`) |
| `pxPerPt`, `ptPerPx` | `Display.PixelPerPoint` (96/72) and `Display.PointsPerPixel` (72/96) (`bindings/wasm/drawing_list.go:56-60`) |
| `ops` | One entry per `layout.DisplayOp`, source order (`bindings/wasm/drawing_list.go:61-63`) |
| `order` | Indexes into `ops` in paint order (`bindings/wasm/drawing_list.go:64-66`) |
| `boxes` | Element border boxes, CSS pixels, document order (`bindings/wasm/drawing_list.go:67-68`) |
| `groups` | Blend and isolation groups referenced by ops (`bindings/wasm/drawing_list.go:69-70`) |
| `fonts` | Font faces referenced by text and bullet entries (`bindings/wasm/drawing_list.go:71-73`) |
| `images` | Encoded image payloads referenced by image entries (`bindings/wasm/drawing_list.go:74-76`) |

Font and image ids are content-derived: `f-` or `i-` plus the first 8 bytes of
SHA-256 over the payload, so identical payloads share one table entry
(`bindings/wasm/drawing_list.go:214-238`,
`bindings/wasm/drawing_list.go:595-602`). Image format is sniffed as `png`,
`jpeg`, or `binary` (`bindings/wasm/drawing_list.go:604-614`). A serialized
result is capped at 32 MiB and fails with `resource_limit` rather than
truncating (`bindings/wasm/contract.go:28-31`,
`bindings/wasm/drawing_list.go:243-259`).

The field-by-field schema with examples lives in
[../library-api.md](../library-api.md). `bindings/wasm/drawing_list.go` is its
executable form.

## What is gone

These names no longer exist in the tree. They belonged to the removed PDF and
page-image pipelines, and the current API has no one-for-one replacements:

- The PDF writer and its page model. Layout does not write a PDF and does not
  split the list onto pages (`layout/doc.go:2-3`); the root package says the
  engine does not encode a page bitmap (`doc.go:4`).
- `internal/imageout` and the page rasterizer. An image operation keeps its
  encoded bytes, and only orientation or a clip re-encodes that one operation
  as a PNG (`layout/doc.go:6-9`).
- The root `ImageDocument`, `WriteImage`, and `Image`. The root package now
  declares the pipeline summary only (`doc.go:1-9`).
- `layout.Lay` and `screen.Render`. The layout entry points are `DisplayList`
  and `DisplayListOptions` (`layout/displaylist.go:242`, `:254`); there is no
  `screen` package.

A caller that needs bytes still has the drawing-list JSON from
`bindings/wasm`, or can replay `Display.Ops` onto its own canvas and keep text
as glyphs (`layout/displaylist.go:242`).
